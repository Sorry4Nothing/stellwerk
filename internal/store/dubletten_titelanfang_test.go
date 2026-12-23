package store

import (
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Der lange Titel einer neu gefundenen Stelle geht an die bestehende mit dem kurzen Titel, und umgekehrt.
// Bei Stufen- oder Pensumwiderspruch, anderem Ort, anderer Firma oder nur einem Wort bleiben es zwei Stellen.
func TestTitelanfangBeimSpeichern(t *testing.T) {
	const kurz = "Junior Software Engineer"
	const lang = "Junior Software Engineer 80-100% - Schwerpunkt Applikationsbetreuung …"
	st := func(firma, titel, ort string, pmin, pmax int, url string) model.NeueStelle {
		return model.NeueStelle{Titel: titel, Firma: firma, Ort: ort, PensumMin: pmin, PensumMax: pmax, URL: url}
	}
	faelle := []struct {
		name   string
		erst   model.NeueStelle
		danach model.NeueStelle
		gleich bool
	}{
		{"kurz, dann lang", st("Muster AG", kurz, "Zürich", 0, 0, "https://jobs.example.com/1"), st("Muster AG", lang, "Zürich", 0, 0, "https://jobs.example.com/2"), true},
		{"lang, dann kurz", st("Muster AG", lang, "Zürich", 0, 0, "https://jobs.example.com/1"), st("Muster AG", kurz, "Zürich", 0, 0, "https://jobs.example.com/2"), true},
		{"Pensum 100 gegen 80-100 im Titel", st("Muster AG", kurz, "Zürich", 100, 100, "https://jobs.example.com/1"), st("Muster AG", lang, "Zürich", 0, 0, "https://jobs.example.com/2"), true},
		{"Stufenwiderspruch", st("Muster AG", "Software Engineer", "Zürich", 0, 0, "https://jobs.example.com/1"), st("Muster AG", "Software Engineer Senior Backend", "Zürich", 0, 0, "https://jobs.example.com/2"), false},
		{"Pensumwiderspruch", st("Muster AG", kurz, "Zürich", 60, 60, "https://jobs.example.com/1"), st("Muster AG", "Junior Software Engineer Schwerpunkt Applikationsbetreuung Netzwerk", "Zürich", 100, 100, "https://jobs.example.com/2"), false},
		{"anderer Ort", st("Muster AG", kurz, "Bern", 0, 0, "https://jobs.example.com/1"), st("Muster AG", lang, "Zürich", 0, 0, "https://jobs.example.com/2"), false},
		{"andere Firma", st("Muster AG", kurz, "Zürich", 0, 0, "https://jobs.example.com/1"), st("Beispiel Software GmbH", lang, "Zürich", 0, 0, "https://jobs.example.com/2"), false},
		{"ein Wort", st("Muster AG", "Engineer", "Zürich", 0, 0, "https://jobs.example.com/1"), st("Muster AG", "Engineer Embedded Systems", "Zürich", 0, 0, "https://jobs.example.com/2"), false},
	}
	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			s := neuerStore(t)
			a, _ := speichern(t, s, f.erst)
			b, neu := speichern(t, s, f.danach)
			if f.gleich && (neu || a.ID != b.ID) {
				t.Fatalf("müsste dieselbe Stelle sein: neu=%v, ids %d/%d", neu, a.ID, b.ID)
			}
			if !f.gleich && (!neu || a.ID == b.ID) {
				t.Fatalf("müssten zwei Stellen sein: neu=%v, ids %d/%d", neu, a.ID, b.ID)
			}
			if f.gleich && len(b.Fundorte) != 2 {
				t.Errorf("erwartet 2 Fundorte, bekam %d", len(b.Fundorte))
			}
		})
	}
}
