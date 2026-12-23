package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

type fakeBewertung struct {
	da, laeuft bool
	neu        int
}

func (f fakeBewertung) Eingerichtet() bool { return f.da }
func (f fakeBewertung) Laeuft() bool       { return f.laeuft }

func (f fakeBewertung) Vorgemerkt(context.Context) int { return f.neu }

func TestBewertungStand(t *testing.T) {
	type stand struct {
		Eingerichtet bool `json:"eingerichtet"`
		Laeuft       bool `json:"laeuft"`
		Offen        int  `json:"offen"`
		OhneText     int  `json:"ohne_text"`
		NeuBewerten  int  `json:"neu_bewerten"`
		LetzterLauf  *struct {
			Modell   string `json:"modell"`
			Bewertet int    `json:"bewertet"`
			Fehler   string `json:"fehler"`
		} `json:"letzter_lauf"`
	}

	// Nicht eingerichtet, noch nie gelaufen.
	u := neueUmgebung(t, nil)
	rec := u.anfrage("GET", "/api/v1/bewertung", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status %d", rec.Code)
	}
	if s := lies[stand](t, rec); s.Eingerichtet || s.Laeuft || s.Offen != 0 || s.LetzterLauf != nil {
		t.Fatalf("leer: %+v", s)
	}

	// Eingerichtet, mit offenen Stellen und einem Lauf mit Fehler. Die Adresse des Servers steht nirgends.
	u = neueUmgebung(t, func(d *Deps) { d.Bewertung = fakeBewertung{da: true, laeuft: true, neu: 4} })
	ctx := context.Background()
	for i, text := range []string{"Text", ""} {
		j, _, err := u.store.StelleSpeichern(ctx, model.NeueStelle{Titel: "Stelle", Firma: "Muster AG", Ort: "Ort" + string(rune('A'+i)), Text: text})
		if err != nil {
			t.Fatal(err)
		}
		_ = u.store.VorfilterSetzen(ctx, j.ID, model.VorfilterOK, "")
	}
	ende := time.Now()
	_ = u.store.BewertungLaufSpeichern(ctx, model.BewertungLauf{Start: ende, Ende: &ende, Modell: "klein", Geprueft: 3, Bewertet: 2, Fehler: "Modell-Server nicht erreichbar"})
	rec = u.anfrage("GET", "/api/v1/bewertung", "")
	s := lies[stand](t, rec)
	if !s.Eingerichtet || !s.Laeuft || s.Offen != 1 || s.OhneText != 1 || s.NeuBewerten != 4 || s.LetzterLauf == nil ||
		s.LetzterLauf.Modell != "klein" || s.LetzterLauf.Bewertet != 2 || s.LetzterLauf.Fehler != "Modell-Server nicht erreichbar" {
		t.Fatalf("Stand: %+v", s)
	}
	if strings.Contains(strings.ToLower(rec.Body.String()), "http") {
		t.Fatalf("Adresse in der Antwort: %s", rec.Body.String())
	}
}

// Wartende Stellen zählen «ok» und «vorbehalt», nie «aus».
func TestBewertungZaehltVorbehaltMit(t *testing.T) {
	u := neueUmgebung(t, func(d *Deps) { d.Bewertung = fakeBewertung{da: true} })
	ctx := context.Background()
	for i, vf := range []string{model.VorfilterOK, model.VorfilterVorbehalt, model.VorfilterAus} {
		j, _, err := u.store.StelleSpeichern(ctx, model.NeueStelle{Titel: "Stelle", Firma: "Beispiel Software GmbH", Ort: "Ort" + string(rune('A'+i)), Text: "Text"})
		if err != nil {
			t.Fatal(err)
		}
		_ = u.store.VorfilterSetzen(ctx, j.ID, vf, "")
	}
	s := lies[struct {
		Offen int `json:"offen"`
	}](t, u.anfrage("GET", "/api/v1/bewertung", ""))
	if s.Offen != 2 {
		t.Fatalf("offen: %d, erwartet 2 (ok und vorbehalt)", s.Offen)
	}
}
