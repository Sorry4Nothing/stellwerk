package entdecken

import (
	"strings"
	"unicode"
)

// itTags sind OpenStreetMap-Tags, die eine IT-Firma auszeichnen (taginfo: office=it
// und office=telecommunication sind je über 20 000-mal gesetzt).
var itTags = [][2]string{{"office", "it"}, {"office", "telecommunication"}, {"craft", "electronics"}}

// itWoerter zählen im Namen nur als ganze Wörter, in Kleinschreibung. «it»
// verlangt zusätzlich Grossbuchstaben (sonst trifft es das englische «it»).
// Wörter in Zusammensetzungen («Gebäudetechnik», «Zahntechnik») zählen nie.
var itWoerter = map[string]bool{
	"software": true, "informatik": true, "ict": true, "digital": true, "data": true,
	"cloud": true, "systems": true, "tech": true, "technologies": true, "netzwerk": true,
	"network": true, "computer": true, "cyber": true, "hosting": true,
}

// istITFirma ist die eine Regel für «IT-Firma»: passende OSM-Tags oder ein
// klares Wort im Namen. IT-Firmen werden zuerst geprüft.
func istITFirma(tags map[string]string, name string) bool {
	for _, t := range itTags {
		if tags[t[0]] == t[1] {
			return true
		}
	}
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if w == "IT" || itWoerter[strings.ToLower(w)] {
			return true
		}
	}
	return false
}
