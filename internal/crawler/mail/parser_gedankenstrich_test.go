package mail

import (
	"strings"
	"testing"
)

// U+0096 ist der Windows-Gedankenstrich, als Latin-1 gelesen. Er gilt als «–», auch in Firma und Ort.
func TestLinkParserGedankenstrichSteuerzeichen(t *testing.T) {
	for titel, want := range map[string][2]int{
		"Senior Mobile Entwickler (a) (80\u0096100 %)":   {80, 100},
		"Senior Mobile Entwickler (a) (80\u0096100%)":    {80, 100},
		"Senior Mobile Entwickler (a) (80 \u0096 100 %)": {80, 100},
	} {
		sollTitel := strings.ReplaceAll(titel, "\u0096", "–")
		html := alertHTML([]alertStelle{{"a0000003-0000-4000-8000-000000000003", titel, "Beispiel\u0096Technik AG, Bülach\u0096Nord"}})
		text := alertText([]alertStelle{{"a0000003-0000-4000-8000-000000000003", titel, "Beispiel Technik AG, Bülach"}})
		for wo, m := range map[string]Mail{"HTML": {HTML: html}, "Text": {Text: text}} {
			got := (LinkParser{}).Lesen(m)
			if len(got) != 1 {
				t.Fatalf("%s %q: %d Stellen", wo, titel, len(got))
			}
			s := got[0]
			if s.Titel != sollTitel || s.PensumMin != want[0] || s.PensumMax != want[1] {
				t.Errorf("%s %q: %q %d–%d, erwartet %q %v", wo, titel, s.Titel, s.PensumMin, s.PensumMax, sollTitel, want)
			}
			if wo == "HTML" && (s.Firma != "Beispiel–Technik AG" || s.Ort != "Bülach–Nord") {
				t.Errorf("Firma/Ort: %q, %q", s.Firma, s.Ort)
			}
		}
	}
}
