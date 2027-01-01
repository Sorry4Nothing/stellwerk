package versand

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// dossiers liefert eine PDF, die bei jedem Bau andere Bytes hat, wie die echte.
type dossiers struct {
	ordner string
	quelle string
	fehler error
	n      int
	danach func() // nach jedem Lesen der Quelle
}

func (d *dossiers) Datei(context.Context, int64, int, string) (string, error) {
	return filepath.Join(d.ordner, "bau.pdf"), nil
}
func (d *dossiers) Quelle(context.Context, int64, int) (string, error) {
	quelle := d.quelle
	if d.danach != nil {
		d.danach()
	}
	return quelle, d.fehler
}
func (d *dossiers) Bewerbung(ctx context.Context, _ int64, version int) (model.BewerbungPDF, error) {
	d.n++
	p, _ := d.Datei(ctx, 0, 0, "")
	if err := os.WriteFile(p, fmt.Appendf(nil, "%%PDF-1.4 Bau %d", d.n), 0o600); err != nil {
		return model.BewerbungPDF{}, err
	}
	summe, n, err := ablage.Pruefsumme(p)
	return model.BewerbungPDF{Version: version, Groesse: n, SHA256: summe, Beilagen: []string{"Zeugnis.pdf"}, Quelle: d.quelle}, err
}

type umgebung struct {
	*Dienst
	t          *testing.T
	conn       *sql.DB
	dos        *dossiers
	uhr        time.Time
	job        int64
	post       []string // Empfänger der gesendeten Mails
	mails      [][]byte
	antwort    error
	imPostfach bool
	postfach   error
	beilagen   []string
}

func aufbau(t *testing.T, modus string) *umgebung {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	u := &umgebung{t: t, conn: conn, uhr: time.Now().Truncate(time.Second), beilagen: []string{"Zeugnis.pdf"}, dos: &dossiers{ordner: t.TempDir(), quelle: "dossier:beilagen"}}
	st := store.NewMitUhr(conn, func() time.Time { return u.uhr }) // dieselbe Uhr wie der Dienst
	zone, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	u.Dienst = Neu(Angaben{Store: st, Dossiers: u.dos, DatenOrdner: t.TempDir(), Zone: zone,
		Konfig: config.Versand{User: "ich@muster.example", Passwort: "geheim", Modus: modus},
		Beilagen: func(context.Context, int64) (model.BeilagenWahl, error) {
			return model.BeilagenWahl{Namen: u.beilagen}, nil
		},
		Gesendet: func(context.Context, string) (bool, error) { return u.imPostfach, u.postfach },
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil))})
	u.Dienst.jetzt = func() time.Time { return u.uhr }
	u.pause = 0
	u.senden = func(_ context.Context, _, an string, mail []byte) error {
		// Vor dem Senden muss die Message-ID in der Datenbank stehen, sonst liesse sich ein Absturz nicht klären.
		if v, err := st.VersandLesen(ctx, u.job); err != nil || v.Zustand != model.VersandLaeuft || !strings.Contains(string(mail), v.MessageID) || v.MessageID == "" {
			t.Errorf("beim Senden: %+v %v", v, err)
		}
		u.post, u.mails = append(u.post, an), append(u.mails, mail)
		return u.antwort
	}
	u.job = u.stelle("Muster AG", "bewerbung@muster-ag.example")
	return u
}

func (u *umgebung) stelle(firma, adresse string) int64 {
	u.t.Helper()
	ctx := context.Background()
	q, err := u.Store.QuelleAnlegen(ctx, firma, model.ArtPortal, "")
	if err != nil {
		u.t.Fatal(err)
	}
	j, _, err := u.Store.StelleSpeichern(ctx, model.NeueStelle{QuelleID: q.ID, Titel: "Entwickler", Firma: firma, Ort: "Musterstadt", URL: "https://muster.example/" + strings.ReplaceAll(firma, " ", "")})
	if err != nil {
		u.t.Fatal(err)
	}
	if err := u.Store.BewerbungswegVorschlagen(ctx, j.ID, model.Bewerbungsweg{Art: model.WegMail, Adresse: adresse, Fundstelle: model.FundstelleInserat, AusInserat: true}); err != nil {
		u.t.Fatal(err)
	}
	u.dossier(j.ID)
	return j.ID
}

func (u *umgebung) dossier(job int64) {
	u.t.Helper()
	d, err := u.Store.DossierAnlegen(context.Background(), job, `{"person":{"name":"Erika Muster"}}`)
	if err == nil {
		err = u.Store.DossierDateien(context.Background(), d.ID, "a.docx", "a.pdf")
	}
	if err != nil {
		u.t.Fatal(err)
	}
}

func (u *umgebung) pruefen() string {
	u.t.Helper()
	d, err := u.Detail(context.Background(), u.job)
	if err == nil {
		err = u.Geprueft(context.Background(), u.job, d.Empfaenger, d.Betreff, d.Text)
	}
	if err != nil {
		u.t.Fatal(err)
	}
	return u.detail().Pruefsumme
}

func (u *umgebung) detail() model.VersandDetail {
	u.t.Helper()
	d, err := u.Detail(context.Background(), u.job)
	if err != nil {
		u.t.Fatal(err)
	}
	return d
}

func (u *umgebung) freigeben(summe, datum, zeit string) string {
	u.t.Helper()
	erg, err := u.Freigeben(context.Background(), []model.Freigabe{{JobID: u.job, Pruefsumme: summe}}, datum, zeit)
	if err != nil {
		return err.Error()
	}
	return erg[0].Fehler
}

func (u *umgebung) erwarte(stand string, mails int) model.VersandDetail {
	u.t.Helper()
	d := u.detail()
	if d.Stand != stand || len(u.post) != mails {
		u.t.Fatalf("erwartet %s mit %d Mails, bekam %s (%s) mit %v", stand, mails, d.Stand, d.Grund, u.post)
	}
	return d
}

func TestPruefenFreigebenVerschicken(t *testing.T) {
	u := aufbau(t, model.VersandEin)
	ctx := context.Background()
	d := u.erwarte(model.VersandEntwurf, 0)
	if d.Empfaenger != "bewerbung@muster-ag.example" || d.Betreff != "Bewerbung als Entwickler" || !strings.HasSuffix(d.Text, "Erika Muster") || d.Pruefsumme != "" {
		t.Fatalf("Vorschlag: %+v", d)
	}
	if f := u.freigeben("", "", ""); f == "" {
		t.Fatal("ungeprüft freigegeben")
	}
	summe := u.pruefen()
	d = u.erwarte(model.VersandBereit, 0)
	if d.Datei == nil || d.Datei.Name != "Bewerbung Erika Muster.pdf" || !d.WegBestaetigt {
		t.Fatalf("geprüft: %+v", d)
	}
	if f := u.freigeben("falsch", "", ""); f == "" {
		t.Fatal("fremde Prüfsumme angenommen")
	}
	if f := u.freigeben(summe, "", ""); f != "" {
		t.Fatal(f)
	}
	u.runde(ctx)
	d = u.erwarte(model.VersandVerschickt, 1)
	if d.VerschicktAm == nil || !d.VerschicktAm.Equal(u.uhr) {
		t.Fatalf("Sendezeit: %v", d.VerschicktAm)
	}
	j, _ := u.Store.Job(ctx, u.job)
	if j.Status != model.StatusBeworben || j.BeworbenAm == nil || !j.BeworbenAm.Equal(u.uhr) {
		t.Fatalf("Stelle: %s %v", j.Status, j.BeworbenAm)
	}
	v, _ := u.Store.VersandLesen(ctx, u.job)
	if eml, err := os.ReadFile(filepath.Join(filepath.Dir(u.pfad(*v)), "gesendet.eml")); err != nil || string(eml) != string(u.mails[0]) {
		t.Fatalf("verschickte Fassung nicht abgelegt: %v", err)
	}
	// Danach geht nichts mehr: nicht nochmals freigeben, prüfen oder abbrechen, und keine weitere Mail.
	if u.freigeben(summe, "", "") == "" || u.Geprueft(ctx, u.job, "a@b.example", "x", "y") == nil || u.Abbrechen(ctx, u.job) == nil || u.Klaeren(ctx, u.job, false) == nil {
		t.Fatal("verschickte Bewerbung liess sich ändern")
	}
	u.runde(ctx)
	u.erwarte(model.VersandVerschickt, 1)
	if m, err := u.Monat(ctx); err != nil || m.Verschickt != 1 {
		t.Fatalf("Monat: %+v %v", m, err)
	}
}

func TestDoppelklick(t *testing.T) {
	u := aufbau(t, model.VersandEin)
	ctx := context.Background()
	summe := u.pruefen()
	var gut atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if erg, err := u.Freigeben(ctx, []model.Freigabe{{JobID: u.job, Pruefsumme: summe}}, "", ""); err == nil && erg[0].OK {
				gut.Add(1)
			}
		})
	}
	wg.Wait()
	if gut.Load() == 0 {
		t.Fatal("keine Freigabe angenommen")
	}
	// Selbst wenn zwei Schleifen dieselbe fällige Zeile sehen, darf nur eine senden.
	v, _ := u.Store.VersandLesen(ctx, u.job)
	for range 2 {
		if err := u.verschicken(ctx, *v); err != nil && !errors.Is(err, store.ErrVersandLaeuft) {
			t.Fatal(err)
		}
	}
	u.erwarte(model.VersandVerschickt, 1)
}

func TestTestmodus(t *testing.T) {
	u := aufbau(t, model.VersandTest)
	ctx := context.Background()
	summe := u.pruefen()
	if f := u.freigeben(summe, "", ""); f != "" {
		t.Fatal(f)
	}
	u.runde(ctx)
	d := u.erwarte(model.VersandBereit, 1)
	if u.post[0] != "ich@muster.example" || !strings.Contains(string(u.mails[0]), "Subject: [TEST] Bewerbung") || strings.Contains(string(u.mails[0]), "muster-ag.example") {
		t.Fatalf("Testmail: %v\n%s", u.post, u.mails[0])
	}
	if j, _ := u.Store.Job(ctx, u.job); j.Status != model.StatusGefunden || j.BeworbenAm != nil || d.TestAm == nil {
		t.Fatalf("Test hat die Stelle geändert: %s %+v", j.Status, d)
	}
	// Im Test freigegeben, danach scharf geschaltet: es geht nichts raus.
	u.freigeben(summe, "", "")
	u.Konfig.Modus = model.VersandEin
	u.runde(ctx)
	u.erwarte(model.VersandBereit, 1)
}

func TestAusgeschaltet(t *testing.T) {
	u := aufbau(t, model.VersandAus)
	if f := u.freigeben(u.pruefen(), "", ""); !strings.Contains(f, "ausgeschaltet") {
		t.Fatal(f)
	}
	u.runde(context.Background())
	u.erwarte(model.VersandBereit, 0)
}

func TestAenderungNachDerFreigabe(t *testing.T) {
	ctx := context.Background()
	for name, aendern := range map[string]func(u *umgebung){
		"eingefrorene Datei": func(u *umgebung) {
			v, _ := u.Store.VersandLesen(ctx, u.job)
			os.Remove(u.pfad(*v))
			os.WriteFile(u.pfad(*v), []byte("anders"), 0o600)
		},
		"Datei weg":        func(u *umgebung) { v, _ := u.Store.VersandLesen(ctx, u.job); os.Remove(u.pfad(*v)) },
		"Beilage geändert": func(u *umgebung) { u.dos.quelle = "dossier:andere" },
		"Beilage gelöscht": func(u *umgebung) { u.dos.fehler = os.ErrNotExist },
		"andere Auswahl":   func(u *umgebung) { u.beilagen = nil },
		"neues Dossier":    func(u *umgebung) { u.dossier(u.job) },
		"anderer Empfänger": func(u *umgebung) {
			if err := u.Store.BewerbungswegSetzen(ctx, u.job, model.Bewerbungsweg{Art: model.WegMail, Adresse: "neu@muster-ag.example"}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			u := aufbau(t, model.VersandEin)
			summe := u.pruefen()
			if f := u.freigeben(summe, "", ""); f != "" {
				t.Fatal(f)
			}
			aendern(u)
			u.zuletzt = u.uhr // die Prüfung direkt vor dem Senden muss reichen
			u.runde(ctx)
			if d := u.erwarte(model.VersandEntwurf, 0); d.Grund == "" {
				t.Fatal("ohne Grund")
			}
			if u.freigeben(summe, "", "") == "" {
				t.Fatal("alte Freigabe gilt noch")
			}
		})
	}
	t.Run("Ablage nur nicht erreichbar", func(t *testing.T) {
		u := aufbau(t, model.VersandEin)
		u.freigeben(u.pruefen(), "", "")
		u.dos.quelle, u.dos.fehler = "dossier:", fmt.Errorf("NAS: %w", ablage.ErrNichtErreichbar)
		u.runde(ctx)
		u.erwarte(model.VersandVerschickt, 1)
	})
	t.Run("Stelle schon beworben", func(t *testing.T) {
		u := aufbau(t, model.VersandEin)
		u.freigeben(u.pruefen(), "", "")
		if err := u.Store.StatusSetzen(ctx, u.job, model.StatusBeworben, "von Hand"); err != nil {
			t.Fatal(err)
		}
		u.runde(ctx)
		if len(u.post) != 0 {
			t.Fatal("trotzdem verschickt")
		}
	})
}

func TestPlanenAbbrechenVerpassen(t *testing.T) {
	ctx := context.Background()
	u := aufbau(t, model.VersandEin)
	summe := u.pruefen()
	morgen := u.uhr.In(u.Zone).Add(24 * time.Hour)
	datum, zeit := morgen.Format("2006-01-02"), morgen.Format("15:04")
	for _, f := range [][2]string{{"2020-01-01", "08:00"}, {"2999-01-01", "08:00"}, {"morgen", "8"}} {
		if u.freigeben(summe, f[0], f[1]) == "" {
			t.Errorf("%v angenommen", f)
		}
	}
	if f := u.freigeben(summe, datum, zeit); f != "" {
		t.Fatal(f)
	}
	u.runde(ctx)
	u.erwarte(model.VersandGeplant, 0)
	if err := u.Abbrechen(ctx, u.job); err != nil {
		t.Fatal(err)
	}
	start := u.uhr
	u.uhr = start.Add(25 * time.Hour)
	u.runde(ctx)
	u.erwarte(model.VersandBereit, 0)

	// Der Server war zur geplanten Zeit aus: bis 2 Stunden wird nachgeholt, danach nicht mehr.
	u.uhr = start
	u.freigeben(summe, datum, zeit)
	u.uhr = start.Add(26*time.Hour + time.Minute)
	u.runde(ctx)
	u.erwarte(model.VersandVerpasst, 0)
	u.uhr = start
	if f := u.freigeben(summe, datum, zeit); f != "" {
		t.Fatal(f)
	}
	u.uhr = start.Add(25*time.Hour + 50*time.Minute)
	u.runde(ctx)
	u.erwarte(model.VersandVerschickt, 1)
}

func TestSendefehler(t *testing.T) {
	ctx := context.Background()
	u := aufbau(t, model.VersandEin)
	u.freigeben(u.pruefen(), "", "")
	u.antwort = &Abgelehnt{Grund: "Empfänger unbekannt."}
	u.runde(ctx)
	u.runde(ctx)
	d := u.erwarte(model.VersandFehlgeschlagen, 1) // nie von selbst nochmals
	if j, _ := u.Store.Job(ctx, u.job); j.Status != model.StatusGefunden {
		t.Fatal(j.Status)
	}
	u.antwort = nil
	if f := u.freigeben(d.Pruefsumme, "", ""); f != "" {
		t.Fatal(f)
	}
	u.runde(ctx)
	u.erwarte(model.VersandVerschickt, 2)

	for name, f := range map[string]struct {
		da     bool
		fehler error
		stand  string
	}{
		"im Postfach gefunden": {true, nil, model.VersandVerschickt},
		"nicht gefunden":       {false, nil, model.VersandUnklar},
		"Postfach nicht da":    {false, errors.New("weg"), model.VersandUnklar},
	} {
		t.Run(name, func(t *testing.T) {
			u := aufbau(t, model.VersandEin)
			u.freigeben(u.pruefen(), "", "")
			u.antwort, u.imPostfach, u.postfach = &unklarFehler{io.EOF}, f.da, f.fehler
			u.runde(ctx)
			u.runde(ctx)
			u.erwarte(f.stand, 1)
		})
	}
}

// Der Server stürzt nach dem Speichern der Message-ID ab. Nach dem Neustart wird nur nachgesehen, nie gesendet.
func TestNeustartMittenImVersand(t *testing.T) {
	ctx := context.Background()
	for _, da := range []bool{true, false} {
		u := aufbau(t, model.VersandEin)
		summe := u.pruefen()
		u.freigeben(summe, "", "")
		v, _ := u.Store.VersandLesen(ctx, u.job)
		if err := u.Store.VersandBeginnen(ctx, *v, "id@muster.example"); err != nil {
			t.Fatal(err)
		}
		if u.freigeben(summe, "", "") == "" {
			t.Fatal("laufender Versand nochmals freigegeben")
		}
		u.imPostfach = da
		u.runde(ctx)
		if da {
			u.erwarte(model.VersandVerschickt, 0)
			continue
		}
		u.erwarte(model.VersandUnklar, 0)
		if u.freigeben(summe, "", "") == "" {
			t.Fatal("unklarer Versand nochmals freigegeben")
		}
		if err := u.Klaeren(ctx, u.job, true); err != nil {
			t.Fatal(err)
		}
		u.erwarte(model.VersandVerschickt, 0)
	}
}

func TestStand(t *testing.T) {
	ctx := context.Background()
	u := aufbau(t, model.VersandEin)
	for _, f := range []struct {
		weg   model.Bewerbungsweg
		stand string
	}{
		{model.Bewerbungsweg{Art: model.WegKeiner}, model.VersandVonHand},
		{model.Bewerbungsweg{Art: model.WegFormular, Adresse: "https://muster-ag.example/bewerben"}, model.VersandVonHand},
		{model.Bewerbungsweg{Art: model.WegMail, Adresse: "jobs@muster-ag.example"}, model.VersandEntwurf},
	} {
		if err := u.Store.BewerbungswegSetzen(ctx, u.job, f.weg); err != nil {
			t.Fatal(err)
		}
		if d := u.erwarte(f.stand, 0); f.stand == model.VersandVonHand && d.Grund == "" {
			t.Errorf("%s ohne Grund", f.weg.Art)
		}
	}
	for _, f := range [][3]string{{"", "B", "T"}, {"kein", "B", "T"}, {"a@b.example", "B\r\nBcc: x@y.example", "T"}, {"a@b.example", "", "T"}, {"a@b.example", "B", " "}, {"x@jobs.ch", "B", "T"}} {
		if err := u.Geprueft(ctx, u.job, f[0], f[1], f[2]); err == nil {
			t.Errorf("%q angenommen", f)
		}
	}
	u.erwarte(model.VersandEntwurf, 0)
}

func TestZeitpunktSommerzeit(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct{ datum, zeit, utc string }{
		{"2027-03-27", "08:00", "2027-03-27T07:00:00Z"}, // Winterzeit
		{"2027-03-28", "08:00", "2027-03-28T06:00:00Z"}, // ab diesem Tag Sommerzeit
		{"2027-03-28", "02:30", ""},                     // gibt es nicht
		{"2027-10-31", "02:30", "2027-10-31T00:30:00Z"}, // gibt es zweimal: die frühere
		{"2027-10-31", "08:00", "2027-10-31T07:00:00Z"},
		{"2027-02-30", "08:00", ""}, {"", "08:00", ""}, {"2027-01-01", "8:00", ""},
	} {
		z, err := zeitpunkt(f.datum, f.zeit, zone)
		if f.utc == "" {
			if err == nil {
				t.Errorf("%s %s angenommen: %v", f.datum, f.zeit, z)
			}
			continue
		}
		if err != nil || z.UTC().Format(time.RFC3339) != f.utc {
			t.Errorf("%s %s: %v %v", f.datum, f.zeit, z.UTC(), err)
		}
	}
}

func TestAdresseAusDemTextBeimOeffnen(t *testing.T) {
	u := aufbau(t, model.VersandTest)
	ctx := context.Background()
	j, _, err := u.Store.StelleSpeichern(ctx, model.NeueStelle{Titel: "Supporter", Firma: "Neu AG", Ort: "Musterstadt", Text: "Bewerbung an jobs@neu-ag.example."})
	if err != nil {
		t.Fatal(err)
	}
	u.job = j.ID
	u.dossier(j.ID)
	if d := u.detail(); d.Empfaenger != "jobs@neu-ag.example" || d.Weg.AusInserat || d.Weg.Fundstelle == model.FundstelleInserat || d.WegBestaetigt {
		t.Errorf("Detail = %+v", d)
	}
}

// Die Mail spricht die Firma an wie das Anschreiben: wie im Inserat, im Zweifel «Sie». Was der Nutzer im Brief wählt, gilt.
func TestMailtextMitDerselbenAnredeWieDerBrief(t *testing.T) {
	ctx, u := context.Background(), aufbau(t, model.VersandTest)
	detail := func() model.VersandDetail {
		t.Helper()
		d, err := u.Detail(ctx, u.job)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	pruefen := func(was, mit, ohne string) {
		t.Helper()
		if text := detail().Text; !strings.Contains(text, mit) || strings.Contains(text, ohne) {
			t.Errorf("%s: %q", was, text)
		}
	}
	pruefen("ohne Text", "bei Ihnen", "euch")
	if err := u.Store.InseratTextSetzen(ctx, u.job, "Du entwickelst mit uns Software. Dein Team freut sich auf deine Ideen."); err != nil {
		t.Fatal(err)
	}
	pruefen("Du-Inserat", "bei euch", "Ihnen")

	// Eigenes Anschreiben in der Sie-Form, noch nicht freigegeben.
	d, err := u.Store.DossierAnlegen(ctx, u.job, `{"person":{"name":"Alex Muster"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := u.Store.DossierDateien(ctx, d.ID, "1/v2/Anschreiben.pdf", "1/v2/b.pdf"); err != nil {
		t.Fatal(err)
	}
	brief := model.Anschreiben{JobID: u.job, Zustand: model.AnschreibenEntwurf, DossierVersion: d.Version, Teile: model.BriefTeile{Form: model.AnredeSie}}
	if err := u.Store.AnschreibenSpeichern(ctx, brief); err != nil {
		t.Fatal(err)
	}
	pruefen("Brief in Sie-Form", "bei Ihnen", "euch")

	// Ohne Freigabe des Anschreibens lässt sich die Bewerbung nicht prüfen, und eine zurückgezogene Freigabe hebt die Prüfung auf.
	geprueft := func() error { return u.Geprueft(ctx, u.job, "bewerbung@muster-ag.example", "Bewerbung", "Text") }
	if err := geprueft(); err == nil || !strings.Contains(err.Error(), "Anschreiben zuerst frei") {
		t.Fatalf("ohne Freigabe: %v", err)
	}
	brief.Zustand = model.AnschreibenFreigegeben
	if err := errors.Join(u.Store.AnschreibenSpeichern(ctx, brief), geprueft()); err != nil {
		t.Fatal(err)
	}
	if s := detail().Stand; s != model.VersandBereit {
		t.Fatalf("Stand %q", s)
	}
	// Die letzte Sperre gilt auch, wenn die Freigabe erst nach dem letzten Blick auf den Stand wegfällt.
	if err := u.Store.VersandFreigeben(ctx, u.job, detail().Pruefsumme, model.VersandTest, u.uhr); err != nil {
		t.Fatal(err)
	}
	geplant, err := u.Store.VersandLesen(ctx, u.job)
	if err != nil {
		t.Fatal(err)
	}
	brief.Zustand = model.AnschreibenVerworfen
	if err := u.Store.AnschreibenSpeichern(ctx, brief); err != nil {
		t.Fatal(err)
	}
	if err := u.Store.VersandBeginnen(ctx, *geplant, "id"); !errors.Is(err, store.ErrVersandLaeuft) {
		t.Errorf("Versand ohne Freigabe begonnen: %v", err)
	}
	if d := detail(); d.Stand != model.VersandEntwurf || !strings.Contains(d.Grund, "nicht mehr freigegeben") {
		t.Errorf("nach dem Verwerfen: %q %q", d.Stand, d.Grund)
	}

	// Der geprüfte Text war der Vorschlag: wechselt der Brief die Anrede, zieht er mit. Eigener Text bleibt.
	form := func(zustand, f string) {
		t.Helper()
		brief.Zustand, brief.Teile.Form = zustand, f
		if err := u.Store.AnschreibenSpeichern(ctx, brief); err != nil {
			t.Fatal(err)
		}
	}
	for _, eigen := range []bool{false, true} {
		form(model.AnschreibenFreigegeben, model.AnredeSie)
		text := anschreiben.Mailtext(model.AnredeSie, "Entwickler", "Alex Muster")
		if eigen {
			text += "\n\nPS: Ich melde mich bei Ihnen."
		}
		if err := u.Geprueft(ctx, u.job, "bewerbung@muster-ag.example", "Bewerbung", text); err != nil {
			t.Fatal(err)
		}
		form(model.AnschreibenEntwurf, model.AnredeDu)
		if d := detail(); eigen && d.Text != text || !eigen && d.Text != anschreiben.Mailtext(model.AnredeDu, "Entwickler", "Alex Muster") {
			t.Errorf("eigener Text %v: %q", eigen, d.Text)
		}
	}
}
