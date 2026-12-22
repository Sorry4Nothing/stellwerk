package store

import (
	"context"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestEinstellungenSchreibenUeberschreibtUndLiest(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	if m, err := s.EinstellungenLesen(ctx); err != nil || len(m) != 0 {
		t.Fatalf("frisch: %v %v", m, err)
	}
	if err := s.EinstellungenSchreiben(ctx, map[string]string{"umkreis_km": "18", "adresse": `"Beispielweg 1"`}); err != nil {
		t.Fatal(err)
	}
	if err := s.EinstellungenSchreiben(ctx, map[string]string{"umkreis_km": "25"}); err != nil {
		t.Fatal(err)
	}
	m, _ := s.EinstellungenLesen(ctx)
	if m["umkreis_km"] != "25" || m["adresse"] != `"Beispielweg 1"` {
		t.Fatalf("gelesen: %v", m)
	}
}

func TestGeoZwischenspeicher(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	if _, bekannt, err := s.GeoLesen(ctx, "beispieldorf"); err != nil || bekannt {
		t.Fatalf("unbekannt erwartet: %v %v", bekannt, err)
	}
	if err := s.GeoSchreiben(ctx, "beispieldorf", &model.Punkt{Lat: 47.2, Lon: 8.7, Name: "Beispieldorf"}); err != nil {
		t.Fatal(err)
	}
	p, bekannt, _ := s.GeoLesen(ctx, "beispieldorf")
	if !bekannt || p == nil || p.Lat != 47.2 || p.Name != "Beispieldorf" {
		t.Fatalf("gelesen: %+v %v", p, bekannt)
	}
	// «Nicht gefunden» ist ein eigener, bekannter Zustand.
	if err := s.GeoSchreiben(ctx, "nirgendwo", nil); err != nil {
		t.Fatal(err)
	}
	if p, bekannt, _ := s.GeoLesen(ctx, "nirgendwo"); !bekannt || p != nil {
		t.Fatalf("nicht gefunden: %+v %v", p, bekannt)
	}
}
