package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// fakeAdapter liefert vorgegebene Stellen und einen vorgegebenen Fehler.
type fakeAdapter struct {
	stellen []model.NeueStelle
	err     error
	aufrufe atomic.Int32
}

func (f *fakeAdapter) Art() string { return model.ArtFirma }
func (f *fakeAdapter) Suchen(context.Context, model.Quelle, *crawler.Client, config.Suche) ([]model.NeueStelle, error) {
	f.aufrufe.Add(1)
	return f.stellen, f.err
}

func neuerRunner(t *testing.T, a *fakeAdapter) (*Runner, model.Quelle) {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	q, err := st.QuelleAnlegen(context.Background(), "Muster AG", model.ArtFirma, "https://muster.example/jobs")
	if err != nil {
		t.Fatal(err)
	}
	r := &Runner{
		Store:   st,
		Adapter: map[string]crawler.Adapter{model.ArtFirma: a},
		Vorfilter: func(j model.Job) (string, string) {
			if j.Titel == "Praktikum" {
				return model.VorfilterAus, "Titel enthält «Praktikum»"
			}
			return model.VorfilterOK, ""
		},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return r, q
}

func stelle(titel string) model.NeueStelle {
	return model.NeueStelle{Titel: titel, Firma: "Muster AG", Ort: "Musterstadt", URL: "https://muster.example/jobs/" + titel}
}

func TestLaufSpeichertUndFiltert(t *testing.T) {
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support"), stelle("Praktikum")}}
	r, q := neuerRunner(t, a)
	r.durchgang(context.Background(), 0)

	jobs, _ := r.Store.Jobs(context.Background(), store.JobFilter{})
	if len(jobs) != 2 {
		t.Fatalf("erwartet 2 Stellen, bekam %d", len(jobs))
	}
	aus, _ := r.Store.Jobs(context.Background(), store.JobFilter{Vorfilter: model.VorfilterAus})
	if len(aus) != 1 || aus[0].Titel != "Praktikum" {
		t.Fatalf("Vorfilter: %+v", aus)
	}
	got, _ := r.Store.Quelle(context.Background(), q.ID)
	if got.Zustand != model.ZustandOK || got.LetzteAnzahl != 2 || got.LetzterLauf == nil {
		t.Fatalf("Quelle nicht nachgeführt: %+v", got)
	}
	laeufe, _ := r.Store.Laeufe(context.Background(), q.ID, 5)
	if len(laeufe) != 1 || laeufe[0].Neu != 2 || laeufe[0].Fehler != "" {
		t.Fatalf("Lauf: %+v", laeufe)
	}
	// Zweiter Lauf: nichts Neues.
	r.durchgang(context.Background(), 0)
	laeufe, _ = r.Store.Laeufe(context.Background(), q.ID, 5)
	if len(laeufe) != 2 || laeufe[0].Neu != 0 || laeufe[0].Gefunden != 2 {
		t.Fatalf("zweiter Lauf: %+v", laeufe)
	}
}

func TestSperreHaeltQuelleAnUndWirdNichtUmgangen(t *testing.T) {
	a := &fakeAdapter{
		stellen: []model.NeueStelle{stelle("Support")},
		err:     fmt.Errorf("%w: HTTP 429", crawler.ErrGesperrt),
	}
	r, q := neuerRunner(t, a)
	r.durchgang(context.Background(), 0)

	got, _ := r.Store.Quelle(context.Background(), q.ID)
	if got.Zustand != model.ZustandAngehalten || got.ZustandGrund == "" {
		t.Fatalf("Quelle müsste angehalten sein: %+v", got)
	}
	if jobs, _ := r.Store.Jobs(context.Background(), store.JobFilter{}); len(jobs) != 1 {
		t.Fatalf("Teilergebnis muss gespeichert bleiben, bekam %d", len(jobs))
	}
	// Zweiter Durchgang: der Adapter wird nicht mehr aufgerufen.
	r.durchgang(context.Background(), 0)
	if a.aufrufe.Load() != 1 {
		t.Fatalf("angehaltene Quelle wurde erneut abgefragt (%d Aufrufe)", a.aufrufe.Load())
	}
	// Erst nach dem Fortsetzen im Dashboard läuft sie wieder.
	_ = r.Store.QuelleZustandSetzen(context.Background(), q.ID, model.ZustandOK, "")
	a.err = nil
	r.durchgang(context.Background(), 0)
	if a.aufrufe.Load() != 2 {
		t.Fatalf("nach dem Fortsetzen erwartet 2 Aufrufe, bekam %d", a.aufrufe.Load())
	}
}

func TestAndererFehlerWirdWiederVersucht(t *testing.T) {
	a := &fakeAdapter{err: errors.New("Netz weg")}
	r, q := neuerRunner(t, a)
	r.durchgang(context.Background(), 0)
	got, _ := r.Store.Quelle(context.Background(), q.ID)
	if got.Zustand != model.ZustandFehler {
		t.Fatalf("Zustand %q", got.Zustand)
	}
	r.durchgang(context.Background(), 0)
	if a.aufrufe.Load() != 2 {
		t.Fatal("Fehlerzustand darf den nächsten Lauf nicht verhindern")
	}
}

func TestFehlerLaesstStellenNichtAblaufen(t *testing.T) {
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}}
	r, _ := neuerRunner(t, a)
	r.durchgang(context.Background(), 0)
	// Zweiter Lauf scheitert und sieht die Stelle nicht: sie darf nicht «abgelaufen» werden.
	time.Sleep(1100 * time.Millisecond) // Zeitstempel haben Sekundenauflösung
	a.stellen, a.err = nil, errors.New("Netz weg")
	r.durchgang(context.Background(), 0)
	jobs, _ := r.Store.Jobs(context.Background(), store.JobFilter{})
	if len(jobs) != 1 || jobs[0].Abgelaufen {
		t.Fatalf("Fehlerlauf hat die Stelle ablaufen lassen: %+v", jobs)
	}
	// Ein gelungener Lauf ohne die Stelle markiert sie als abgelaufen.
	time.Sleep(1100 * time.Millisecond)
	a.err = nil
	r.durchgang(context.Background(), 0)
	jobs, _ = r.Store.Jobs(context.Background(), store.JobFilter{})
	if !jobs[0].Abgelaufen {
		t.Fatal("Stelle müsste abgelaufen sein")
	}
}

func TestStartenIstNichtParallel(t *testing.T) {
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}}
	r, _ := neuerRunner(t, a)
	r.SetzeBasis(context.Background())
	for i := 0; i < 5; i++ {
		if err := r.Starten(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
	}
	r.Warten()
	if n := a.aufrufe.Load(); n < 1 || n > 5 {
		t.Fatalf("Aufrufe: %d", n)
	}
}

func TestNaechster(t *testing.T) {
	zrh, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Skip("keine Zeitzonen-Daten")
	}
	zeiten := []Uhrzeit{{6, 0}, {18, 0}}
	faelle := []struct {
		jetzt, erwartet string
	}{
		{"2027-01-10T05:00:00+01:00", "2027-01-10T06:00:00+01:00"},
		{"2027-01-10T06:00:00+01:00", "2027-01-10T18:00:00+01:00"}, // genau jetzt zählt nicht
		{"2027-01-10T19:00:00+01:00", "2027-01-11T06:00:00+01:00"},
		{"2027-03-27T19:00:00+01:00", "2027-03-28T06:00:00+02:00"}, // Sommerzeit beginnt in der Nacht
	}
	for _, f := range faelle {
		jetzt, _ := time.Parse(time.RFC3339, f.jetzt)
		erw, _ := time.Parse(time.RFC3339, f.erwartet)
		if got := Naechster(jetzt, zeiten, zrh); !got.Equal(erw) {
			t.Errorf("%s: erwartet %s, bekam %s", f.jetzt, f.erwartet, got.Format(time.RFC3339))
		}
	}
}

func TestUhrzeitenLesen(t *testing.T) {
	if z, err := UhrzeitenLesen(nil); err != nil || len(z) != 4 {
		t.Fatalf("Vorgabe: %v %v", z, err)
	}
	if _, err := UhrzeitenLesen([]string{"25:00"}); err == nil {
		t.Fatal("25:00 muss scheitern")
	}
	if _, err := UhrzeitenLesen([]string{"abc"}); err == nil {
		t.Fatal("abc muss scheitern")
	}
}

// teilAdapter liest nur einen Ausschnitt: was er nicht sieht, ist deshalb nicht abgelaufen.
type teilAdapter struct{ fakeAdapter }

func (*teilAdapter) Teillauf() bool { return true }

func TestTeillaufLaesstStellenNichtAblaufen(t *testing.T) {
	a := &teilAdapter{fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}}}
	r, _ := neuerRunner(t, &a.fakeAdapter)
	r.Adapter[model.ArtFirma] = a
	r.durchgang(context.Background(), 0)
	time.Sleep(1100 * time.Millisecond)
	a.stellen = nil
	r.durchgang(context.Background(), 0)
	jobs, _ := r.Store.Jobs(context.Background(), store.JobFilter{})
	if len(jobs) != 1 || jobs[0].Abgelaufen {
		t.Fatalf("Teillauf hat die Stelle ablaufen lassen: %+v", jobs)
	}
}

func TestVorfilterNeuNachJedemDurchgang(t *testing.T) {
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}}
	r, _ := neuerRunner(t, a)
	var n int
	r.VorfilterNeu = func(context.Context) { n++ }
	r.durchgang(context.Background(), 0)
	r.durchgang(context.Background(), 0)
	if n != 2 {
		t.Fatalf("erwartet 2 Aufrufe, bekam %d", n)
	}
}

func TestTextErgaenzenLaeuftNurNachDurchgangUeberAlleQuellen(t *testing.T) {
	r, q := neuerRunner(t, &fakeAdapter{})
	var n atomic.Int32
	r.TextErgaenzen = func(context.Context) { n.Add(1) }

	r.durchgang(context.Background(), q.ID) // eine einzelne Quelle: keine Textsuche
	if n.Load() != 0 {
		t.Fatalf("Textsuche nach Einzelquelle: %d", n.Load())
	}
	r.durchgang(context.Background(), 0)
	if n.Load() != 1 {
		t.Fatalf("Textsuche nach dem Durchgang: %d, erwartet 1", n.Load())
	}
}

func TestNachlaufLaeuftNachJedemDurchgang(t *testing.T) {
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}}
	r, q := neuerRunner(t, a)
	var gesehen atomic.Int32
	r.Nachlauf = func(ctx context.Context) {
		// Die neuen Stellen sind schon gespeichert, wenn der Nachlauf startet.
		if jobs, _ := r.Store.Jobs(ctx, store.JobFilter{}); len(jobs) == 1 {
			gesehen.Add(1)
		}
	}
	r.durchgang(context.Background(), 0)
	r.durchgang(context.Background(), q.ID) // auch ein Lauf für eine einzelne Quelle
	if n := gesehen.Load(); n != 2 {
		t.Fatalf("Nachlauf %d-mal mit gespeicherter Stelle, erwartet 2", n)
	}

	// Nach dem Ende des Programms (ctx abgebrochen) startet kein Nachlauf mehr.
	ctx, ab := context.WithCancel(context.Background())
	ab()
	r.durchgang(ctx, 0)
	if n := gesehen.Load(); n != 2 {
		t.Fatalf("Nachlauf nach Abbruch: %d", n)
	}
}

// artAdapter trägt seinen Aufruf in eine gemeinsame Liste ein.
type artAdapter struct {
	art     string
	liste   *[]string
	err     error
	stellen []model.NeueStelle
}

func (a *artAdapter) Art() string { return a.art }
func (a *artAdapter) Suchen(context.Context, model.Quelle, *crawler.Client, config.Suche) ([]model.NeueStelle, error) {
	*a.liste = append(*a.liste, a.art)
	return a.stellen, a.err
}

func TestJobMailsLaufenZuerstUndFehlerStopptNichts(t *testing.T) {
	ctx := context.Background()
	r, firma := neuerRunner(t, &fakeAdapter{})
	// «Zeta» kommt im Alphabet nach der Firma: ohne Sortierung liefe die Mail zuletzt.
	mail, _ := r.Store.QuelleAnlegen(ctx, "Zeta Job-Mails", model.ArtMail, "")
	r.Store.QuelleAnlegen(ctx, "Alt Mails", model.ArtMail, "") // eine zweite Mail-Quelle: auch sie läuft vor der Firma

	var liste []string
	r.Adapter = map[string]crawler.Adapter{
		model.ArtFirma: &artAdapter{art: model.ArtFirma, liste: &liste, stellen: []model.NeueStelle{stelle("Support")}},
		model.ArtMail:  &artAdapter{art: model.ArtMail, liste: &liste, err: errors.New("Mail: Anmeldung abgelehnt")},
	}
	r.durchgang(ctx, 0)

	// Beide Mail-Quellen kommen vor der Firma dran; die Firma läuft trotz des Mail-Fehlers.
	if len(liste) != 3 || liste[0] != model.ArtMail || liste[1] != model.ArtMail || liste[2] != model.ArtFirma {
		t.Fatalf("Reihenfolge: %v", liste)
	}
	if q, _ := r.Store.Quelle(ctx, mail.ID); q.Zustand != model.ZustandFehler || q.ZustandGrund == "" {
		t.Errorf("Mail-Fehler muss den Zustand «fehler» setzen: %+v", q)
	}
	if q, _ := r.Store.Quelle(ctx, firma.ID); q.Zustand != model.ZustandOK || q.LetzteAnzahl != 1 {
		t.Errorf("Firma: %+v", q)
	}

	// Ohne Adapter (keine Zugangsdaten) bleibt die Mail-Quelle ruhig: kein Lauf, keine Meldung.
	delete(r.Adapter, model.ArtMail)
	liste = nil
	r.Store.QuelleZustandSetzen(ctx, mail.ID, model.ZustandOK, "")
	r.durchgang(ctx, 0)
	if len(liste) != 1 || liste[0] != model.ArtFirma {
		t.Fatalf("ohne Mail-Adapter: %v", liste)
	}
	if q, _ := r.Store.Quelle(ctx, mail.ID); q.Zustand != model.ZustandOK || q.ZustandGrund != "" {
		t.Errorf("Quelle ohne Adapter muss ruhig bleiben: %+v", q)
	}
}

// Der Rang des Textes folgt der Art der Quelle (Firmenseite 3), egal was der Adapter setzt.
func TestLaufSetztTextRangAusDerArtDerQuelle(t *testing.T) {
	s := stelle("Support")
	s.Text, s.TextRang = "Originaltext", model.TextRangZusammenfassung
	r, _ := neuerRunner(t, &fakeAdapter{stellen: []model.NeueStelle{s}})
	r.durchgang(context.Background(), 0)
	jobs, _ := r.Store.Jobs(context.Background(), store.JobFilter{})
	if len(jobs) != 1 || jobs[0].TextRang != model.TextRangFirmenseite {
		t.Fatalf("Rang: %+v", jobs)
	}
}
