package model

import (
	"regexp"
	"strconv"
	"strings"
)

// pensumTitel: eine Prozentangabe im Titel wie «80%-100%», «(80–100 %)», «- 100%» oder «80 bis 100 %».
var pensumTitel = regexp.MustCompile(`\b(\d{2,3})(?:\s*%)?\s*(?:(?:-|–|—|bis)\s*(\d{2,3})\s*%|%)`)

// GedankenstrichRepariert ersetzt das Steuerzeichen U+0096 durch «–». So kommt der Windows-Gedankenstrich
// an, wenn Windows-1252-Text als Latin-1 gelesen wurde. Andere Steuerzeichen bleiben unberührt.
func GedankenstrichRepariert(s string) string {
	return strings.ReplaceAll(s, "\u0096", "–")
}

// PensumImTitel liest das Pensum aus dem Titel, wenn dort genau eine Angabe steht. Sonst 0, 0.
func PensumImTitel(titel string) (min, max int) {
	return PensumAusTreffern(pensumTitel.FindAllStringSubmatch(titel, -1))
}

// PensumAusTreffern wertet Treffer einer Regex mit zwei Gruppen (von, bis) aus: genau ein Treffer,
// 10 bis 100 Prozent, von nicht über bis. Sonst 0, 0.
func PensumAusTreffern(treffer [][]string) (min, max int) {
	if len(treffer) != 1 {
		return 0, 0
	}
	min, _ = strconv.Atoi(treffer[0][1])
	max = min
	if treffer[0][2] != "" {
		max, _ = strconv.Atoi(treffer[0][2])
	}
	if min < 10 || max > 100 || min > max {
		return 0, 0
	}
	return min, max
}
