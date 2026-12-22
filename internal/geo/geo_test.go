package geo

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

type speicher struct {
	mu sync.Mutex
	m  map[string]*model.Punkt
}

func (s *speicher) GeoLesen(_ context.Context, k string) (*model.Punkt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[k]
	return p, ok, nil
}

func (s *speicher) GeoSchreiben(_ context.Context, k string, p *model.Punkt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = p
	return nil
}

// fakeNominatim ist ein Test-Server; das echte Nominatim wird nie angefragt.
type fakeNominatim struct {
	srv     *httptest.Server
	anfrage atomic.Int32
	mu      sync.Mutex
	zeiten  []time.Time
	agent   string
	status  int
}

func neuerFake(t *testing.T, antwort string) *fakeNominatim {
	t.Helper()
	f := &fakeNominatim{status: 200}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.anfrage.Add(1)
		f.mu.Lock()
		f.zeiten = append(f.zeiten, time.Now())
		f.agent = r.Header.Get("User-Agent")
		f.mu.Unlock()
		if f.status != 200 {
			http.Error(w, "x", f.status)
			return
		}
		if r.URL.Query().Get("q") == "nirgendwo 1" {
			io.WriteString(w, "[]")
			return
		}
		io.WriteString(w, antwort)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

const beispielAntwort = `[{"lat":"47.2400","lon":"8.7300","display_name":"Beispielweg 1, Beispieldorf, Schweiz"}]`

func neuerGeocoder(f *fakeNominatim, abstand time.Duration) (*Geocoder, *speicher) {
	c := &speicher{m: map[string]*model.Punkt{}}
	return &Geocoder{Cache: c, Basis: f.srv.URL, Abstand: abstand, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, c
}

func TestSuchenFindetUndMerktSichDenOrt(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	g, _ := neuerGeocoder(f, time.Millisecond)
	p, err := g.Suchen(context.Background(), "Beispielweg 1,  Beispieldorf")
	if err != nil || p.Lat != 47.24 || p.Lon != 8.73 || p.Name == "" {
		t.Fatalf("Punkt %+v, Fehler %v", p, err)
	}
	// Andere Schreibweise desselben Ortes: kommt aus dem Speicher, keine zweite Anfrage.
	if _, err := g.Suchen(context.Background(), "beispielweg 1, beispieldorf"); err != nil {
		t.Fatal(err)
	}
	if n := f.anfrage.Load(); n != 1 {
		t.Fatalf("%d Anfragen, erwartet 1", n)
	}
	if f.agent != UserAgent {
		t.Fatalf("User-Agent %q", f.agent)
	}
}

func TestNichtGefundenWirdAuchGemerkt(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	g, _ := neuerGeocoder(f, time.Millisecond)
	for range 2 {
		if _, err := g.Suchen(context.Background(), "Nirgendwo 1"); !errors.Is(err, ErrNichtGefunden) {
			t.Fatalf("Fehler %v", err)
		}
	}
	if n := f.anfrage.Load(); n != 1 {
		t.Fatalf("%d Anfragen, erwartet 1", n)
	}
}

func TestDienstFehlerWirdNichtGespeichert(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	f.status = http.StatusTooManyRequests
	g, c := neuerGeocoder(f, time.Millisecond)
	if _, err := g.Suchen(context.Background(), "Beispielweg 1"); !errors.Is(err, ErrNichtErreichbar) {
		t.Fatalf("Fehler %v", err)
	}
	if len(c.m) != 0 {
		t.Fatal("ein Fehler darf nicht als «nicht gefunden» gespeichert werden")
	}
	f.status = 200
	if _, err := g.Suchen(context.Background(), "Beispielweg 1"); err != nil {
		t.Fatalf("nach dem Ausfall muss es wieder gehen: %v", err)
	}
}

func TestHoechstensEineAnfrageProAbstand(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	g, _ := neuerGeocoder(f, 120*time.Millisecond)
	var wg sync.WaitGroup
	for _, ort := range []string{"Ort A", "Ort B", "Ort C"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = g.Suchen(context.Background(), ort)
		}()
	}
	wg.Wait()
	if len(f.zeiten) != 3 {
		t.Fatalf("%d Anfragen", len(f.zeiten))
	}
	for i := 1; i < len(f.zeiten); i++ {
		if d := f.zeiten[i].Sub(f.zeiten[i-1]); d < 100*time.Millisecond {
			t.Fatalf("Abstand %v zu klein", d)
		}
	}
}

func TestUnbrauchbareAntwort(t *testing.T) {
	f := neuerFake(t, `[{"lat":"abc","lon":"8","display_name":"x"}]`)
	g, _ := neuerGeocoder(f, time.Millisecond)
	if _, err := g.Suchen(context.Background(), "Beispielweg 1"); !errors.Is(err, ErrNichtErreichbar) {
		t.Fatalf("Fehler %v", err)
	}
}

func TestVormerkenSchlaegtImHintergrundNach(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	g, _ := neuerGeocoder(f, time.Millisecond)
	g.Vormerken("Beispieldorf")
	g.Vormerken("Beispieldorf") // doppelt vorgemerkt: trotzdem eine Anfrage
	g.Warten()
	p, bekannt, err := g.Zwischengespeichert(context.Background(), "Beispieldorf")
	if err != nil || !bekannt || p == nil {
		t.Fatalf("nicht im Speicher: %v %v %v", p, bekannt, err)
	}
	if n := f.anfrage.Load(); n != 1 {
		t.Fatalf("%d Anfragen", n)
	}
}

func TestVormerkenRuhtNachAusfall(t *testing.T) {
	f := neuerFake(t, beispielAntwort)
	f.status = 503
	g, _ := neuerGeocoder(f, time.Millisecond)
	g.Vormerken("Ort A")
	g.Warten()
	g.Vormerken("Ort B") // innerhalb der Pause: wird nicht mehr versucht
	g.Warten()
	if n := f.anfrage.Load(); n != 1 {
		t.Fatalf("%d Anfragen, erwartet 1", n)
	}
}

func TestEntfernung(t *testing.T) {
	a := model.Punkt{Lat: 47.0, Lon: 8.0}
	b := model.Punkt{Lat: 47.0, Lon: 9.0}
	if d := Entfernung(a, b); d < 75 || d > 78 { // ein Längengrad bei 47° Nord
		t.Fatalf("%.1f km", d)
	}
	if Entfernung(a, a) != 0 {
		t.Fatal("gleicher Punkt")
	}
}
