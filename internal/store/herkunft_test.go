package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestHerkunftSetzen(t *testing.T) {
	s := neuerStore(t)
	ctx := context.Background()
	firma, _ := s.QuelleAnlegen(ctx, "Muster AG", model.ArtFirma, "")
	portal, _ := s.QuelleAnlegen(ctx, "Beispielportal", model.ArtPortal, "")
	lege := func(titel, url string, quelle int64) {
		t.Helper()
		if _, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: "Muster AG", URL: url, QuelleID: quelle}); err != nil {
			t.Fatal(err)
		}
	}
	lege("Informatikerin", "https://portal.example/1", portal.ID)
	lege("Informatikerin", "https://muster.example/1", firma.ID)
	lege("Informatikerin", "https://portal.example/2", portal.ID) // dieselbe Quelle zählt einmal
	lege("Gärtner", "https://hand.example/1", 0)

	jobs, err := s.Jobs(ctx, JobFilter{Sortierung: "titel"})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("%d Stellen, %v", len(jobs), err)
	}
	if err := s.HerkunftSetzen(ctx, jobs); err != nil {
		t.Fatal(err)
	}
	if jobs[0].Quellen != nil {
		t.Errorf("ohne Quelle: %+v", jobs[0].Quellen)
	}
	soll := []model.Herkunft{{Name: "Beispielportal", Art: model.ArtPortal}, {Name: "Muster AG", Art: model.ArtFirma}}
	if !reflect.DeepEqual(jobs[1].Quellen, soll) {
		t.Errorf("Quellen %+v, erwartet %+v", jobs[1].Quellen, soll)
	}
	if err := s.HerkunftSetzen(ctx, nil); err != nil {
		t.Errorf("leere Liste: %v", err)
	}
}
