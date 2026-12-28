package store

import (
	"fmt"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Dasselbe Inserat von jobs.ch mit und ohne «pid», in anderer Sprache und mit abweichendem Titel und Ort.
func TestGleicheInseratNummer(t *testing.T) {
	s := neuerStore(t)
	a, _ := speichern(t, s, model.NeueStelle{Titel: "Softwareentwickler", Firma: "Muster AG", Ort: "Zürich",
		URL: "https://www.jobs.ch/de/stellenangebote/detail/12345/?pid=1"})
	if a.Fundorte[0].URL != "https://www.jobs.ch/de/stellenangebote/detail/12345/" {
		t.Errorf("gespeichert: %q", a.Fundorte[0].URL)
	}
	b, neu := speichern(t, s, model.NeueStelle{Titel: "Software-Entwickler Web", Firma: "Muster AG", Ort: "Winterthur",
		URL: "https://jobs.ch/en/vacancies/detail/12345"})
	if neu || b.ID != a.ID || len(b.Fundorte) != 1 {
		t.Errorf("neu=%v, Stellen %d/%d, %d Fundorte", neu, a.ID, b.ID, len(b.Fundorte))
	}
	if _, neu := speichern(t, s, model.NeueStelle{Titel: "Software-Entwickler Web", Firma: "Muster AG", Ort: "Winterthur",
		URL: "https://www.jobs.ch/de/stellenangebote/detail/12346/"}); !neu {
		t.Error("eine andere Nummer mit anderem Titel ist eine andere Stelle")
	}
}

func TestPidBeiAnderenHostsBleibt(t *testing.T) {
	s := neuerStore(t)
	a, _ := speichern(t, s, model.NeueStelle{Titel: "Koch", Firma: "Muster AG", Ort: "Bern", URL: "https://muster.example/stelle?pid=1"})
	b, neu := speichern(t, s, model.NeueStelle{Titel: "Kellner", Firma: "Muster AG", Ort: "Bern", URL: "https://muster.example/stelle?pid=2"})
	if !neu || a.Fundorte[0].URL == b.Fundorte[0].URL {
		t.Errorf("neu=%v, %q %q", neu, a.Fundorte[0].URL, b.Fundorte[0].URL)
	}
}

func TestFirmaMitZusatzIstDieselbeStelle(t *testing.T) {
	s := neuerStore(t)
	a, _ := speichern(t, s, model.NeueStelle{Titel: "ICT Supporter", Firma: "Stadt Musterwil – Amt Beispiel", Ort: "Musterwil", URL: "https://a.example/jobs/1"})
	b, neu := speichern(t, s, model.NeueStelle{Titel: "ICT Supporter", Firma: "Stadt Musterwil, Amt Beispiel (ABC)", Ort: "Musterwil", URL: "https://b.example/jobs/1"})
	if neu || a.ID != b.ID {
		t.Errorf("neu=%v, Stellen %d/%d", neu, a.ID, b.ID)
	}
	if _, neu := speichern(t, s, model.NeueStelle{Titel: "ICT Supporter", Firma: "Stadt Musterwil – Amt Probe", Ort: "Musterwil", URL: "https://a.example/jobs/2"}); !neu {
		t.Error("ein anderes Amt ist ein anderer Arbeitgeber")
	}
}

// Drei Funde in allen Reihenfolgen: die Zahl der Stellen hängt nicht davon ab, welcher zuerst kommt.
func TestFirmenzusatzInJederReihenfolge(t *testing.T) {
	type fund struct{ firma, ort string }
	for _, f := range []struct {
		funde   [3]fund
		stellen int
	}{
		{[3]fund{{"Stadt Muster", "Musterwil"}, {"Stadt Muster (ABC)", "Musterwil"}, {"Stadt Muster (DEF)", "Musterwil"}}, 3},
		{[3]fund{{"Stadt Muster – Amt Y", "Musterwil"}, {"Stadt Muster, Amt Y (ABC)", "Musterwil"}, {"Stadt Muster, Amt Y (DEF)", "Musterwil"}}, 2},
		{[3]fund{{"Muster AG", ""}, {"Muster AG (Zürich)", ""}, {"Muster AG (Bern)", ""}}, 3},
		{[3]fund{{"Muster AG", "Bern"}, {"Muster AG (Zürich)", ""}, {"Muster AG (Bern)", ""}}, 2},
		{[3]fund{{"Muster AG", "Musterwil"}, {"Muster AG (Zürich)", "Musterwil"}, {"Muster AG (Bern)", "Musterwil"}}, 1},
		{[3]fund{{"Spital Muster (KSM)", ""}, {"Spital Muster KSM", ""}, {"SPITAL MUSTER (KSM)", ""}}, 1},
	} {
		for _, r := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			for _, gleicheAdresse := range []bool{false, true} {
				s := neuerStore(t)
				ids := map[int64]bool{}
				for runde := 0; runde < 2; runde++ { // beim zweiten Mal ist nichts mehr neu
					for _, i := range r {
						url := "https://muster.example/jobs"
						if !gleicheAdresse {
							url = fmt.Sprintf("%s/%d", url, i)
						}
						j, neu := speichern(t, s, model.NeueStelle{Titel: "ICT Supporter", Firma: f.funde[i].firma, Ort: f.funde[i].ort, URL: url})
						if runde == 1 && neu {
							t.Errorf("%v: %v gilt beim zweiten Fund als neu", r, f.funde[i])
						}
						ids[j.ID] = true
					}
				}
				if len(ids) != f.stellen {
					t.Errorf("%v %v, gleiche Adresse %v: %d Stellen, erwartet %d", f.funde, r, gleicheAdresse, len(ids), f.stellen)
				}
			}
		}
	}
}
