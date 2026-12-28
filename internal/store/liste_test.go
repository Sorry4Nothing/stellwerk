package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func ptr[T any](v T) *T { return &v }

// 2500 Stellen, die älteste hat Match 90: sie steht zuoberst, und beim Nachladen fehlt keine.
func TestListeOhneObergrenze(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	alt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 2500 {
		var match any
		if i == 0 {
			match = 90
		} else if i%5 == 0 {
			match = 40 // viele gleiche Werte: die Reihenfolge muss trotzdem eindeutig sein
		}
		text := ""
		if i%2 == 0 {
			text = "Inserat"
		}
		zeit := zeitText(alt.Add(time.Duration(i/100) * time.Hour))
		if _, err := tx.Exec(`INSERT INTO job (dedupe_key, titel, firma, text, match, vorfilter, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, ?, ?, ?, 'ok', ?, ?)`,
			fmt.Sprint("k", i), fmt.Sprint("Stelle ", i), fmt.Sprintf("Firma %d", i%7), text, match, zeit, zeit); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	for _, sortierung := range []string{"match", "neu", "titel"} {
		gesehen := map[int64]bool{}
		for ab := 0; ; ab += 500 {
			l, err := s.Jobs(ctx, JobFilter{Sortierung: sortierung, Limit: 500, Offset: ab})
			if err != nil {
				t.Fatal(err)
			}
			if ab == 0 && sortierung == "match" && (l[0].Titel != "Stelle 0" || *l[0].Match != 90) {
				t.Errorf("zuoberst steht %q", l[0].Titel)
			}
			for _, j := range l {
				gesehen[j.ID] = true
			}
			if len(l) == 0 {
				break
			}
		}
		if len(gesehen) != 2500 {
			t.Errorf("%s: beim Nachladen %d verschiedene Stellen, erwartet 2500", sortierung, len(gesehen))
		}
	}
	if l, _ := s.Jobs(ctx, JobFilter{Alle: true}); len(l) != 2500 {
		t.Errorf("Alle: %d", len(l))
	}
	z, err := s.Zahlen(ctx, JobFilter{})
	if err != nil || z.Bewertet != 500 || z.Wartet != 1000 || z.OhneText != 1000 || z.Gespeichert != 2500 || len(z.Firmen) != 7 {
		t.Errorf("Zahlen = %+v, %v", z, err)
	}
}

func TestListeFilter(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	lege := func(titel, firma string, vermittler bool, pensum int, vorfilter string) {
		j, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: firma, IstVermittler: vermittler, PensumMax: pensum})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.VorfilterSetzen(ctx, j.ID, vorfilter, ""); err != nil {
			t.Fatal(err)
		}
	}
	lege("Maurer", "Alpha AG", false, 100, "ok")
	lege("Florist", "Beta GmbH", true, 60, "vorbehalt")
	lege("Bäcker", "Alpha AG", false, 0, "aus")
	for name, f := range map[string]struct {
		f JobFilter
		n int
	}{
		"Firma":           {JobFilter{Firma: "Alpha AG"}, 2},
		"Vermittler":      {JobFilter{Vermittler: ptr(true)}, 1},
		"kein Vermittler": {JobFilter{Vermittler: ptr(false)}, 2},
		"Pensum":          {JobFilter{PensumAb: 80}, 2}, // unbekanntes Pensum bleibt drin
		"nur Vorbehalt":   {JobFilter{Vorbehalt: "nur"}, 1},
		"ohne Vorbehalt":  {JobFilter{Vorbehalt: "ohne"}, 2},
		"ohne Aus":        {JobFilter{OhneAus: true}, 2},
		"nicht bewertet":  {JobFilter{Bewertet: ptr(false)}, 3},
		"bewertet":        {JobFilter{Bewertet: ptr(true)}, 0},
		"seit gestern":    {JobFilter{Seit: s.jetzt().Add(-24 * time.Hour)}, 3},
		"seit morgen":     {JobFilter{Seit: s.jetzt().Add(24 * time.Hour)}, 0},
	} {
		l, err := s.Jobs(ctx, f.f)
		n, err2 := s.JobsZaehlen(ctx, f.f)
		if err != nil || err2 != nil || len(l) != f.n || n != f.n {
			t.Errorf("%s: %d Stellen, gezählt %d, erwartet %d (%v %v)", name, len(l), n, f.n, err, err2)
		}
	}
}

func TestInitiativUndBekannte(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	for _, i := range []model.Initiativ{
		{Firma: "Muster Software AG", Ort: "Musterstadt", URL: "https://muster.example/jobs", Kontakt: "jobs@muster.example"},
		{Firma: "Muster Software AG", URL: "https://muster.example/jobs"}, // zweiter Fund ohne Ort und Kontakt
	} {
		if err := s.InitiativSpeichern(ctx, i); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.InitiativListe(ctx)
	if err != nil || len(l) != 1 || l[0].Ort != "Musterstadt" || l[0].Kontakt != "jobs@muster.example" {
		t.Errorf("Liste = %+v, %v", l, err)
	}
	if n, _ := s.JobsZaehlen(ctx, JobFilter{}); n != 0 {
		t.Errorf("Initiativ zählt als Stelle: %d", n)
	}

	mit, ohne := "https://muster.example/a", "https://muster.example/b"
	for adresse, text := range map[string]string{mit: "Inserat", ohne: ""} {
		if _, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Stelle " + adresse[len(adresse)-1:], Firma: "Muster AG", Text: text, URL: adresse}); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := s.BekannteMitText(ctx, mit); err != nil || len(b) != 1 || b[0].Titel != "Stelle a" {
		t.Errorf("mit Text: %+v, %v", b, err)
	}
	if b, _ := s.BekannteMitText(ctx, ohne); len(b) != 0 {
		t.Errorf("ohne Text gilt als bekannt: %+v", b)
	}
}
