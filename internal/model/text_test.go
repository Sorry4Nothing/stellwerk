package model

import (
	"strings"
	"testing"
)

func TestTextRangAusArt(t *testing.T) {
	for art, want := range map[string]int{
		ArtFirma: TextRangFirmenseite, ArtPortal: TextRangPortal, ArtMail: TextRangPortal,
		ArtAdzuna: TextRangPortal, "unbekannt": TextRangZusammenfassung, "": TextRangZusammenfassung,
	} {
		if got := TextRangAusArt(art); got != want {
			t.Errorf("Art %q: Rang %d, erwartet %d", art, got, want)
		}
	}
}

func TestTextErsetzt(t *testing.T) {
	lang := strings.Repeat("Du betreust die Arbeitsplätze unserer Kundschaft. ", 4) // gut 190 Zeichen
	faelle := []struct {
		name    string
		alt     string
		altRang int
		neu     string
		neuRang int
		want    bool
	}{
		{"höherer Rang ersetzt tieferen", "Kurzfassung", 1, "Originaltext der Firmenseite", 3, true},
		{"höherer Rang ersetzt auch einen längeren Text", lang, 2, "Kurzer Originaltext.", 3, true},
		{"tieferer Rang ersetzt nie", "Originaltext", 3, lang, 1, false},
		{"Rang 2 ersetzt Rang 3 nie", "Originaltext", 3, lang, 2, false},
		{"gleicher Rang: neuerer gilt", "Alter Text", 2, "Neuer Text", 2, true},
		{"leerer Text ersetzt nie", "Vorhanden", 1, "", 3, false},
		{"Leerraum ist leer", "Vorhanden", 1, " \n\t ", 3, false},
		{"leerer vorhandener weicht jedem Text", "", 3, "Text mit tiefem Rang", 1, true},
		{"nur Leerraum vorhanden weicht", "  \n", 3, "Text", 1, true},
		{"Ende mit Auslassungszeichen ersetzt nie", "Vorhanden", 1, "Du bist bei uns für den Support zuständig und …", 3, false},
		{"Ende mit drei Punkten ersetzt nie", "Vorhanden", 1, "Du bist bei uns für den Support ...  ", 1, false},
		{"gleicher Rang, unter 40 % der Länge, ersetzt nie", lang, 2, "Du betreust Arbeitsplätze.", 2, false},
		{"gleicher Rang, genau ab 40 % ersetzt", strings.Repeat("a", 100), 2, strings.Repeat("b", 40), 2, true},
		{"gleicher Rang, knapp unter 40 % ersetzt nie", strings.Repeat("a", 100), 2, strings.Repeat("b", 39), 2, false},
		{"leeren Text vorher: auch kurzer Text gilt", "", 1, "Kurz", 1, true},
	}
	for _, f := range faelle {
		if got := TextErsetzt(f.alt, f.altRang, f.neu, f.neuRang); got != f.want {
			t.Errorf("%s: %v, erwartet %v", f.name, got, f.want)
		}
	}
}
