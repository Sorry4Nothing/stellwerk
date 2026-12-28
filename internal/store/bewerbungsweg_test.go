package store

import (
	"context"
	"errors"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestBewerbungswegStaerkeGewinnt(t *testing.T) {
	ctx := context.Background()
	mail := func(a, stelle string, inserat bool) model.Bewerbungsweg {
		return model.Bewerbungsweg{Art: model.WegMail, Adresse: a, Fundstelle: stelle, AusInserat: inserat}
	}
	keiner := model.Bewerbungsweg{Art: model.WegKeiner, Fundstelle: "https://mail-link.example/1"}
	allgemein := mail("info@firma.example", "https://firma.example/", false)
	seite := mail("jobs@firma.example", "https://firma.example/1", true)
	for name, f := range map[string]struct{ alt, neu, want model.Bewerbungsweg }{
		"leer nimmt keiner":              {model.Bewerbungsweg{}, keiner, keiner},
		"allgemein ersetzt keiner":       {keiner, allgemein, allgemein},
		"keiner ersetzt nichts":          {allgemein, keiner, allgemein},
		"Inserat ersetzt allgemein":      {allgemein, seite, seite},
		"allgemein ersetzt Inserat nie":  {seite, allgemein, seite},
		"keiner ersetzt Inserat nie":     {seite, keiner, seite},
		"andere Seite ersetzt nicht":     {seite, mail("x@firma.example", "https://firma.example/2", true), seite},
		"gleiche Seite ist neuer":        {seite, mail("x@firma.example", seite.Fundstelle, true), mail("x@firma.example", seite.Fundstelle, true)},
		"Stellenseite ersetzt Text-Fund": {mail("a@firma.example", model.FundstelleInserat, true), seite, seite},
	} {
		t.Run(name, func(t *testing.T) {
			s := neuerStore(t)
			j, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "T", Firma: "F"})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range []model.Bewerbungsweg{f.alt, f.neu} {
				if err := s.BewerbungswegVorschlagen(ctx, j.ID, w); err != nil {
					t.Fatal(err)
				}
			}
			if got, _ := s.BewerbungswegLesen(ctx, j.ID); got != f.want {
				t.Errorf("Weg = %+v, erwartet %+v", got, f.want)
			}
		})
	}
}

func TestBewerbungswegVomNutzerBleibt(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	n := model.NeueStelle{Titel: "T", Firma: "F", Weg: model.Bewerbungsweg{Art: model.WegMail, Adresse: "jobs@firma.example", Fundstelle: "https://firma.example/1", AusInserat: true}}
	j, _, err := s.StelleSpeichern(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := s.BewerbungswegLesen(ctx, j.ID); w != n.Weg {
		t.Fatalf("beim Speichern: %+v", w)
	}
	vomNutzer := model.Bewerbungsweg{Art: model.WegMail, Adresse: "anna@firma.example", Fundstelle: "https://firma.example/kontakt"}
	if err := s.BewerbungswegSetzen(ctx, j.ID, vomNutzer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.StelleSpeichern(ctx, n); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.BewerbungswegLesen(ctx, j.ID); w != vomNutzer {
		t.Errorf("Angabe des Nutzers ersetzt: %+v", w)
	}
	// Leeren gibt den Weg wieder frei.
	if err := s.BewerbungswegSetzen(ctx, j.ID, model.Bewerbungsweg{}); err != nil {
		t.Fatal(err)
	}
	s.StelleSpeichern(ctx, n)
	if w, _ := s.BewerbungswegLesen(ctx, j.ID); w != n.Weg {
		t.Errorf("nach dem Leeren: %+v", w)
	}
	// Ab «beworben» ändert die Automatik nichts mehr.
	if err := s.StatusSetzen(ctx, j.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	n.Weg.Adresse = "neu@firma.example"
	s.StelleSpeichern(ctx, n)
	if w, _ := s.BewerbungswegLesen(ctx, j.ID); w.Adresse != "jobs@firma.example" {
		t.Errorf("nach der Bewerbung geändert: %+v", w)
	}
}

func TestBewerbungswegPruefung(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j, _, _ := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "T", Firma: "F"})
	for _, w := range []model.Bewerbungsweg{
		{Art: "brief"},
		{Art: model.WegMail, Adresse: "a@b.example\r\nBcc: c@d.example"},
		{Art: model.WegMail},
		{Art: model.WegFormular, Adresse: "http://firma.example/x"},
		{Art: model.WegFormular, Adresse: "https://www.jobs.ch/x"},
		{Art: model.WegFormular, Adresse: "https://nutzer:wort@firma.example/x"},
		{Art: model.WegKeiner, Adresse: "a@b.example"},
	} {
		if err := s.BewerbungswegSetzen(ctx, j.ID, w); !errors.Is(err, ErrWegUngueltig) {
			t.Errorf("%+v: %v", w, err)
		}
	}
	if err := s.BewerbungswegSetzen(ctx, 999, model.Bewerbungsweg{Art: model.WegKeiner}); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("unbekannte Stelle: %v", err)
	}
	if _, err := s.BewerbungswegLesen(ctx, 999); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("unbekannte Stelle lesen: %v", err)
	}
	// Ein unbrauchbarer Weg aus dem Crawler verhindert die Stelle nicht.
	if _, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "U", Firma: "F", Weg: model.Bewerbungsweg{Art: model.WegMail, Adresse: "kaputt"}}); err != nil {
		t.Error(err)
	}
}

func TestWegeAusTextNachtragen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	lege := func(titel, text string, rang int) int64 {
		j, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: "F " + titel, Text: text, TextRang: rang})
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	portal := lege("Alpha", "Bewerbung an jobs@firma.example", model.TextRangPortal)
	aussen := lege("Beta", "Bewerbung an jobs@firma.example", model.TextRangZusammenfassung)
	zwei := lege("Gamma", "a@firma.example b@firma.example", model.TextRangPortal)
	if n, err := s.WegeAusTextNachtragen(ctx); err != nil || n != 2 {
		t.Fatalf("n = %d, %v", n, err)
	}
	want := model.Bewerbungsweg{Art: model.WegMail, Adresse: "jobs@firma.example", Fundstelle: model.FundstelleInserat, AusInserat: true}
	if w, _ := s.BewerbungswegLesen(ctx, portal); w != want {
		t.Errorf("Portal: %+v", w)
	}
	want.AusInserat, want.Fundstelle = false, "Gespeicherter Text, nicht das Original"
	if w, _ := s.BewerbungswegLesen(ctx, aussen); w != want {
		t.Errorf("von aussen: %+v", w)
	}
	if w, _ := s.BewerbungswegLesen(ctx, zwei); w.Art != "" {
		t.Errorf("zwei Adressen: %+v", w)
	}
}
