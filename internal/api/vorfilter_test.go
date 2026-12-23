package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alle Firmen, Orte und Stellen sind erfunden.
func TestVorfilterStand(t *testing.T) {
	type gruppe struct {
		Art    string `json:"art"`
		Anzahl int    `json:"anzahl"`
	}
	type stand struct {
		Ok               int      `json:"ok"`
		Vorbehalt        int      `json:"vorbehalt"`
		Aus              int      `json:"aus"`
		Gruende          []gruppe `json:"gruende"`
		VorbehaltGruende []gruppe `json:"vorbehalt_gruende"`
	}

	// Leer: Zahlen 0 und eine leere Liste, kein null.
	u := neueUmgebung(t, nil)
	rec := u.anfrage("GET", "/api/v1/jobs/vorfilter", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status %d", rec.Code)
	}
	if s := lies[stand](t, rec); s.Ok != 0 || s.Vorbehalt != 0 || s.Aus != 0 || s.Gruende == nil || s.VorbehaltGruende == nil {
		t.Fatalf("leer: %+v (%s)", s, rec.Body.String())
	}

	ctx := context.Background()
	stelle := func(titel, ort, ergebnis, grund string, status model.Status) {
		t.Helper()
		j, _, err := u.store.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: "Muster AG", Ort: ort})
		if err != nil {
			t.Fatal(err)
		}
		if ergebnis != "" {
			if err := u.store.VorfilterSetzen(ctx, j.ID, ergebnis, grund); err != nil {
				t.Fatal(err)
			}
		}
		if status != model.StatusGefunden {
			if err := u.store.StatusSetzen(ctx, j.ID, status, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	stelle("A1", "Musterstadt", model.VorfilterOK, "", model.StatusGefunden)
	stelle("A2", "Musterstadt", model.VorfilterOK, "", model.StatusGefunden)
	// Verschiedene Wörter und Orte, gleiche Art: eine Gruppe.
	stelle("B1", "Ort1", model.VorfilterAus, "Ort «Ort1» liegt ausserhalb der Region", model.StatusGefunden)
	stelle("B2", "Ort2", model.VorfilterAus, "Ort «Ort2» liegt ausserhalb der Region", model.StatusGefunden)
	stelle("B3", "Ort3", model.VorfilterAus, "Ort «Ort3» liegt ausserhalb der Region", model.StatusGefunden)
	stelle("C1", "x", model.VorfilterAus, "Titel enthält «Senior»", model.StatusGefunden)
	stelle("C2", "y", model.VorfilterAus, "Titel enthält «Praktikum»", model.StatusGefunden)
	stelle("D1", "z", model.VorfilterAus, "Pensum 40 % liegt unter 60 %", model.StatusGefunden)
	stelle("E1", "z", model.VorfilterAus, "Seltsamer neuer Grund", model.StatusGefunden)
	// Vorbehalt: zählt weder bei «ok» noch bei «aus», hat eigene Gründe.
	stelle("G1", "Musterstadt", model.VorfilterVorbehalt, "IT, aber kein Stichwort", model.StatusGefunden)
	stelle("G2", "Musterstadt", model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %", model.StatusGefunden)
	stelle("G3", "Musterstadt", model.VorfilterVorbehalt, "Pensum 40 %, du suchst ab 80 %", model.StatusGefunden)
	// Nicht gezählt: noch nicht geprüft, schon beworben.
	stelle("F1", "z", "", "", model.StatusGefunden)
	stelle("F2", "z", model.VorfilterAus, "Inserat abgelaufen", model.StatusBeworben)

	s := lies[stand](t, u.anfrage("GET", "/api/v1/jobs/vorfilter", ""))
	if s.Ok != 2 || s.Vorbehalt != 3 || s.Aus != 7 {
		t.Fatalf("Zahlen: %+v", s)
	}
	erwartet := []struct {
		art    string
		anzahl int
	}{{"ort", 3}, {"titel", 2}, {"andere", 1}, {"pensum", 1}}
	if len(s.Gruende) != len(erwartet) {
		t.Fatalf("Gründe: %+v", s.Gruende)
	}
	for i, e := range erwartet {
		if s.Gruende[i].Art != e.art || s.Gruende[i].Anzahl != e.anzahl {
			t.Fatalf("Grund %d: %+v, erwartet %+v", i, s.Gruende[i], e)
		}
	}
	if len(s.VorbehaltGruende) != 2 || s.VorbehaltGruende[0] != (gruppe{"pensum", 2}) || s.VorbehaltGruende[1] != (gruppe{"it_ohne_stichwort", 1}) {
		t.Fatalf("Vorbehalt-Gründe: %+v", s.VorbehaltGruende)
	}
}
