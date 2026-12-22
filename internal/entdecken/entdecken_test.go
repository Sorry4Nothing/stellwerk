package entdecken

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const stelleJSON = `<script type="application/ld+json">{"@type":"JobPosting","title":"Beispielstelle"}</script>`

// attrappe liefert gespeicherte Seiten oder Fehler und merkt sich die Abrufe.
type attrappe struct {
	mu        sync.Mutex
	seiten    map[string]string
	fehler    map[string]error
	abgerufen []string
	bei       func() // optional: wird bei jedem Abruf aufgerufen
}

func (a *attrappe) Holen(_ context.Context, adresse string) (*crawler.Antwort, error) {
	a.mu.Lock()
	a.abgerufen = append(a.abgerufen, adresse)
	a.mu.Unlock()
	if a.bei != nil {
		a.bei()
	}
	if err := a.fehler[adresse]; err != nil {
		return nil, err
	}
	body, ok := a.seiten[adresse]
	if !ok {
		return &crawler.Antwort{URL: adresse, Status: 404}, nil
	}
	return &crawler.Antwort{URL: adresse, Status: 200, Body: []byte(body)}, nil
}

type festeFirmen struct {
	liste  []Firma
	fehler error
	aufruf int
}

func (f *festeFirmen) Firmen(context.Context, model.Punkt, int) ([]Firma, error) {
	f.aufruf++
	return f.liste, f.fehler
}

func neuerDienst(t *testing.T, a *attrappe, f *festeFirmen) (*Dienst, *store.Store) {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	return &Dienst{Speicher: st, Firmen: f, Client: a, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Parallel: 1}, st
}

func TestRundeLegtQuelleNurMitStellenAn(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{
		seiten: map[string]string{
			"https://mit-stellen.example/":            `<a href="/de/karriere">Karriere</a>`,
			"https://mit-stellen.example/de/karriere": stelleJSON,
			"https://ohne-seite.example/":             `<a href="/kontakt">Kontakt</a>`,
			"https://leere-seite.example/":            `<a href="/jobs">Jobs</a>`,
			"https://leere-seite.example/jobs":        `<p>Zurzeit keine offenen Stellen.</p>`,
		},
		fehler: map[string]error{
			"https://verboten.example/": errors.Join(crawler.ErrNichtErlaubt),
			"https://gesperrt.example/": errors.Join(crawler.ErrGesperrt),
		},
	}
	f := &festeFirmen{liste: []Firma{
		{Name: "Mit Stellen AG", Ort: "Musterstadt", Website: "https://mit-stellen.example/"},
		{Name: "Ohne Seite AG", Website: "https://ohne-seite.example/"},
		{Name: "Leere Seite AG", Website: "https://leere-seite.example/"},
		{Name: "Verboten AG", Website: "https://verboten.example/"},
		{Name: "Gesperrt AG", Website: "https://gesperrt.example/"},
		{Name: "Doppelt AG", Website: "https://www.mit-stellen.example/"},
	}}
	d, st := neuerDienst(t, a, f)
	d.Parallel = 2 // 8 Firmen pro Runde
	mitte := model.Punkt{Lat: 47.2, Lon: 8.8}
	if err := d.Aktualisieren(ctx, mitte, 20); err != nil {
		t.Fatal(err)
	}

	n, err := d.Runde(ctx)
	if err != nil || n != 5 {
		t.Fatalf("Runde = %d, %v; erwartet 5 geprüfte Firmen", n, err)
	}
	qs, _ := st.Quellen(ctx)
	if len(qs) != 1 || qs[0].Name != "Mit Stellen AG" || qs[0].Art != model.ArtFirma || qs[0].Adresse != "https://mit-stellen.example/de/karriere" {
		t.Fatalf("Quellen = %+v", qs)
	}
	z, _ := st.FirmenZaehlen(ctx)
	if z.Gefunden != 1 || z.Keine != 2 || z.Verboten != 1 || z.Gesperrt != 1 || z.Offen != 0 {
		t.Errorf("Zahlen = %+v", z)
	}

	// Zweite Runde: nichts fällig, nichts wird erneut abgerufen, die Liste nicht neu geholt.
	n0 := len(a.abgerufen)
	if n, err := d.Runde(ctx); err != nil || n != 0 {
		t.Fatalf("zweite Runde = %d, %v", n, err)
	}
	if err := d.Aktualisieren(ctx, mitte, 20); err != nil {
		t.Fatal(err)
	}
	if f.aufruf != 1 || len(a.abgerufen) != n0 {
		t.Errorf("zweite Runde hat Overpass %d-mal gefragt und %d Seiten geholt", f.aufruf, len(a.abgerufen)-n0)
	}
}

func TestITZuerstUndStabileReihenfolge(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{seiten: map[string]string{}}
	f := &festeFirmen{liste: []Firma{
		{Name: "Zebra AG", Website: "https://zebra.example/"},
		{Name: "Bäckerei Anna", Website: "https://anna.example/"},
		{Name: "Zett Informatik", Website: "https://zett.example/", IT: true},
		{Name: "Alfa Software", Website: "https://alfa.example/", IT: true},
	}}
	d, _ := neuerDienst(t, a, f) // Parallel 1: die Abrufe folgen der Reihenfolge
	if err := d.Aktualisieren(ctx, model.Punkt{}, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Runde(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"https://alfa.example/", "https://zett.example/", "https://anna.example/", "https://zebra.example/"}
	if !slices.Equal(a.abgerufen, want) {
		t.Errorf("Reihenfolge = %v, erwartet %v", a.abgerufen, want)
	}
}

func TestRundeBegrenztDieAnzahl(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{seiten: map[string]string{}}
	f := &festeFirmen{}
	for i := range 6 {
		f.liste = append(f.liste, Firma{Name: string(rune('a'+i)) + " AG", Website: "https://" + string(rune('a'+i)) + ".example/"})
	}
	d, _ := neuerDienst(t, a, f)
	if err := d.Aktualisieren(ctx, model.Punkt{}, 10); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{4, 6, 6} { // 4 pro Arbeiter, hier ein Arbeiter
		if _, err := d.Runde(ctx); err != nil {
			t.Fatal(err)
		}
		if got := len(a.abgerufen); got != want {
			t.Fatalf("nach der Runde %d Startseiten geholt, erwartet %d", got, want)
		}
	}
}

func TestAbbruchHaeltNichtsFest(t *testing.T) {
	ctx, abbruch := context.WithCancel(context.Background())
	a := &attrappe{seiten: map[string]string{}, bei: func() { abbruch() }}
	f := &festeFirmen{liste: []Firma{{Name: "A AG", Website: "https://a.example/"}, {Name: "B AG", Website: "https://b.example/"}}}
	d, st := neuerDienst(t, a, f)
	if err := d.Aktualisieren(ctx, model.Punkt{}, 10); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Runde(ctx); n != 0 {
		t.Errorf("abgebrochene Runde hat %d Ergebnisse gespeichert", n)
	}
	if z, _ := st.FirmenZaehlen(context.Background()); z.Offen != 2 {
		t.Errorf("nach dem Abbruch müssen beide offen bleiben: %+v", z)
	}
}

func TestLaufendSetztNachNeustartFortUndPausiert(t *testing.T) {
	ctx, ende := context.WithCancel(context.Background())
	defer ende()
	a := &attrappe{seiten: map[string]string{}}
	f := &festeFirmen{liste: []Firma{
		{Name: "A AG", Website: "https://a.example/"}, {Name: "B AG", Website: "https://b.example/"}, {Name: "C AG", Website: "https://c.example/"},
	}}
	d, st := neuerDienst(t, a, f)
	d.Pause = 10 * time.Millisecond
	ort := func(context.Context) (model.Punkt, int, bool) { return model.Punkt{Lat: 47, Lon: 8}, 10, true }

	// Vor dem «Neustart» ist eine Firma schon geprüft.
	if err := d.Aktualisieren(ctx, model.Punkt{Lat: 47, Lon: 8}, 10); err != nil {
		t.Fatal(err)
	}
	if err := st.FirmaErgebnis(ctx, "a.example", store.PruefKeine, ""); err != nil {
		t.Fatal(err)
	}

	fertig := make(chan struct{})
	go func() { d.Laufend(ctx, ort); close(fertig) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		z, _ := st.FirmenZaehlen(context.Background())
		if z.Offen == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Prüfung kommt nicht voran: %+v", z)
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond) // einige Pausen: es darf nichts mehr abgerufen werden
	a.mu.Lock()
	abgerufen := slices.Clone(a.abgerufen)
	a.mu.Unlock()
	slices.Sort(abgerufen)
	if want := []string{"https://b.example/", "https://c.example/"}; !slices.Equal(abgerufen, want) {
		t.Errorf("abgerufen = %v, erwartet %v (A war schon geprüft, nichts doppelt)", abgerufen, want)
	}
	if f.aufruf != 1 {
		t.Errorf("Firmenliste %d-mal geholt, erwartet 1", f.aufruf)
	}
	ende()
	select {
	case <-fertig:
	case <-time.After(5 * time.Second):
		t.Fatal("Laufend endet nicht mit dem Kontext")
	}
}

func TestLaufendOhneOrtTutNichts(t *testing.T) {
	ctx, ende := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer ende()
	a := &attrappe{seiten: map[string]string{}}
	f := &festeFirmen{liste: []Firma{{Name: "A AG", Website: "https://a.example/"}}}
	d, _ := neuerDienst(t, a, f)
	d.Pause = 10 * time.Millisecond
	d.Laufend(ctx, func(context.Context) (model.Punkt, int, bool) { return model.Punkt{}, 0, false })
	if f.aufruf != 0 || len(a.abgerufen) != 0 {
		t.Errorf("ohne Adresse: %d Listenabfragen, %d Abrufe", f.aufruf, len(a.abgerufen))
	}
}

func TestListeNeuBeiAndererMitteOderNachDreissigTagen(t *testing.T) {
	ctx := context.Background()
	f := &festeFirmen{}
	d, _ := neuerDienst(t, &attrappe{}, f)
	jetzt := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	d.Jetzt = func() time.Time { return jetzt }
	mitte := model.Punkt{Lat: 47.20, Lon: 8.80}

	for _, c := range []struct {
		was     string
		mitte   model.Punkt
		km      int
		spaeter time.Duration
		aufruf  int
	}{
		{"erster Lauf", mitte, 20, 0, 1},
		{"gleich", mitte, 20, time.Hour, 1},
		{"kleine Verschiebung unter 1 km", model.Punkt{Lat: 47.2004, Lon: 8.8004}, 20, time.Hour, 1},
		{"anderer Umkreis", mitte, 30, time.Hour, 2},
		{"andere Mitte", model.Punkt{Lat: 47.5, Lon: 8.8}, 30, time.Hour, 3},
		{"nach 31 Tagen", model.Punkt{Lat: 47.5, Lon: 8.8}, 30, 31 * 24 * time.Hour, 4},
	} {
		jetzt = jetzt.Add(c.spaeter)
		if err := d.Aktualisieren(ctx, c.mitte, c.km); err != nil {
			t.Fatal(c.was, err)
		}
		if f.aufruf != c.aufruf {
			t.Errorf("%s: Overpass %d-mal gefragt, erwartet %d", c.was, f.aufruf, c.aufruf)
		}
	}
}

func TestListeFehlerSperrtEineStundeLang(t *testing.T) {
	ctx := context.Background()
	f := &festeFirmen{fehler: errors.New("Overpass: HTTP 429")}
	d, _ := neuerDienst(t, &attrappe{}, f)
	jetzt := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	d.Jetzt = func() time.Time { return jetzt }
	if err := d.Aktualisieren(ctx, model.Punkt{}, 10); err == nil {
		t.Fatal("Fehler erwartet")
	}
	jetzt = jetzt.Add(30 * time.Minute)
	if err := d.Aktualisieren(ctx, model.Punkt{}, 10); err != nil || f.aufruf != 1 {
		t.Errorf("nach einer halben Stunde erneut gefragt: %v, %d Aufrufe", err, f.aufruf)
	}
	jetzt = jetzt.Add(time.Hour)
	_ = d.Aktualisieren(ctx, model.Punkt{}, 10)
	if f.aufruf != 2 {
		t.Errorf("nach 90 Minuten %d Aufrufe, erwartet 2", f.aufruf)
	}
}

func TestKarriereLinks(t *testing.T) {
	body := `
	<a href="/team">Unser Team</a>
	<a href="/about/jobs-und-karriere/">Arbeiten bei uns</a>
	<a href="https://jobs.beispiel.example/offen">Stellen</a>
	<a href="https://fremd.example/jobs">Jobs</a>
	<a href="/kontakt">Wir suchen Verstärkung</a>
	<a href="/news"><span>Offene Stellen</span></a>
	<a href="mailto:jobs@beispiel.example">Jobs</a>
	<a href="#karriere">Karriere</a>`
	got := karriereLinks("https://www.beispiel.example/", []byte(body))
	want := []string{
		"https://www.beispiel.example/about/jobs-und-karriere/",
		"https://jobs.beispiel.example/offen",
		"https://www.beispiel.example/news",
	}
	if !slices.Equal(got, want) {
		t.Errorf("karriereLinks =\n%v\nerwartet\n%v", got, want)
	}
}

func TestOverpassAbfrageUndAntwort(t *testing.T) {
	var abfrage, agent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		abfrage, agent = r.PostForm.Get("data"), r.UserAgent()
		_, _ = w.Write([]byte(`{"elements":[
			{"tags":{"name":"Muster AG","website":"www.muster.example/de/","addr:city":"Musterstadt"}},
			{"tags":{"name":"Zweite AG","contact:website":"http://zweite.example/start","office":"it"}},
			{"tags":{"name":"Im Netz","website":"https://www.facebook.com/imnetz"}},
			{"tags":{"name":"Ohne Punkt","website":"localhost"}}
		]}`))
	}))
	defer srv.Close()

	got, err := (&Overpass{Basis: srv.URL}).Firmen(context.Background(), model.Punkt{Lat: 47.123456, Lon: 8.987654}, 80)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Firma{Name: "Muster AG", Ort: "Musterstadt", Website: "https://www.muster.example/"}) || got[1].Website != "https://zweite.example/" || got[0].IT || !got[1].IT {
		t.Errorf("Firmen = %+v", got)
	}
	if !strings.Contains(abfrage, "(around:80000,47.12,8.99)") {
		t.Errorf("Abfrage rundet nicht oder ändert den Umkreis: %s", abfrage)
	}
	if strings.Contains(abfrage, "47.123456") || !strings.Contains(agent, "Stellwerk") {
		t.Errorf("genaue Koordinaten gesendet oder User-Agent fehlt: %q / %q", abfrage, agent)
	}
}

func TestOverpassFehler(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	defer srv.Close()
	if _, err := (&Overpass{Basis: srv.URL}).Firmen(context.Background(), model.Punkt{}, 10); err == nil {
		t.Error("HTTP 429 muss ein Fehler sein")
	}
}
