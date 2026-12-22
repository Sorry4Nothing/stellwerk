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
}

func (a *attrappe) Holen(_ context.Context, adresse string) (*crawler.Antwort, error) {
	a.mu.Lock()
	a.abgerufen = append(a.abgerufen, adresse)
	a.mu.Unlock()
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
	aufruf int
}

func (f *festeFirmen) Firmen(context.Context, model.Punkt, int) ([]Firma, error) {
	f.aufruf++
	return f.liste, nil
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

func TestLaufLegtQuelleNurMitStellenAn(t *testing.T) {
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
	mitte := model.Punkt{Lat: 47.2, Lon: 8.8}

	neu, err := d.Lauf(ctx, mitte, 20)
	if err != nil || neu != 1 {
		t.Fatalf("Lauf = %d, %v; erwartet 1 neue Quelle", neu, err)
	}
	qs, _ := st.Quellen(ctx)
	if len(qs) != 1 || qs[0].Name != "Mit Stellen AG" || qs[0].Art != model.ArtFirma || qs[0].Adresse != "https://mit-stellen.example/de/karriere" {
		t.Fatalf("Quellen = %+v", qs)
	}

	// Zweiter Lauf: nichts mehr offen, die Liste wird nicht neu geholt, nichts wird erneut abgerufen.
	n := len(a.abgerufen)
	if neu, err := d.Lauf(ctx, mitte, 20); err != nil || neu != 0 {
		t.Fatalf("zweiter Lauf = %d, %v", neu, err)
	}
	if f.aufruf != 1 || len(a.abgerufen) != n {
		t.Errorf("zweiter Lauf hat Overpass %d-mal gefragt und %d Seiten geholt", f.aufruf, len(a.abgerufen)-n)
	}
}

func TestLaufBegrenztDieAnzahl(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{seiten: map[string]string{}}
	f := &festeFirmen{}
	for _, h := range []string{"a", "b", "c"} {
		f.liste = append(f.liste, Firma{Name: h + " AG", Website: "https://" + h + ".example/"})
	}
	d, _ := neuerDienst(t, a, f)
	d.ProDurchgang = 2
	if _, err := d.Lauf(ctx, model.Punkt{}, 10); err != nil {
		t.Fatal(err)
	}
	if got := len(a.abgerufen); got != 2 {
		t.Errorf("erster Lauf holte %d Startseiten, erwartet 2", got)
	}
	if _, err := d.Lauf(ctx, model.Punkt{}, 10); err != nil {
		t.Fatal(err)
	}
	if got := len(a.abgerufen); got != 3 {
		t.Errorf("nach dem zweiten Lauf sind %d Startseiten geholt, erwartet 3", got)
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
		if _, err := d.Lauf(ctx, c.mitte, c.km); err != nil {
			t.Fatal(c.was, err)
		}
		if f.aufruf != c.aufruf {
			t.Errorf("%s: Overpass %d-mal gefragt, erwartet %d", c.was, f.aufruf, c.aufruf)
		}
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
			{"tags":{"name":"Zweite AG","contact:website":"http://zweite.example/start"}},
			{"tags":{"name":"Im Netz","website":"https://www.facebook.com/imnetz"}},
			{"tags":{"name":"Ohne Punkt","website":"localhost"}}
		]}`))
	}))
	defer srv.Close()

	got, err := (&Overpass{Basis: srv.URL}).Firmen(context.Background(), model.Punkt{Lat: 47.123456, Lon: 8.987654}, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Firma{"Muster AG", "Musterstadt", "https://www.muster.example/"}) || got[1].Website != "https://zweite.example/" {
		t.Errorf("Firmen = %+v", got)
	}
	if !strings.Contains(abfrage, "(around:50000,47.12,8.99)") {
		t.Errorf("Abfrage rundet nicht oder begrenzt den Umkreis nicht: %s", abfrage)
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
