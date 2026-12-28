package entwurf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/dossier"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

const (
	inserat = "Du planst mit uns Möbel und baust sie in deiner Werkstatt.\nWir planen Aufträge gemeinsam im Team und legen Wert auf Handarbeit.\nFragen beantwortet dir gerne Anna Beispiel, Telefon 000."
	beleg   = "Wir planen Aufträge gemeinsam im Team"
	einDu   = "Gerne möchte ich als Schreinerin eure Werkstatt mit euch weiterentwickeln. Mich reizt, dass ihr Aufträge gemeinsam plant."
	satzDu  = "Dass ich dabei eure Handarbeit kennenlerne, macht die Stelle noch spannender."
)

// modell spielt das lokale Modell. warten hält es an, bis der Test es freigibt.
type modell struct {
	fehler  error
	fragen  []string
	warten  chan struct{}
	gefragt chan struct{} // bekommt etwas, sobald eine Frage da ist
}

func (m *modell) Schreiben(_ context.Context, _, _, nutzer string) (string, string, error) {
	m.fragen = append(m.fragen, nutzer)
	select {
	case m.gefragt <- struct{}{}:
	default:
	}
	if m.warten != nil {
		<-m.warten
	}
	b, _ := json.Marshal(map[string]any{"anmerkungen": []string{}, "beispiel": "verein", "technik": "Beispiel A",
		"einstieg": map[string]string{"beleg": beleg, "text": einDu}, "firmensatz": map[string]string{"beleg": beleg, "text": satzDu}})
	return string(b), "probe:1b", m.fehler
}

type drucker struct {
	fehler error
	dabei  func() // läuft, während das PDF entsteht
	briefe []*model.BriefFertig
}

func (d *drucker) Erzeugen(_ context.Context, _ angaben.Lebenslauf, b *model.BriefFertig, _ []byte) (vorlage.Dateien, error) {
	d.briefe = append(d.briefe, b)
	if d.dabei != nil {
		d.dabei()
	}
	n := []byte("%PDF " + strconv.Itoa(len(d.briefe)))
	return vorlage.Dateien{Anschreiben: n, Lebenslauf: n, Bewerbung: n, Einspaltig: n}, d.fehler
}

type umgebung struct {
	*Dienst
	t      *testing.T
	modell *modell
	druck  *drucker
	einst  model.Einstellungen
	uhr    time.Time
	kopien int
}

func aufbau(t *testing.T) *umgebung {
	t.Helper()
	conn, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st, ordner := store.New(conn), t.TempDir()
	u := &umgebung{t: t, modell: &modell{gefragt: make(chan struct{}, 1)}, druck: &drucker{}, uhr: time.Now(),
		einst: model.Einstellungen{Floskeln: anschreiben.StandardFloskeln, Sperrwoerter: anschreiben.StandardSperrwoerter}}
	dos := dossier.Neu(st, ordner).WithNachErzeugen(func(context.Context, int64) { u.kopien++ })
	u.Dienst = Neu(Teile{Store: st, Angaben: angaben.NeuerSpeicher(ordner), Dossiers: dos, Drucker: u.druck, Schreiber: u.modell,
		Einstellungen: func(context.Context) (model.Einstellungen, error) { return u.einst, nil },
		Kontext:       context.Background(), Zone: time.UTC, Jetzt: func() time.Time { return u.uhr }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	t.Cleanup(u.Warten)
	var foto bytes.Buffer
	if err := png.Encode(&foto, image.NewRGBA(image.Rect(0, 0, 200, 200))); err != nil {
		t.Fatal(err)
	}
	dateien := []angaben.Datei{{Name: angaben.DateiFoto, Inhalt: foto.Bytes()}}
	for _, n := range []string{angaben.DateiBrief, angaben.DateiLebenslauf} {
		roh, err := os.ReadFile(filepath.Join("..", "angaben", "testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		dateien = append(dateien, angaben.Datei{Name: n, Inhalt: roh})
	}
	a, err := angaben.Einlesen(dateien)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Angaben.Speichern(-1, a); err != nil {
		t.Fatal(err)
	}
	return u
}

func (u *umgebung) stelle(titel, text string, match int) int64 {
	u.t.Helper()
	ctx := context.Background()
	q, err := u.Store.QuelleAnlegen(ctx, "Portal", model.ArtPortal, "")
	if err != nil {
		u.t.Fatal(err)
	}
	j, _, err := u.Store.StelleSpeichern(ctx, model.NeueStelle{QuelleID: q.ID, Titel: titel, Firma: titel + " Beispiel AG", Ort: "Musterstadt",
		URL: "https://muster.example/" + titel, Text: text, TextRang: model.TextRangPortal})
	if err != nil {
		u.t.Fatal(err)
	}
	if match > 0 {
		if err := u.Store.MatchSetzen(ctx, j.ID, match, "", ""); err != nil {
			u.t.Fatal(err)
		}
	}
	return j.ID
}

func (u *umgebung) detail(id int64) model.AnschreibenDetail {
	u.t.Helper()
	d, err := u.Detail(context.Background(), id)
	if err != nil {
		u.t.Fatal(err)
	}
	return d
}

func (u *umgebung) muss(err error) {
	u.t.Helper()
	if err != nil {
		u.t.Fatal(err)
	}
}

func abgelehnt(t *testing.T, err error, wort string, konflikt bool) {
	t.Helper()
	var a *Abgelehnt
	if !errors.As(err, &a) || !strings.Contains(a.Grund, wort) || a.Konflikt != konflikt {
		t.Errorf("erwartet «%s» (Konflikt %v), bekam %v", wort, konflikt, err)
	}
}

func zeiger[T any](v T) *T { return &v }

func (u *umgebung) nichtFrei(id int64) bool {
	u.t.Helper()
	a, err := u.Store.VersandAngaben(context.Background(), []int64{id})
	u.muss(err)
	return a[id].NichtFrei
}

func TestVomSchreibenBisZurFreigabe(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	if d := u.detail(id); d.Zustand != "" || d.Form != "du" || d.Pruefsumme != "" || !d.Bereit || !d.InseratOK {
		t.Fatalf("vor dem Schreiben: %+v", d)
	}
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	d := u.detail(id)
	if d.Zustand != model.AnschreibenEntwurf || d.DossierVersion != 1 || d.Einstieg.Text != einDu || d.Einstieg.Beleg != beleg || len(d.Sperren) > 0 || d.Pruefsumme == "" || len(d.Absaetze) != 4 {
		t.Fatalf("nach dem Schreiben: %+v", d)
	}
	if !u.nichtFrei(id) || u.kopien != 0 {
		t.Error("ein nicht freigegebenes Anschreiben gilt als verschickbar oder liegt schon in der Ablage")
	}

	abgelehnt(t, u.Freigeben(ctx, id, "falsch"), "geändert", true)
	u.muss(u.Freigeben(ctx, id, d.Pruefsumme))
	if f := u.detail(id); f.Zustand != model.AnschreibenFreigegeben || f.FreigegebenAm == nil || u.nichtFrei(id) || u.kopien != 1 {
		t.Fatalf("nach der Freigabe: %+v", f)
	}

	// Jede Änderung hebt die Freigabe auf und ergibt eine neue Version. Die alte Prüfsumme gilt nicht mehr.
	u.muss(u.Aendern(ctx, id, model.AnschreibenAenderung{Betreff: zeiger("Bewerbung als Schreinerin 100 %")}))
	neu := u.detail(id)
	if neu.Zustand != model.AnschreibenEntwurf || neu.DossierVersion != 2 || neu.FreigegebenAm != nil || neu.Pruefsumme == d.Pruefsumme || !u.nichtFrei(id) {
		t.Fatalf("nach der Änderung: %+v", neu)
	}
	abgelehnt(t, u.Freigeben(ctx, id, d.Pruefsumme), "geändert", true)
	u.muss(u.Freigeben(ctx, id, neu.Pruefsumme))

	// Der freigegebene Brief ist beim nächsten ein Muster.
	zweite := u.stelle("Zimmerin", inserat, 0)
	u.muss(u.Schreiben(ctx, zweite, ""))
	u.Warten()
	if letzte := strings.Join(u.modell.fragen, "\n"); strings.Count(letzte, "Mich reizt, dass ihr Aufträge gemeinsam plant") < 2 {
		t.Error("der freigegebene Brief fehlt als Muster")
	}
	u.muss(u.Verwerfen(ctx, id))
	if v := u.detail(id); v.Zustand != model.AnschreibenVerworfen || !u.nichtFrei(id) {
		t.Errorf("verworfen: %+v", v)
	}
}

func TestOhneInseratTextWirdNichtsGeschrieben(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", "", 0)
	abgelehnt(t, u.Schreiben(ctx, id, ""), "Inserat-Text fehlt", false)
	abgelehnt(t, u.TeileSetzen(ctx, id, &model.BriefTeil{Text: einDu, Beleg: beleg}, nil), "Inserat-Text fehlt", false)
	abgelehnt(t, u.InseratText(ctx, id, "zu kurz"), "ganze Inserat", false)
	if len(u.modell.fragen) > 0 || u.detail(id).InseratOK {
		t.Fatal("ohne Text gefragt")
	}
	u.muss(u.InseratText(ctx, id, inserat))
	if d := u.detail(id); !d.InseratOK || d.Form != "du" {
		t.Errorf("nach dem Einfügen: %+v", d)
	}
	u.muss(u.Schreiben(ctx, id, ""))
}

func TestTextVonHand(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	aendern := func(e model.AnschreibenAenderung) error { return u.Aendern(ctx, id, e) }
	abgelehnt(t, aendern(model.AnschreibenAenderung{Einstieg: zeiger("Ich beherrsche Kubernetes und freue mich auf eure Werkstatt.")}), "Einstieg", false)
	abgelehnt(t, aendern(model.AnschreibenAenderung{Technik: zeiger("Raumfahrt")}), "Technik", false)
	abgelehnt(t, aendern(model.AnschreibenAenderung{Beispiel: zeiger("erfunden")}), "Beispiel", false)
	abgelehnt(t, aendern(model.AnschreibenAenderung{Betreff: zeiger("a\nb")}), "Betreff", false)
	abgelehnt(t, aendern(model.AnschreibenAenderung{Empfaenger: &[]string{" "}}), "Empfänger", false)
	if d := u.detail(id); d.Zustand != "" {
		t.Fatalf("eine abgelehnte Änderung hat etwas gespeichert: %+v", d)
	}
	const hand = "Eure Werkstatt gefällt mir, weil ihr Aufträge gemeinsam plant und auf Handarbeit setzt."
	u.muss(aendern(model.AnschreibenAenderung{Einstieg: zeiger(hand)}))
	if d := u.detail(id); d.Einstieg.Von != model.TeilHand || d.DossierVersion != 1 || len(d.Sperren) == 0 {
		t.Fatalf("von Hand: %+v", d)
	}
	// Weder das Modell noch der MCP-Server überschreiben ihn.
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	abgelehnt(t, u.TeileSetzen(ctx, id, &model.BriefTeil{Text: einDu, Beleg: beleg}, nil), "von Hand", true)
	if d := u.detail(id); d.Einstieg.Text != hand || d.Firmensatz.Von != model.TeilModell || len(d.Sperren) > 0 {
		t.Errorf("nach dem Schreiben: %+v", d)
	}
	// Neue Anrede: was das Modell in der alten schrieb, fällt weg. Text von Hand bleibt.
	u.muss(aendern(model.AnschreibenAenderung{Form: zeiger("sie")}))
	if d := u.detail(id); d.Einstieg.Text != hand || d.Firmensatz.Text != "" || d.Firmensatz.Hinweis == "" || d.Form != "sie" {
		t.Errorf("nach dem Wechsel der Anrede: %+v", d)
	}
}

func TestTeileVomMCPServer(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	abgelehnt(t, u.TeileSetzen(ctx, id, nil, nil), "fehlt", false)
	abgelehnt(t, u.TeileSetzen(ctx, id, &model.BriefTeil{Text: einDu, Beleg: "Wir zahlen allen das Doppelte"}, nil), "Einstieg", false)
	u.muss(u.TeileSetzen(ctx, id, &model.BriefTeil{Text: einDu, Beleg: beleg}, &model.BriefTeil{Text: satzDu, Beleg: beleg}))
	if d := u.detail(id); d.Einstieg.Von != model.TeilMCP || d.Zustand != model.AnschreibenEntwurf || !u.nichtFrei(id) {
		t.Errorf("%+v", d)
	}
}

func TestFehlerBeimSchreibenUndDrucken(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	u.modell.fehler = anschreiben.ErrNichtErreichbar
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	if d := u.detail(id); d.Zustand != model.AnschreibenFehler || !strings.Contains(d.Grund, "nicht erreichbar") {
		t.Errorf("Modell weg: %+v", d)
	}
	u.modell.fehler, u.druck.fehler = nil, &vorlage.ZuLang{Saetze: []string{"Anschreiben, Seite 1: Der Text ist zu lang"}}
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	d := u.detail(id)
	if d.Zustand != model.AnschreibenFehler || d.DossierVersion != 0 || !strings.Contains(d.Grund, "zu lang") || d.Einstieg.Text != einDu {
		t.Errorf("zu lang: %+v", d)
	}
	abgelehnt(t, u.Freigeben(ctx, id, "x"), "nichts freizugeben", true)
	// Der Browser-Dienst kommt wieder: ein neuer Druck ohne Änderung reicht.
	u.druck.fehler = nil
	u.muss(u.Aendern(ctx, id, model.AnschreibenAenderung{}))
	if d := u.detail(id); d.Zustand != model.AnschreibenEntwurf || d.DossierVersion != 1 {
		t.Errorf("neu gedruckt: %+v", d)
	}
}

func TestWaehrendDemSchreiben(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	u.modell.warten = make(chan struct{})
	u.muss(u.Schreiben(ctx, id, ""))
	abgelehnt(t, u.Schreiben(ctx, id, ""), "gerade geschrieben", true)
	abgelehnt(t, u.Aendern(ctx, id, model.AnschreibenAenderung{}), "gerade geschrieben", true)
	u.muss(u.Verwerfen(ctx, id))
	close(u.modell.warten)
	u.Warten()
	if d := u.detail(id); d.Zustand != model.AnschreibenVerworfen || len(u.druck.briefe) > 0 {
		t.Errorf("das Ergebnis kam trotz Verwerfen: %+v", d)
	}
}

func TestStartdatumVorbeiSperrtDieFreigabe(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	a, err := u.Angaben.Aktuell()
	u.muss(err)
	alt := *a.Brief
	alt.Schluss.Du = "Ich freue mich auf ein Gespräch und kann ab dem 1. März 2020 anfangen."
	_, _, err = u.AngabenSpeichern(ctx, a.Version, angaben.Angaben{Brief: &alt})
	u.muss(err)
	id := u.stelle("Schreinerin", inserat, 0)
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	d := u.detail(id)
	if !strings.Contains(strings.Join(d.Sperren, " "), "Startdatum") {
		t.Fatalf("Sperren: %v", d.Sperren)
	}
	abgelehnt(t, u.Freigeben(ctx, id, d.Pruefsumme), "Startdatum", true)
	// Neue Angaben ändern das gedruckte PDF nicht: gesperrt bleibt es, bis es neu entsteht.
	_, _, err = u.AngabenSpeichern(ctx, -1, angaben.Angaben{Brief: a.Brief})
	u.muss(err)
	if d = u.detail(id); !d.Veraltet || !strings.Contains(strings.Join(d.Sperren, " "), "Startdatum") {
		t.Fatalf("nach neuen Angaben: %+v", d)
	}
	abgelehnt(t, u.Freigeben(ctx, id, d.Pruefsumme), "Startdatum", true)
	u.muss(u.Aendern(ctx, id, model.AnschreibenAenderung{}))
	if d = u.detail(id); d.Veraltet || len(d.Sperren) > 0 || d.Einstieg.Text != einDu {
		t.Errorf("neu gedruckt: %+v", d)
	}
}

func TestAutomatik(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	gut := u.stelle("Gut", inserat, 80)
	best := u.stelle("Best", inserat, 95)
	u.stelle("Tief", inserat, 40)
	u.stelle("Leer", "", 99)
	u.muss(u.Automatik(ctx))
	if len(u.modell.fragen) > 0 {
		t.Fatal("ohne Einstellung geschrieben")
	}
	u.einst.DossiersAbMatch = 70

	// Modell weg: nichts bleibt hängen, die Stelle kommt später wieder dran.
	u.modell.fehler = anschreiben.ErrNichtErreichbar
	if err := u.Automatik(ctx); err == nil || len(u.modell.fragen) != 1 {
		t.Fatalf("Fehler erwartet nach einer Frage: %v %d", err, len(u.modell.fragen))
	}
	if d := u.detail(best); d.Zustand != "" {
		t.Fatalf("ein Versuch ohne Ergebnis blieb: %+v", d)
	}
	u.modell.fehler = nil
	u.muss(u.Automatik(ctx))
	l, err := u.Liste(ctx)
	u.muss(err)
	if l.Heute != 2 || len(l.Stellen) != 2 || !u.detail(gut).Automatisch || u.detail(best).Zustand != model.AnschreibenEntwurf {
		t.Fatalf("%+v", l)
	}
	if u.druck.briefe[0].Betreff != "Bewerbung als Best" {
		t.Errorf("zuerst kam %q", u.druck.briefe[0].Betreff)
	}
	for i := range maxProTag {
		u.stelle("Weitere"+strconv.Itoa(i), inserat, 90)
	}
	u.muss(u.Automatik(ctx))
	if l, _ = u.Liste(ctx); l.Heute != maxProTag {
		t.Errorf("heute %d statt %d", l.Heute, maxProTag)
	}
}

func TestSeitenPruefungBeimSpeichern(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	a, err := u.Angaben.Aktuell()
	u.muss(err)
	u.druck.fehler = &vorlage.ZuLang{Saetze: []string{"Lebenslauf, Seite 1: Der Hauptteil ist zu lang"}}
	neu, s, err := u.AngabenSpeichern(ctx, a.Version, angaben.Angaben{Lebenslauf: a.Lebenslauf})
	if err != nil || !s.Geprueft || len(s.ZuLang) != 1 || neu.Version != a.Version+1 {
		t.Errorf("%+v %v", s, err)
	}
	u.druck.fehler = &vorlage.NichtErreichbar{Grund: "Der Browser-Dienst antwortet nicht."}
	if _, s, err = u.AngabenSpeichern(ctx, -1, angaben.Angaben{Lebenslauf: a.Lebenslauf}); err != nil || s.Geprueft || s.Grund == "" {
		t.Errorf("%+v %v", s, err)
	}
	if _, _, err = u.AngabenSpeichern(ctx, a.Version, angaben.Angaben{Lebenslauf: a.Lebenslauf}); !errors.Is(err, angaben.ErrVeraltet) {
		t.Errorf("alte Fassung: %v", err)
	}
}

// Während ein neues PDF entsteht, gilt keine alte Freigabe, und andere Stellen warten nicht darauf.
func TestWaehrendDemDrucken(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id, andere := u.stelle("Schreinerin", inserat, 0), u.stelle("Polier", inserat, 0)
	u.muss(u.Schreiben(ctx, id, ""))
	u.muss(u.Schreiben(ctx, andere, ""))
	u.Warten()
	u.muss(u.Freigeben(ctx, id, u.detail(id).Pruefsumme))
	abgelehnt(t, u.TeileSetzen(ctx, id, &model.BriefTeil{Text: einDu, Beleg: beleg}, nil), "nur im Dashboard", true)
	a, err := u.Angaben.Aktuell()
	u.muss(err)
	lief := false
	u.druck.dabei = func() {
		if lief {
			return
		}
		lief = true
		if !u.nichtFrei(id) {
			t.Error("die alte Freigabe gilt noch, während das neue PDF entsteht")
		}
		u.muss(u.Freigeben(ctx, andere, u.detail(andere).Pruefsumme))
		_, _, err := u.AngabenSpeichern(ctx, a.Version, angaben.Angaben{Brief: a.Brief})
		u.muss(err)
	}
	u.muss(u.Aendern(ctx, id, model.AnschreibenAenderung{}))
	if d := u.detail(id); !lief || d.Zustand != model.AnschreibenEntwurf || d.DossierVersion != 2 || !d.Veraltet {
		t.Errorf("%+v", d)
	}
}

// Ein verworfener Lauf, der noch auf das Modell wartet, überschreibt nichts, was danach kam.
func TestAlterLaufUeberschreibtNichts(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	erster := make(chan struct{})
	u.modell.warten = erster
	u.muss(u.Schreiben(ctx, id, ""))
	<-u.modell.gefragt
	u.muss(u.Verwerfen(ctx, id))
	hand := "Euer Inserat habe ich mit Interesse gelesen."
	u.muss(u.Aendern(ctx, id, model.AnschreibenAenderung{Einstieg: &hand}))
	u.muss(u.Schreiben(ctx, id, anschreiben.TeilFirmensatz))
	close(erster)
	u.Warten()
	if d := u.detail(id); d.Einstieg.Text != hand || d.Einstieg.Von != model.TeilHand || d.Zustand != model.AnschreibenEntwurf || d.DossierVersion != 2 {
		t.Errorf("%+v", d)
	}
}

// Scheitert das Modell, gehören die Texte weiter zum PDF, das der Nutzer sieht.
func TestTexteBleibenDieDesPDFs(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	id := u.stelle("Schreinerin", inserat, 0)
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	vorher := u.detail(id)
	if err := u.Store.InseratTextSetzen(ctx, id, strings.Repeat("Wir suchen Sie. Ihre Bewerbung senden Sie an Frau Beispiel. ", 5)); err != nil {
		t.Fatal(err)
	}
	u.modell.fehler = errors.New("abgeschnitten")
	u.muss(u.Schreiben(ctx, id, ""))
	u.Warten()
	if d := u.detail(id); d.Form != vorher.Form || d.Anrede != vorher.Anrede || d.Grund == "" || d.Zustand != model.AnschreibenEntwurf || d.Pruefsumme != vorher.Pruefsumme {
		t.Errorf("vorher %+v, nachher %+v", vorher, d)
	}
}

// Liegt es an der Stelle und nicht am Server, blockiert sie die anderen nicht.
func TestAutomatikBleibtNichtHaengen(t *testing.T) {
	ctx, u := context.Background(), aufbau(t)
	gut, best := u.stelle("Gut", inserat, 80), u.stelle("Best", inserat, 95)
	u.einst.DossiersAbMatch = 70
	u.modell.fehler = errors.New("Zeit abgelaufen")
	if err := u.Automatik(ctx); err == nil {
		t.Fatal("Fehler erwartet")
	}
	u.modell.fehler = nil
	u.muss(u.Automatik(ctx))
	if d := u.detail(best); d.Zustand != model.AnschreibenFehler || d.Grund == "" {
		t.Errorf("die Stelle mit dem Fehler: %+v", d)
	}
	if d := u.detail(gut); d.Zustand != model.AnschreibenEntwurf {
		t.Errorf("die nächste Stelle: %+v", d)
	}
}
