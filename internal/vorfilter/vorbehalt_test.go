package vorfilter

import (
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alle Stellen und Firmen sind erfunden.
func TestVorbehalt(t *testing.T) {
	c := config.Vorfilter{
		KoTitel:    []string{"Senior", "Praktikum"},
		MinPensum:  80,
		Regionen:   []string{"Musterstadt"},
		Stichworte: []string{"Support", "Applikation"},
	}
	// stelle ist eine Stelle ohne Stichwort im Text; Fälle ändern einzelne Felder.
	stelle := func(titel, firma string, f func(*model.Job)) model.Job {
		j := model.Job{Titel: titel, Firma: firma, Ort: "Musterstadt", PensumMin: 80, PensumMax: 100, Text: "Wir bieten eine abwechslungsreiche Aufgabe."}
		if f != nil {
			f(&j)
		}
		return j
	}
	const itGrund = "IT, aber kein Stichwort"
	tests := []struct {
		name  string
		c     config.Vorfilter
		job   model.Job
		ergeb string
		grund string // genauer Text; leer bei ok
	}{
		{"IT-Titel ohne Stichwort", c, stelle("Cloud Solution Engineer", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: DevOps", c, stelle("Network DevOps Engineer", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: Wortteil Cloud", c, stelle("Cloud-Engineer", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: Informatiker trifft Informatik", c, stelle("Informatiker EFZ", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: C#", c, stelle("C# Entwickler", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: .NET", c, stelle("Backend Entwickler .NET", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel: Data Engineer", c, stelle("Data Engineer (m/w/d)", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Titel mit Stichwort im Text ist ok", c, stelle("Cloud Engineer", "Muster AG", func(j *model.Job) { j.Text = "Applikation betreuen" }), model.VorfilterOK, ""},
		{"IT-Titel ohne Text: Thema unbekannt, ok", c, stelle("Cloud Engineer", "Muster AG", func(j *model.Job) { j.Text = "" }), model.VorfilterOK, ""},
		{"Elektriker bleibt aus", c, stelle("Elektriker EFZ", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"IT als Wort: Digital trifft nicht", c, stelle("Digital Marketing Manager", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"IT als Wort: IT trifft", c, stelle("Sachbearbeiter IT", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT als Wort: in Klammern", c, stelle("Sachbearbeiter (IT)", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"Java als ganzes Wort", c, stelle("Java Entwickler", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"JavaScript hat einen eigenen Eintrag", c, stelle("JavaScript Entwickler", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"Java trifft nicht in Javanese", c, stelle("Javanese Koch", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"iOS nur als ganzes Wort", c, stelle("Kiosk Mitarbeiter", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},

		{"Projektleitung bei IT-Firma", c, stelle("Project Manager", "Muster Software AG", nil), model.VorfilterVorbehalt, itGrund},
		{"Projektleitung bei IT-Firma: IT als Wort", c, stelle("Projektleiterin", "Beispiel IT Services", nil), model.VorfilterVorbehalt, itGrund},
		{"Projektleitung bei Metallbau bleibt aus", c, stelle("Project Manager", "Beispiel Metallbau AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"Projektleitung mit IT im Titel", c, stelle("Projektleiter ICT", "Beispiel Metallbau AG", nil), model.VorfilterVorbehalt, itGrund},
		{"IT-Firma allein macht keine Stelle zur IT-Stelle", c, stelle("Buchhalter", "Muster Software AG", nil), model.VorfilterAus, "Kein Stichwort"},

		{"Lehrer Informatik bleibt aus", c, stelle("Lehrer Informatik", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"Lehrerin Informatik bleibt aus", c, stelle("Informatiklehrerin", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"Dozent Informatik bleibt aus", c, stelle("Dozent Informatik", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"Dozierende Cloud bleibt aus", c, stelle("Dozierende Cloud Computing", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"Lehrperson mit Stichwort im Text bleibt ok (heutiges Verhalten)", c, stelle("Lehrer Informatik", "Muster AG", func(j *model.Job) { j.Text = "Support im Schulhaus" }), model.VorfilterOK, ""},

		{"Pensum, Thema passt: Vorbehalt", c, stelle("ICT Support", "Muster AG", func(j *model.Job) { j.PensumMin, j.PensumMax = 40, 60; j.Text = "Support" }), model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %"},
		{"Pensum, Nicht-IT mit Stichwort im Text: Vorbehalt", c, stelle("Sachbearbeiter", "Muster AG", func(j *model.Job) { j.PensumMax = 60; j.Text = "Applikation" }), model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %"},
		{"Pensum, IT ohne Stichwort: beide Gründe in einem", c, stelle("Cloud Engineer", "Muster AG", func(j *model.Job) { j.PensumMax = 60 }), model.VorfilterVorbehalt, itGrund + " · Pensum 60 %, du suchst ab 80 %"},
		{"Pensum, Nicht-IT ohne Stichwort: aus wegen Thema", c, stelle("Elektriker EFZ", "Muster AG", func(j *model.Job) { j.PensumMax = 60 }), model.VorfilterAus, "Kein Stichwort"},
		{"Pensum ohne Text: Thema unbekannt, Vorbehalt wegen Pensum", c, stelle("Sachbearbeiter", "Muster AG", func(j *model.Job) { j.PensumMax = 60; j.Text = "" }), model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %"},

		{"abgelaufen schlägt IT", c, stelle("Cloud Engineer", "Muster AG", func(j *model.Job) { j.Abgelaufen = true }), model.VorfilterAus, "Inserat abgelaufen"},
		{"ko im Titel schlägt IT", c, stelle("Senior Cloud Engineer", "Muster AG", nil), model.VorfilterAus, "Titel enthält «Senior»"},
		{"ko im Titel schlägt Pensum-Vorbehalt", c, stelle("Praktikum Support", "Muster AG", func(j *model.Job) { j.PensumMax = 20 }), model.VorfilterAus, "Titel enthält «Praktikum»"},
		{"Region schlägt IT", c, stelle("Cloud Engineer", "Muster AG", func(j *model.Job) { j.Ort = "Fernstadt" }), model.VorfilterAus, "Ort «Fernstadt» liegt ausserhalb der Region"},
		{"Region schlägt Pensum", c, stelle("ICT Support", "Muster AG", func(j *model.Job) { j.Ort = "Fernstadt"; j.PensumMax = 20; j.Text = "Support" }), model.VorfilterAus, "Ort «Fernstadt»"},

		{"keine Stichwörter: nur das Pensum zählt", config.Vorfilter{MinPensum: 80}, stelle("Elektriker", "Muster AG", func(j *model.Job) { j.PensumMax = 60 }), model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %"},
		{"eigene it_titel ersetzen die Vorgabe", config.Vorfilter{Stichworte: []string{"Support"}, ITTitel: []string{"Zauberei"}}, stelle("Cloud Engineer", "Muster AG", nil), model.VorfilterAus, "Kein Stichwort"},
		{"eigene it_titel treffen", config.Vorfilter{Stichworte: []string{"Support"}, ITTitel: []string{"Zauberei"}}, stelle("Zauberei Spezialist", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
		{"leere it_titel: Vorgabe gilt", config.Vorfilter{Stichworte: []string{"Support"}, ITTitel: []string{" "}}, stelle("Cloud Engineer", "Muster AG", nil), model.VorfilterVorbehalt, itGrund},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, g := Pruefen(tt.c, tt.job)
			if e != tt.ergeb {
				t.Fatalf("Ergebnis %q (Grund %q), erwartet %q", e, g, tt.ergeb)
			}
			switch {
			case tt.ergeb == model.VorfilterOK && g != "":
				t.Fatalf("ok darf keinen Grund haben, ist %q", g)
			case tt.ergeb == model.VorfilterVorbehalt && g != tt.grund:
				t.Fatalf("Grund %q, erwartet %q", g, tt.grund)
			case tt.ergeb == model.VorfilterAus && !strings.Contains(g, tt.grund):
				t.Fatalf("Grund %q enthält nicht %q", g, tt.grund)
			}
		})
	}
}
