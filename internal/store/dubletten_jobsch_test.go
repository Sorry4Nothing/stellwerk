package store

import (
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
