package adzuna

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	testID  = "test-id-123"
	testKey = "geheim-schluessel-xyz"
)

// server merkt sich alle Anfragen und antwortet mit antwort(seite, query).
type server struct {
	*httptest.Server
	mu       sync.Mutex
	anfragen []string // Pfad + Query
	agenten  []string
}

func neuerServer(t *testing.T, antwort func(w http.ResponseWriter, seite string, q map[string][]string)) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.anfragen = append(s.anfragen, r.URL.RequestURI())
		s.agenten = append(s.agenten, r.UserAgent())
		s.mu.Unlock()
		seite := strings.TrimPrefix(r.URL.Path, "/v1/api/jobs/ch/search/")
		antwort(w, seite, r.URL.Query())
	}))
	t.Cleanup(s.Close)
	return s
}

func adapterFuer(s *server, id, key string, o Optionen) *adapter {
	o.Basis = s.URL
	o.Abstand = time.Millisecond
	o.erlaubePrivat = true
	return neu(id, key, o)
}

func einTreffer(n int) string {
	return fmt.Sprintf(`{"count":%d,"results":[{"id":"%d","title":"Systemtechniker %d","description":"Wir suchen <b>Verstärkung</b> &amp; mehr&nbsp;...","redirect_url":"https://www.beispiel.example/land/ad/%d","contract_time":"full_time","company":{"display_name":"Muster AG"},"location":{"display_name":"Bern, Kanton Bern"}}]}`, n, n, n, n)
}

func TestSuchenErfolg(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
		fmt.Fprint(w, einTreffer(7))
	})
	a := adapterFuer(s, testID, testKey, Optionen{Umkreis: func(context.Context) int { return 20 }})
	stellen, err := a.Suchen(context.Background(), model.Quelle{ID: 5}, nil, config.Suche{Begriffe: []string{"Informatik"}, Orte: []string{"Bern"}})
	if err != nil || len(stellen) != 1 {
		t.Fatalf("stellen=%v err=%v", stellen, err)
	}
	g := stellen[0]
	if g.Titel != "Systemtechniker 7" || g.Firma != "Muster AG" || g.Ort != "Bern, Kanton Bern" ||
		g.URL != "https://www.beispiel.example/land/ad/7" || g.QuelleID != 5 || g.PensumMin != 100 || g.PensumMax != 100 {
		t.Errorf("Zuordnung falsch: %+v", g)
	}
	if g.Text != "Wir suchen Verstärkung & mehr\u00a0..." && g.Text != "Wir suchen Verstärkung & mehr ..." {
		t.Errorf("Text: %q", g.Text)
	}
	if len(s.anfragen) != 1 {
		t.Fatalf("Anfragen: %v", s.anfragen)
	}
	for _, erwartet := range []string{"/v1/api/jobs/ch/search/1?", "what=Informatik", "where=Bern", "distance=20", "results_per_page=50", "content-type=application%2Fjson", "app_id=" + testID} {
		if !strings.Contains(s.anfragen[0], erwartet) {
			t.Errorf("Anfrage %q enthält %q nicht", s.anfragen[0], erwartet)
		}
	}
	if s.agenten[0] != crawler.UserAgent {
		t.Errorf("User-Agent: %q", s.agenten[0])
	}
}

func TestPensumNurBeiEindeutigemFeld(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
		fmt.Fprint(w, `{"count":1,"results":[{"id":"9","title":"Teilzeit-Job","redirect_url":"https://www.beispiel.example/9","contract_time":"part_time"}]}`)
	})
	st, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"x"}})
	if err != nil || len(st) != 1 || st[0].PensumMin != 0 || st[0].PensumMax != 0 {
		t.Fatalf("st=%+v err=%v", st, err)
	}
	if strings.Contains(s.anfragen[0], "where=") || strings.Contains(s.anfragen[0], "distance=") {
		t.Errorf("ohne Ort weder where noch distance: %s", s.anfragen[0])
	}
}

func TestMehrereSeitenUndDubletten(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, seite string, _ map[string][]string) {
		switch seite {
		case "1":
			fmt.Fprint(w, `{"count":120,"results":[{"id":"1","title":"A","redirect_url":"https://www.beispiel.example/1"},{"id":"2","title":"B","redirect_url":"https://www.beispiel.example/2"}]}`)
		case "2":
			// id 2 kommt nochmals, id 3 hat keinen Link und fällt weg
			fmt.Fprint(w, `{"count":120,"results":[{"id":"2","title":"B","redirect_url":"https://www.beispiel.example/2"},{"id":"3","title":"C","redirect_url":""},{"id":"4","title":"D","redirect_url":"https://www.beispiel.example/4"}]}`)
		default:
			fmt.Fprint(w, `{"count":120,"results":[]}`)
		}
	})
	st, err := adapterFuer(s, testID, testKey, Optionen{MaxSeiten: 10}).Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"x"}, Orte: []string{"Bern"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 3 || st[0].Titel != "A" || st[1].Titel != "B" || st[2].Titel != "D" {
		t.Errorf("stellen: %+v", st)
	}
	if len(s.anfragen) != 3 { // Seite 3 ist leer, danach Schluss
		t.Errorf("Anfragen: %v", s.anfragen)
	}
}

func TestObergrenzen(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
		fmt.Fprint(w, `{"count":9999,"results":[{"id":"1","title":"A","redirect_url":"https://www.beispiel.example/1"}]}`)
	})
	a := adapterFuer(s, testID, testKey, Optionen{MaxSeiten: 2, MaxAnfragen: 5})
	_, err := a.Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"a", "b", "c"}, Orte: []string{"Bern", "Thun"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.anfragen) != 5 {
		t.Errorf("erwartet 5 Anfragen (Obergrenze), gestellt %d", len(s.anfragen))
	}
}

func TestLeereAntwort(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
		fmt.Fprint(w, `{"count":0,"results":[]}`)
	})
	st, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"x"}, Orte: []string{"Bern"}})
	if err != nil || len(st) != 0 || len(s.anfragen) != 1 {
		t.Errorf("st=%v err=%v anfragen=%d", st, err, len(s.anfragen))
	}
}

func TestGesperrt(t *testing.T) {
	for _, code := range []int{401, 403, 429} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s := neuerServer(t, func(w http.ResponseWriter, seite string, _ map[string][]string) {
				if seite == "1" {
					fmt.Fprint(w, `{"count":500,"results":[{"id":"1","title":"A","redirect_url":"https://www.beispiel.example/1"}]}`)
					return
				}
				w.WriteHeader(code)
			})
			st, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"x", "y"}, Orte: []string{"Bern"}})
			if !errors.Is(err, crawler.ErrGesperrt) {
				t.Fatalf("err = %v, erwartet ErrGesperrt", err)
			}
			if len(st) != 1 {
				t.Errorf("Teilergebnis fehlt: %v", st)
			}
			if len(s.anfragen) != 2 {
				t.Errorf("nach der Sperre keine weitere Anfrage, gestellt %d", len(s.anfragen))
			}
		})
	}
}

func TestSchluesselNieImFehler(t *testing.T) {
	zeigen := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("Fehler erwartet")
		}
		for _, geheim := range []string{testKey, testID, "app_key", "app_id"} {
			if strings.Contains(err.Error(), geheim) {
				t.Errorf("Fehlertext enthält %q: %v", geheim, err)
			}
		}
	}
	suche := config.Suche{Begriffe: []string{"x"}}

	t.Run("HTTP 500", func(t *testing.T) {
		s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) { w.WriteHeader(500) })
		_, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, suche)
		zeigen(t, err)
	})
	t.Run("kaputte Antwort", func(t *testing.T) {
		s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) { fmt.Fprint(w, "<html>") })
		_, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, suche)
		zeigen(t, err)
	})
	t.Run("Server weg", func(t *testing.T) {
		s := neuerServer(t, func(http.ResponseWriter, string, map[string][]string) {})
		a := adapterFuer(s, testID, testKey, Optionen{})
		s.Close()
		_, err := a.Suchen(context.Background(), model.Quelle{}, nil, suche)
		zeigen(t, err)
	})
	t.Run("Weiterleitung wird nicht gefolgt", func(t *testing.T) {
		s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
			w.Header().Set("Location", "https://anderer-host.example/")
			w.WriteHeader(302)
		})
		_, err := adapterFuer(s, testID, testKey, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, suche)
		zeigen(t, err)
		if len(s.anfragen) != 1 {
			t.Errorf("Anfragen: %v", s.anfragen)
		}
	})
}

func TestOhneSchluesselOderBegriffKeineAnfrage(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) {
		fmt.Fprint(w, einTreffer(1))
	})
	faelle := map[string]struct {
		id, key string
		suche   config.Suche
	}{
		"ohne ID":        {"", testKey, config.Suche{Begriffe: []string{"x"}}},
		"ohne Key":       {testID, "", config.Suche{Begriffe: []string{"x"}}},
		"ohne Begriffe":  {testID, testKey, config.Suche{Orte: []string{"Bern"}}},
		"leere Begriffe": {testID, testKey, config.Suche{Begriffe: []string{"", "  "}}},
	}
	for name, f := range faelle {
		st, err := adapterFuer(s, f.id, f.key, Optionen{}).Suchen(context.Background(), model.Quelle{}, nil, f.suche)
		if err != nil || len(st) != 0 {
			t.Errorf("%s: st=%v err=%v", name, st, err)
		}
	}
	if len(s.anfragen) != 0 {
		t.Errorf("es darf keine Anfrage geben: %v", s.anfragen)
	}
}

func TestInternesNetzGesperrt(t *testing.T) {
	s := neuerServer(t, func(w http.ResponseWriter, _ string, _ map[string][]string) { fmt.Fprint(w, einTreffer(1)) })
	a := neu(testID, testKey, Optionen{Basis: s.URL, Abstand: time.Millisecond}) // erlaubePrivat aus
	_, err := a.Suchen(context.Background(), model.Quelle{}, nil, config.Suche{Begriffe: []string{"x"}})
	if err == nil || len(s.anfragen) != 0 {
		t.Errorf("err=%v anfragen=%v", err, s.anfragen)
	}
}

func TestArt(t *testing.T) {
	if a := Neu(testID, testKey, Optionen{}); a.Art() != model.ArtAdzuna || !a.(interface{ Teillauf() bool }).Teillauf() {
		t.Error("Art")
	}
}
