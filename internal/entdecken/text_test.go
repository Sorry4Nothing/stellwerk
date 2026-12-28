package entdecken

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/jobseite"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

const seiteBeispiel = "https://karriere.beispiel.example/jobs"

// posting baut ein JobPosting für die Seite einer erfundenen Firma.
func posting(titel, ort, text, url string) string {
	return `{"@type":"JobPosting","title":"` + titel + `","description":"` + text + `",` +
		`"hiringOrganization":{"name":"Beispiel AG"},"jobLocation":{"address":{"addressLocality":"` + ort + `"}},"url":"` + url + `"}`
}

func seiteMit(postings ...string) string {
	return `<html><script type="application/ld+json">[` + strings.Join(postings, ",") + `]</script></html>`
}

type textUmgebung struct {
	st    *store.Store
	e     *TextErgaenzer
	a     *attrappe
	nach  []int64
	jetzt time.Time
}

func neueTextUmgebung(t *testing.T, a *attrappe) *textUmgebung {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	u := &textUmgebung{st: store.New(d), a: a, jetzt: time.Now()}
	u.e = &TextErgaenzer{Speicher: u.st, Client: a, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Jetzt:    func() time.Time { return u.jetzt },
		NachText: func(_ context.Context, id int64) { u.nach = append(u.nach, id) }}
	return u
}

// firma legt eine Firma der Prüfung mit gefundener Karriereseite an.
func (u *textUmgebung) firma(t *testing.T, host, name, seite string) {
	t.Helper()
	ctx := context.Background()
	if err := u.st.FirmenErsetzen(ctx, []store.Kandidat{{Host: host, Name: name, Ort: "Musterstadt", Website: "https://" + host + "/"}}); err != nil {
		t.Fatal(err)
	}
	if err := u.st.FirmaErgebnis(ctx, host, store.PruefGefunden, seite); err != nil {
		t.Fatal(err)
	}
}

// mailStelle legt eine Stelle aus einer Job-Mail an: ohne Text, mit Link.
func (u *textUmgebung) mailStelle(t *testing.T, firma, titel, text string) model.Job {
	t.Helper()
	q, err := u.st.QuelleAnlegen(context.Background(), "Mail", model.ArtMail, "")
	if err != nil {
		t.Fatal(err)
	}
	j, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: titel, Firma: firma, Ort: "Musterstadt", Text: text, TextRang: model.TextRangPortal,
		URL: "https://mail-link.example/x/" + strings.ReplaceAll(titel, " ", "-"), QuelleID: q.ID})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func (u *textUmgebung) job(t *testing.T, id int64) model.Job {
	t.Helper()
	j, err := u.st.Job(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestTextWirdErgaenzt(t *testing.T) {
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(
		posting("Sachbearbeiter Buchhaltung (m/w/d)", "Musterstadt", "Du buchst Rechnungen.", "https://karriere.beispiel.example/stelle/1"),
		posting("Elektroinstallateur", "Musterstadt", "Du installierst.", "https://karriere.beispiel.example/stelle/2"))}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	got := u.job(t, j.ID)
	if got.Text != "Du buchst Rechnungen." || got.TextRang != model.TextRangFirmenseite {
		t.Fatalf("Text = %q, Rang %d", got.Text, got.TextRang)
	}
	if len(got.Fundorte) != 2 || got.Fundorte[1].URL != "https://karriere.beispiel.example/stelle/1" {
		t.Errorf("Fundorte = %+v", got.Fundorte)
	}
	if len(u.nach) != 1 || u.nach[0] != j.ID {
		t.Errorf("NachText aufgerufen für %v", u.nach)
	}
	for _, adr := range a.abgerufen {
		if !strings.HasPrefix(adr, "https://karriere.beispiel.example/") {
			t.Errorf("fremder Abruf: %s", adr)
		}
	}
}

func TestTextUnbekannteFirmaWirdNichtGesucht(t *testing.T) {
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text", "https://karriere.beispiel.example/stelle/1"))}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
	j := u.mailStelle(t, "Andere Firma GmbH", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	if len(a.abgerufen) != 0 || u.job(t, j.ID).Text != "" || len(u.nach) != 0 {
		t.Errorf("Abrufe %v, Text %q", a.abgerufen, u.job(t, j.ID).Text)
	}
}

func TestTextTitelZuVerschiedenOderMehrdeutig(t *testing.T) {
	for name, seite := range map[string]string{
		"anderer Titel": seiteMit(posting("Elektroinstallateur", "Musterstadt", "Du installierst.", "https://karriere.beispiel.example/stelle/2")),
		"andere Stufe":  seiteMit(posting("Senior Sachbearbeiter Buchhaltung", "Musterstadt", "Senior-Text", "https://karriere.beispiel.example/stelle/3")),
		"anderer Ort":   seiteMit(posting("Sachbearbeiter Buchhaltung", "Andernorts", "Text", "https://karriere.beispiel.example/stelle/4")),
		"zwei Texte": seiteMit(
			posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text A", "https://karriere.beispiel.example/stelle/5"),
			posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text B", "https://karriere.beispiel.example/stelle/6")),
	} {
		t.Run(name, func(t *testing.T) {
			u := neueTextUmgebung(t, &attrappe{seiten: map[string]string{seiteBeispiel: seite}})
			u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
			j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
			u.e.Ergaenzen(context.Background())
			if got := u.job(t, j.ID); got.Text != "" || len(got.Fundorte) != 1 || len(u.nach) != 0 {
				t.Errorf("Stelle verändert: %+v", got)
			}
		})
	}
}

func TestTextVorhandenerTextBleibt(t *testing.T) {
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Neuer Text", "https://karriere.beispiel.example/stelle/1"))}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "Eigener Text")

	u.e.Ergaenzen(context.Background())

	if got := u.job(t, j.ID); got.Text != "Eigener Text" || len(a.abgerufen) != 0 {
		t.Errorf("Text %q, Abrufe %v", got.Text, a.abgerufen)
	}
	// Auch beim Speichern selbst gewinnt der Text mit dem höheren Rang (Stelle bekommt Text zwischen Auswahl und Speichern).
	if _, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, Text: "Fremder Text", TextRang: model.TextRangZusammenfassung}); err != nil {
		t.Fatal(err)
	}
	if got := u.job(t, j.ID); got.Text != "Eigener Text" {
		t.Errorf("Text überschrieben: %q", got.Text)
	}
}

func TestTextSperreUndVerbotWerdenRespektiert(t *testing.T) {
	for name, fehler := range map[string]error{
		"gesperrt (403/429/Captcha)": crawler.ErrGesperrt,
		"robots.txt verbietet":       crawler.ErrNichtErlaubt,
	} {
		t.Run(name, func(t *testing.T) {
			a := &attrappe{fehler: map[string]error{seiteBeispiel: errors.Join(fehler)}}
			u := neueTextUmgebung(t, a)
			u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
			j1 := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
			u.mailStelle(t, "Beispiel AG", "Projektleiter Bau", "")

			u.e.Ergaenzen(context.Background())

			// Eine Anfrage, danach Ruhe: die zweite Stelle derselben Firma fragt nicht noch einmal an.
			if len(a.abgerufen) != 1 || u.job(t, j1.ID).Text != "" {
				t.Errorf("Abrufe %v", a.abgerufen)
			}
			// Die Firma ist gesperrt und kommt erst nach der langen Frist wieder dran.
			if z, _ := u.st.FirmenZaehlen(context.Background()); z.Gefunden != 0 || z.Verboten+z.Gesperrt != 1 {
				t.Errorf("Zahlen: %+v", z)
			}
		})
	}
}

func TestTextSperreHaeltQuelleAn(t *testing.T) {
	a := &attrappe{fehler: map[string]error{seiteBeispiel: crawler.ErrGesperrt}}
	u := neueTextUmgebung(t, a)
	q, err := u.st.QuelleAnlegen(context.Background(), "Beispiel AG", model.ArtFirma, seiteBeispiel)
	if err != nil {
		t.Fatal(err)
	}
	u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	if got, _ := u.st.Quelle(context.Background(), q.ID); got.Zustand != model.ZustandAngehalten {
		t.Errorf("Zustand = %q", got.Zustand)
	}
	// Eine angehaltene Quelle wird nie wieder angefragt, auch nicht für andere Stellen.
	u.mailStelle(t, "Beispiel AG", "Projektleiter Bau", "")
	u.jetzt = u.jetzt.Add(8 * 24 * time.Hour)
	u.e.Ergaenzen(context.Background())
	if len(a.abgerufen) != 1 {
		t.Errorf("Abrufe %v", a.abgerufen)
	}
}

func TestTextFirmenQuelleOhnePruefungGenuegt(t *testing.T) {
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text aus Quelle", "https://karriere.beispiel.example/stelle/1"))}}
	u := neueTextUmgebung(t, a)
	q, _ := u.st.QuelleAnlegen(context.Background(), "Beispiel AG", model.ArtFirma, seiteBeispiel)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	got := u.job(t, j.ID)
	if got.Text != "Text aus Quelle" || got.Fundorte[len(got.Fundorte)-1].QuelleID != q.ID {
		t.Errorf("Stelle: %+v", got)
	}
}

func TestTextObergrenzeUndWochenfrist(t *testing.T) {
	a := &attrappe{seiten: map[string]string{}}
	u := neueTextUmgebung(t, a)
	u.e.Max = 2
	// Gezählt werden die Karriereseiten; die Startseite für eine allgemeine Adresse kommt je Firma dazu.
	karriere := func() (n int) {
		for _, adr := range a.abgerufen {
			if strings.HasSuffix(adr, "/jobs") {
				n++
			}
		}
		return n
	}
	for _, f := range []string{"Alpha", "Beta", "Gamma"} {
		host := strings.ToLower(f) + ".example"
		seite := "https://karriere." + host + "/jobs"
		a.seiten[seite] = seiteMit() // erreichbar, aber ohne Stellen
		u.firma(t, host, f+" AG", seite)
		u.mailStelle(t, f+" AG", "Sachbearbeiter Buchhaltung", "")
	}

	u.e.Ergaenzen(context.Background())
	if karriere() != 2 {
		t.Fatalf("Obergrenze 2, Abrufe %v", a.abgerufen)
	}

	// Gleich danach: die zwei sind erledigt, die dritte kommt dran.
	u.e.Ergaenzen(context.Background())
	if karriere() != 3 {
		t.Fatalf("dritte Firma fehlt, Abrufe %v", a.abgerufen)
	}
	// Nach 6 Tagen noch nichts, nach 8 Tagen wieder (höchstens 2 je Durchgang).
	u.jetzt = u.jetzt.Add(6 * 24 * time.Hour)
	u.e.Ergaenzen(context.Background())
	if karriere() != 3 {
		t.Fatalf("vor Ablauf der Woche gesucht: %v", a.abgerufen)
	}
	u.jetzt = u.jetzt.Add(2 * 24 * time.Hour)
	u.e.Ergaenzen(context.Background())
	if karriere() != 5 {
		t.Fatalf("nach der Woche erwartet 2 weitere Abrufe, Abrufe %v", a.abgerufen)
	}
}

const stellenseite = "https://karriere.beispiel.example/stelle/7"

// firmenStelle legt eine Stelle an, die der Lauf auf der Liste der Firma fand: ohne Text, mit ihrer Seite.
func (u *textUmgebung) firmenStelle(t *testing.T, titel, adresse string) (model.Job, model.Quelle) {
	t.Helper()
	q, err := u.st.QuelleAnlegen(context.Background(), "Beispiel AG", model.ArtFirma, seiteBeispiel)
	if err != nil {
		t.Fatal(err)
	}
	j, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: titel, Firma: "Beispiel AG", URL: adresse, QuelleID: q.ID})
	if err != nil {
		t.Fatal(err)
	}
	return j, q
}

func TestTextVonDerEigenenSeite(t *testing.T) {
	inserat := "<html><body><h1>Regalbauer</h1><h3>Dein Profil</h3><p>" + strings.Repeat("Du baust Regale aus Holz. ", 12) + "</p></body></html>"
	a := &attrappe{seiten: map[string]string{}}
	u := neueTextUmgebung(t, a)
	j, _ := u.firmenStelle(t, "Regalbauer", stellenseite)
	a.fehler = map[string]error{stellenseite: errors.New("HTTP 500")}
	u.e.Ergaenzen(context.Background())
	if got := u.job(t, j.ID); got.Text != "" {
		t.Fatalf("Text = %q", got.Text)
	}

	// Am gleichen Tag kein zweiter Versuch, nach einem Tag wieder.
	a.fehler, a.abgerufen, a.seiten[stellenseite] = nil, nil, inserat
	u.e.Ergaenzen(context.Background())
	if len(a.abgerufen) != 0 {
		t.Fatalf("zu früh: %v", a.abgerufen)
	}
	u.jetzt = u.jetzt.Add(25 * time.Hour)
	u.e.Ergaenzen(context.Background())
	got := u.job(t, j.ID)
	if !strings.Contains(got.Text, "Regale aus Holz") || got.TextRang != model.TextRangFirmenseite || len(got.Fundorte) != 1 {
		t.Errorf("Stelle = %+v", got)
	}
	if len(a.abgerufen) != 1 || a.abgerufen[0] != stellenseite || len(u.nach) != 1 {
		t.Errorf("Abrufe %v, NachText %v", a.abgerufen, u.nach)
	}
}

func TestTextEigeneSeiteOhneStelle(t *testing.T) {
	seite := "<html><body><h1>Muster Regalsystem</h1><p>" + strings.Repeat("Das System verbindet Lager und Verkauf. ", 20) + "</p></body></html>"
	u := neueTextUmgebung(t, &attrappe{seiten: map[string]string{stellenseite: seite}})
	j, _ := u.firmenStelle(t, "Muster Regalsystem", stellenseite)
	u.e.Ergaenzen(context.Background())
	if e, grund := vorfilter.Pruefen(config.Vorfilter{}, u.job(t, j.ID)); e != model.VorfilterAus || grund != jobseite.GrundKeineStelle {
		t.Errorf("Vorfilter = %q, %q", e, grund)
	}
}

func TestTextEigeneSeiteGesperrt(t *testing.T) {
	// robots.txt oder Sperre: Quelle anhalten, danach keine weitere Anfrage an diesen Host.
	for _, sperre := range []error{crawler.ErrGesperrt, crawler.ErrNichtErlaubt} {
		a := &attrappe{fehler: map[string]error{stellenseite: sperre}}
		u := neueTextUmgebung(t, a)
		_, q := u.firmenStelle(t, "Regalbauer", stellenseite)
		if _, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: "Maurer", Firma: "Beispiel AG", URL: stellenseite + "8", QuelleID: q.ID}); err != nil {
			t.Fatal(err)
		}
		u.e.Ergaenzen(context.Background())
		if got, _ := u.st.Quelle(context.Background(), q.ID); got.Zustand != model.ZustandAngehalten {
			t.Errorf("%v: Zustand %q", sperre, got.Zustand)
		}
		for _, adr := range a.abgerufen[1:] {
			if strings.Contains(adr, "/stelle/") || sperre == crawler.ErrGesperrt {
				t.Errorf("%v: Abruf nach der Sperre: %v", sperre, a.abgerufen)
			}
		}
	}
	// Ein gesperrtes Portal wird nie abgerufen, auch nicht als Fundort einer Firmen-Quelle.
	a := &attrappe{}
	u := neueTextUmgebung(t, a)
	u.firmenStelle(t, "Regalbauer", "https://www.jobs.ch/de/stellenangebote/detail/1/")
	u.e.Ergaenzen(context.Background())
	for _, adr := range a.abgerufen {
		if strings.Contains(adr, "jobs.ch") {
			t.Errorf("Portal abgerufen: %v", a.abgerufen)
		}
	}
}

func TestTextAnderesKuerzelIstAndereFirma(t *testing.T) {
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text", "https://karriere.beispiel.example/stelle/1"))}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Stadt Beispiel (ABC)", seiteBeispiel)
	j := u.mailStelle(t, "Stadt Beispiel (DEF)", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	if len(a.abgerufen) != 0 || u.job(t, j.ID).Text != "" {
		t.Errorf("Abrufe %v, Text %q", a.abgerufen, u.job(t, j.ID).Text)
	}
}

// Eine angehaltene Quelle sperrt die Firma auch in der anderen Schreibweise des Namens.
func TestTextAngehalteneQuelleInAndererSchreibweise(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{seiten: map[string]string{seiteBeispiel: seiteMit(posting("Sachbearbeiter Buchhaltung", "Bern", "Text", "https://karriere.beispiel.example/stelle/1"))}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel Bern", seiteBeispiel)
	q, err := u.st.QuelleAnlegen(ctx, "Beispiel AG, Bern", model.ArtFirma, "https://andere.example/jobs")
	if err != nil {
		t.Fatal(err)
	}
	if err := u.st.QuelleZustandSetzen(ctx, q.ID, model.ZustandAngehalten, "Test"); err != nil {
		t.Fatal(err)
	}
	u.mailStelle(t, "Beispiel Bern", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(ctx)

	if len(a.abgerufen) != 0 {
		t.Errorf("Abrufe %v", a.abgerufen)
	}
}
