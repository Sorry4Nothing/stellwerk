package store

import (
	"context"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestFirmenFortschritt(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)

	// Leer: alles null, kein Fehler.
	if f, err := s.FirmenFortschritt(ctx); err != nil || f != (FirmenFortschritt{}) {
		t.Fatalf("leer: %+v, %v", f, err)
	}

	liste := []Kandidat{
		{Host: "a.example", Name: "A AG", Website: "https://a.example"},
		{Host: "b.example", Name: "B AG", Website: "https://b.example"},
		{Host: "c.example", Name: "C AG", Website: "https://c.example"},
		{Host: "d.example", Name: "D AG", Website: "https://d.example"},
		{Host: "e.example", Name: "E AG", Website: "https://e.example"},
	}
	if err := s.FirmenErsetzen(ctx, liste, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	s.FirmaErgebnis(ctx, "a.example", PruefGefunden, "https://a.example/jobs")
	s.FirmaErgebnis(ctx, "b.example", PruefKeine, "")
	s.FirmaErgebnis(ctx, "c.example", PruefVerboten, "")
	s.FirmaErgebnis(ctx, "d.example", PruefGesperrt, "")
	// e bleibt offen.

	firma, _ := s.QuelleAnlegen(ctx, "A AG", model.ArtFirma, "https://a.example/jobs")
	adzuna, _ := s.QuelleAnlegen(ctx, "Adzuna", model.ArtAdzuna, "")
	// Eine Stelle mit zwei Fundorten (Firma und Adzuna) zählt einmal; eine von Adzuna allein zählt nicht.
	ok, _, _ := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Support", Firma: "A AG", Ort: "Musterstadt", URL: "https://a.example/jobs/1", QuelleID: firma.ID})
	s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Support", Firma: "A AG", Ort: "Musterstadt", URL: "https://adzuna.example/1", QuelleID: adzuna.ID})
	aus, _, _ := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Praktikum", Firma: "A AG", Ort: "Musterstadt", URL: "https://a.example/jobs/2", QuelleID: firma.ID})
	s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Nur bei Adzuna", Firma: "Z AG", Ort: "Musterstadt", URL: "https://adzuna.example/2", QuelleID: adzuna.ID})
	s.VorfilterSetzen(ctx, ok.ID, model.VorfilterOK, "")
	s.VorfilterSetzen(ctx, aus.ID, model.VorfilterAus, "Praktikum")

	f, err := s.FirmenFortschritt(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := FirmenFortschritt{Gesamt: 5, Geprueft: 4, Offen: 1, MitStellen: 1, Keine: 1, NichtGelesen: 2, Stellen: 2, Passend: 1}
	if f != want {
		t.Fatalf("Fortschritt:\n got %+v\nwant %+v", f, want)
	}
}
