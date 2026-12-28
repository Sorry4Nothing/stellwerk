package vorfilter

import (
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alle Stellen und Firmen sind erfunden.
func TestPruefen(t *testing.T) {
	c := config.Vorfilter{
		KoTitel:    []string{"Praktikum", "Senior", "Lehrstelle", "Äbtissin"},
		MinPensum:  80,
		Regionen:   []string{"Musterstadt", "Beispieldorf"},
		Stichworte: []string{"Support", "Entwickler"},
	}
	// ok ist eine Stelle, die alle Regeln besteht; Fälle ändern nur ein Feld.
	ok := func(f func(*model.Job)) model.Job {
		j := model.Job{Titel: "ICT Support", Firma: "Muster AG", Ort: "Musterstadt", PensumMin: 80, PensumMax: 100, Text: "Wir suchen Verstärkung."}
		if f != nil {
			f(&j)
		}
		return j
	}

	tests := []struct {
		name  string
		c     config.Vorfilter
		job   model.Job
		ergeb string
		grund string // Teilstring; leer bei ok
	}{
		{"alles passt", c, ok(nil), model.VorfilterOK, ""},
		{"leere Konfiguration lässt alles durch", config.Vorfilter{}, model.Job{Titel: "Praktikum Kochen", Ort: "Irgendwo", PensumMax: 10}, model.VorfilterOK, ""},

		{"abgelaufen", c, ok(func(j *model.Job) { j.Abgelaufen = true }), model.VorfilterAus, "Inserat abgelaufen"},
		{"abgelaufen schlägt Titel", c, ok(func(j *model.Job) { j.Abgelaufen = true; j.Titel = "Praktikum" }), model.VorfilterAus, "Inserat abgelaufen"},

		{"ko: ganzes Wort", c, ok(func(j *model.Job) { j.Titel = "Senior Engineer ICT Support" }), model.VorfilterAus, "Titel enthält «Senior»"},
		{"ko: Grossschreibung egal", c, ok(func(j *model.Job) { j.Titel = "PRAKTIKUM Support" }), model.VorfilterAus, "«Praktikum»"},
		{"ko: am Ende", c, ok(func(j *model.Job) { j.Titel = "Lehrstelle EFZ" }), model.VorfilterAus, "«Lehrstelle»"},
		{"ko: mit Bindestrich", c, ok(func(j *model.Job) { j.Titel = "Senior-Entwickler" }), model.VorfilterAus, "«Senior»"},
		{"ko: Wortgrenze, Seniorenbetreuer bleibt", c, ok(func(j *model.Job) { j.Titel = "Seniorenbetreuer Support" }), model.VorfilterOK, ""},
		{"ko: Wortteil davor trifft nicht", c, ok(func(j *model.Job) { j.Titel = "Teamsenior Support" }), model.VorfilterOK, ""},
		{"ko: nur im Titel, nicht im Text", c, ok(func(j *model.Job) { j.Text = "Kein Praktikum, kein Senior" }), model.VorfilterOK, ""},
		{"ko: Umlaut ganzes Wort", c, ok(func(j *model.Job) { j.Titel = "äbtissin Support" }), model.VorfilterAus, "«Äbtissin»"},
		{"ko: Umlaut als Teil eines Worts", c, ok(func(j *model.Job) { j.Titel = "Äbtissinnenhilfe Support" }), model.VorfilterOK, ""},
		{"ko: Treffer nach Fehlversuch", c, ok(func(j *model.Job) { j.Titel = "Seniorenbetreuer, später Senior" }), model.VorfilterAus, "«Senior»"},

		{"pensum: darunter", c, ok(func(j *model.Job) { j.PensumMin, j.PensumMax = 40, 60 }), model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %"},
		{"pensum: genau an der Grenze", c, ok(func(j *model.Job) { j.PensumMin, j.PensumMax = 80, 80 }), model.VorfilterOK, ""},
		{"pensum: knapp darunter", c, ok(func(j *model.Job) { j.PensumMin, j.PensumMax = 79, 79 }), model.VorfilterVorbehalt, "79 %"},
		{"pensum: Spanne bis darüber", c, ok(func(j *model.Job) { j.PensumMin, j.PensumMax = 60, 100 }), model.VorfilterOK, ""},
		{"pensum: unbekannt", c, ok(func(j *model.Job) { j.PensumMin, j.PensumMax = 0, 0 }), model.VorfilterOK, ""},

		{"region: ausserhalb", c, ok(func(j *model.Job) { j.Ort = "Fernstadt" }), model.VorfilterAus, "Ort «Fernstadt» liegt ausserhalb der Region"},
		{"region: Grossschreibung egal", c, ok(func(j *model.Job) { j.Ort = "MUSTERSTADT" }), model.VorfilterOK, ""},
		{"region: Teilwort", c, ok(func(j *model.Job) { j.Ort = "8000 Musterstadt ZH" }), model.VorfilterOK, ""},
		{"region: mehrere Orte, einer passt", c, ok(func(j *model.Job) { j.Ort = "Fernstadt, Beispieldorf" }), model.VorfilterOK, ""},
		{"region: mehrere Orte, keiner passt", c, ok(func(j *model.Job) { j.Ort = "Fernstadt, Weitweg" }), model.VorfilterAus, "ausserhalb"},
		{"region: Ort unbekannt", c, ok(func(j *model.Job) { j.Ort = "" }), model.VorfilterOK, ""},
		{"region: Ort nur Leerzeichen", c, ok(func(j *model.Job) { j.Ort = "  " }), model.VorfilterOK, ""},
		{"region: keine Regionen konfiguriert", config.Vorfilter{Regionen: nil}, ok(func(j *model.Job) { j.Ort = "Fernstadt" }), model.VorfilterOK, ""},
		{"region: Umlaut-Ort", config.Vorfilter{Regionen: []string{"Zürich"}}, ok(func(j *model.Job) { j.Ort = "ZÜRICH Nord" }), model.VorfilterOK, ""},

		{"stichwort: im Titel", c, ok(func(j *model.Job) { j.Titel = "ICT Support" }), model.VorfilterOK, ""},
		{"stichwort: nur im Text", c, ok(func(j *model.Job) { j.Titel = "Mitarbeiter"; j.Text = "Als Entwickler bei uns" }), model.VorfilterOK, ""},
		{"stichwort: als Wortteil, Grossschreibung egal", c, ok(func(j *model.Job) { j.Titel = "Mitarbeiter"; j.Text = "SOFTWAREENTWICKLER gesucht" }), model.VorfilterOK, ""},
		{"stichwort: keines", c, ok(func(j *model.Job) { j.Titel = "Mitarbeiter Lager"; j.Text = "Pakete packen" }), model.VorfilterAus, "Kein Stichwort aus dem Suchprofil im Inserat"},
		{"stichwort: ohne Text zählt der Titel", c, ok(func(j *model.Job) { j.Titel = "Mitarbeiter Lager"; j.Text = "" }), model.VorfilterAus, "Titel passt nicht"},
		{"stichwort: Text nur Leerraum zählt als leer", c, ok(func(j *model.Job) { j.Titel = "Mitarbeiter Lager"; j.Text = " \n\t" }), model.VorfilterAus, "Titel passt nicht"},
		{"stichwort: ko-Wort im Titel gilt ohne Text", c, ok(func(j *model.Job) { j.Titel = "Praktikum Lager"; j.Text = "" }), model.VorfilterAus, "Titel enthält"},
		{"stichwort: keine konfiguriert", config.Vorfilter{}, ok(func(j *model.Job) { j.Titel = "Mitarbeiter Lager"; j.Text = "" }), model.VorfilterOK, ""},

		{"leere Einträge in der Konfiguration", config.Vorfilter{KoTitel: []string{"", " "}, Regionen: []string{""}, Stichworte: []string{""}}, ok(nil), model.VorfilterOK, ""},

		{"Reihenfolge: ko vor pensum", c, ok(func(j *model.Job) { j.Titel = "Praktikum Support"; j.PensumMax = 20; j.Ort = "Fernstadt" }), model.VorfilterAus, "Titel enthält"},
		{"Reihenfolge: region vor pensum", c, ok(func(j *model.Job) { j.PensumMax = 20; j.Ort = "Fernstadt" }), model.VorfilterAus, "Ort"},
		{"Reihenfolge: region vor stichwort", c, ok(func(j *model.Job) { j.Titel = "Lager"; j.Ort = "Fernstadt" }), model.VorfilterAus, "Ort"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, g := Pruefen(tt.c, tt.job)
			if e != tt.ergeb {
				t.Fatalf("Ergebnis %q (Grund %q), erwartet %q", e, g, tt.ergeb)
			}
			if tt.ergeb == model.VorfilterOK && g != "" {
				t.Fatalf("ok darf keinen Grund haben, ist %q", g)
			}
			if !strings.Contains(g, tt.grund) {
				t.Fatalf("Grund %q enthält nicht %q", g, tt.grund)
			}
			if tt.ergeb != model.VorfilterOK && g == "" {
				t.Fatal("aus und vorbehalt brauchen einen Grund")
			}
		})
	}
}

func TestNeuRuftPruefen(t *testing.T) {
	f := Neu(config.Vorfilter{KoTitel: []string{"Praktikum"}})
	if e, g := f(model.Job{Titel: "Praktikum Muster AG"}); e != model.VorfilterAus || g == "" {
		t.Fatalf("Neu: %q %q", e, g)
	}
}

// Jeder Grund, den Pruefen nennt, gehört zu einer Art; der Einzeltext (Wort, Ort, Zahl) ändert sie nicht.
func TestArt(t *testing.T) {
	c := config.Vorfilter{KoTitel: []string{"Praktikum"}, MinPensum: 80, Regionen: []string{"Musterstadt"}, Stichworte: []string{"Support"}}
	basis := model.Job{Titel: "ICT Support", Ort: "Musterstadt", PensumMax: 100, Text: "Text"}
	fall := []struct {
		art string
		job func(*model.Job)
	}{
		{ArtAbgelaufen, func(j *model.Job) { j.Abgelaufen = true }},
		{ArtTitel, func(j *model.Job) { j.Titel = "Praktikum Support" }},
		{ArtOrt, func(j *model.Job) { j.Ort = "Fernstadt" }},
		{ArtStichwort, func(j *model.Job) { j.Titel, j.Text = "Lager", "Pakete packen" }},
	}
	for _, f := range fall {
		j := basis
		f.job(&j)
		erg, grund := Pruefen(c, j)
		if erg != model.VorfilterAus || Art(grund) != f.art {
			t.Errorf("%q: Art %q, erwartet %q", grund, Art(grund), f.art)
		}
	}
	// Vorbehalt: zu tiefes Pensum, IT-Titel ohne Stichwort, beides zusammen (zählt als IT).
	vorbehalt := []struct {
		art string
		job func(*model.Job)
	}{
		{ArtPensum, func(j *model.Job) { j.PensumMax = 40 }},
		{ArtITOhneStichwort, func(j *model.Job) { j.Titel, j.Text = "Cloud Engineer", "Pakete packen" }},
		{ArtITOhneStichwort, func(j *model.Job) { j.Titel, j.Text, j.PensumMax = "Cloud Engineer", "Pakete packen", 40 }},
	}
	for _, f := range vorbehalt {
		j := basis
		f.job(&j)
		erg, grund := Pruefen(c, j)
		if erg != model.VorfilterVorbehalt || Art(grund) != f.art {
			t.Errorf("%q: Ergebnis %q, Art %q, erwartet %q", grund, erg, Art(grund), f.art)
		}
	}
	if Art("") != ArtAndere || Art("etwas Neues") != ArtAndere {
		t.Error("Unbekanntes muss «andere» sein")
	}
}
