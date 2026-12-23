package store

import (
	"context"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Eine Stelle, die schon von Hand oder über den MCP eingetragen ist, wird durch denselben Fund aus einer
// Job-Mail kein zweiter Eintrag, auch nicht bei anderer Schreibweise von Ort, Titel und Adresse.
func TestMailStelleDoppeltNichtMitManuellerStelle(t *testing.T) {
	ctx := context.Background()
	const pfad = "https://jobs.example.com/de/stellenangebote/detail/"
	const tracking = "?hash=0a1b2c&profile-id=11111111&reference-date=2026-12-23&utm_source=automail&uid=22222222&mid=33333333"
	faelle := []struct {
		name         string
		hand, mail   model.NeueStelle
		fundorteSoll int
	}{
		{"gleiche Adresse, Ort «Zurich»",
			model.NeueStelle{Titel: "Software Engineer", Firma: "Muster Software AG", Ort: "Zürich", URL: pfad + "a1" + tracking},
			model.NeueStelle{Titel: "Software Engineer", Firma: "Muster Software AG", Ort: "Zurich", URL: pfad + "a1"}, 1},
		{"ohne Adresse von Hand, Ort «Stadt Zürich»",
			model.NeueStelle{Titel: "Backend Entwickler (m/w/d)", Firma: "Beispiel Technik AG", Ort: "Stadt Zürich"},
			model.NeueStelle{Titel: "Backend Entwickler (m/w)", Firma: "Beispiel Technik AG", Ort: "Zürich", URL: pfad + "a2"}, 1},
		{"Titel mit Pensum und Zusatz, Ort «Zuerich»",
			model.NeueStelle{Titel: "Senior Mobile Entwickler", Firma: "Probe & Partner AG", Ort: "8000 Zürich", URL: "https://probe.example/karriere/9"},
			model.NeueStelle{Titel: "Senior Mobile Entwickler (a) (80–100 %)", Firma: "Probe & Partner AG", Ort: "Zuerich", URL: pfad + "a3" + tracking}, 2},
		{"von Hand mit anderer Adresse als das Portal",
			model.NeueStelle{Titel: "Entwickler (m/f) - 100%", Firma: "Demo Development GmbH", Ort: "Zürich", URL: "https://demo.example/jobs/5"},
			model.NeueStelle{Titel: "Entwickler (m/f) - 100%", Firma: "Demo Development GmbH", Ort: "Stadt Zurich", URL: pfad + "a4"}, 2},
	}
	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			s := neuerStore(t)
			hand, neu := speichern(t, s, f.hand)
			if !neu {
				t.Fatal("die von Hand eingetragene Stelle muss neu sein")
			}
			// Die Adresse von Hand wird ohne persönliche Parameter gespeichert.
			for _, fo := range hand.Fundorte {
				for _, verboten := range []string{"hash=", "uid=", "mid=", "profile-id", "reference-date", "utm_"} {
					if strings.Contains(fo.URL, verboten) {
						t.Errorf("%q steht in der gespeicherten Adresse %q", verboten, fo.URL)
					}
				}
			}
			// Die Mail kommt zweimal (zwei Alerts): weiterhin dieselbe Stelle.
			for i := 0; i < 2; i++ {
				m, neu := speichern(t, s, f.mail)
				if neu || m.ID != hand.ID {
					t.Fatalf("Mail %d: neu=%v, Stelle %d statt %d", i+1, neu, m.ID, hand.ID)
				}
				if len(m.Fundorte) != f.fundorteSoll {
					t.Errorf("Mail %d: %d Fundorte, erwartet %d", i+1, len(m.Fundorte), f.fundorteSoll)
				}
			}
			var n int
			if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job`).Scan(&n); err != nil || n != 1 {
				t.Errorf("%d Stellen statt 1 (%v)", n, err)
			}
		})
	}
}

// Dieselbe Mail-Stelle mit anderen persönlichen Parametern ist derselbe Fundort.
func TestMailAdresseMitAndererKennungIstDerselbeFundort(t *testing.T) {
	s := neuerStore(t)
	const pfad = "https://jobs.example.com/de/stellenangebote/detail/b1"
	a, _ := speichern(t, s, model.NeueStelle{Titel: "Entwickler", Firma: "Muster AG", Ort: "Zürich", URL: pfad + "?hash=aa&uid=1&mid=1&reference-date=2026-12-23"})
	b, neu := speichern(t, s, model.NeueStelle{Titel: "Entwickler", Firma: "Muster AG", Ort: "Zürich", URL: pfad + "?hash=bb&uid=1&mid=2&reference-date=2026-12-24"})
	if neu || a.ID != b.ID || len(b.Fundorte) != 1 || b.Fundorte[0].URL != pfad {
		t.Errorf("neu=%v, Stellen %d/%d, Fundorte %+v", neu, a.ID, b.ID, b.Fundorte)
	}
}
