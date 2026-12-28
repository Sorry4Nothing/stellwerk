package store

import (
	"context"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alles hier ist erfunden.

func neuBewerten(t *testing.T, s *Store, id int64) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT neu_bewerten FROM job WHERE id = ?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Die laufende Erkennung hängt einen Fund an die bestehende Stelle. Ihr Match bleibt; kommt ein Text mit
// höherem Rang, ersetzt er den alten und die bewertete Stelle wird zur Neubewertung vorgemerkt.
func TestStelleSpeichernMerktBewerteteStelleVor(t *testing.T) {
	ctx := context.Background()
	stelle := func(s *Store, text string, rang int) model.Job {
		j, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Webentwickler", Firma: "Muster AG", Ort: "Musterstadt", Text: text, TextRang: rang})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	faelle := []struct {
		name           string
		bewertet       bool
		neuText        string
		neuRang        int
		wantText       string
		wantRang       int
		wantVorgemerkt int
	}{
		{"höherer Rang, bewertet", true, "Originaltext", 3, "Originaltext", 3, 1},
		{"höherer Rang, nicht bewertet", false, "Originaltext", 3, "Originaltext", 3, 0},
		{"gleicher Rang, neuerer Text", true, "Portaltext, neu gefasst", 2, "Portaltext, neu gefasst", 2, 0},
		{"tieferer Rang ersetzt nie", true, "Kurz", 1, "Portaltext", 2, 0},
		{"leerer Text ersetzt nie", true, "", 3, "Portaltext", 2, 0},
		{"unvollständiger Text ersetzt nie", true, "Portaltext, der abbricht …", 3, "Portaltext", 2, 0},
	}
	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			s := neuerStore(t)
			j := stelle(s, "Portaltext", 2)
			if f.bewertet {
				if err := s.MatchSetzen(ctx, j.ID, 65, "passt", "fehlt"); err != nil {
					t.Fatal(err)
				}
			}
			j2 := stelle(s, f.neuText, f.neuRang)
			if j2.ID != j.ID {
				t.Fatalf("zweite Stelle %d statt %d", j2.ID, j.ID)
			}
			if j2.Text != f.wantText || j2.TextRang != f.wantRang || neuBewerten(t, s, j.ID) != f.wantVorgemerkt {
				t.Fatalf("Text %q Rang %d vorgemerkt %d", j2.Text, j2.TextRang, neuBewerten(t, s, j.ID))
			}
			if f.bewertet && (j2.Match == nil || *j2.Match != 65) {
				t.Fatalf("Match verändert: %v", j2.Match)
			}
		})
	}
}

// Vorgemerkte Stellen kommen auch ohne Fingerabdruck und ohne Freigabe für alte Bewertungen als
// Kandidaten; ersetzt wird die Bewertung samt Vormerkung in einer Transaktion. Eine neue Bewertung von
// aussen setzt die Vormerkung zurück.
func TestVormerkungMachtStelleZumKandidaten(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j := bewertungStelle(t, s, "Offen", "Zusammenfassung", model.VorfilterOK)
	if err := s.MatchSetzen(ctx, j.ID, 65, "p", "f"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET bewertet_von = 'altes-modell' WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	if k := neukandidaten(t, s, false); len(k) != 0 {
		t.Fatalf("ohne Vormerkung kein Kandidat: %+v", k)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET neu_bewerten = 1 WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	k := neukandidaten(t, s, false)
	if len(k) != 1 || !k[0].Vorgemerkt || k[0].Alt.Gesamt != "" {
		t.Fatalf("Kandidaten: %+v", k)
	}
	if ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 50, Passt: "a", Fehlt: "b", Modell: "m", Fingerabdruck: fp("1")}, "Originaltext gefunden"); err != nil || !ok {
		t.Fatalf("ersetzen: %v %v", ok, err)
	}
	if neuBewerten(t, s, j.ID) != 0 || len(neukandidaten(t, s, false)) != 1 {
		t.Fatal("Vormerkung nicht zurückgesetzt oder Fingerabdruck fehlt")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET neu_bewerten = 1 WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.MatchSetzen(ctx, j.ID, 70, "p", "f"); err != nil {
		t.Fatal(err)
	}
	if neuBewerten(t, s, j.ID) != 0 {
		t.Fatal("Match von aussen müsste die Vormerkung zurücksetzen")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET neu_bewerten = 1 WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	if k := neukandidaten(t, s, false); len(k) != 0 {
		t.Fatalf("von aussen gesetzt, trotz Vormerkung kein Kandidat: %+v", k)
	}
}
