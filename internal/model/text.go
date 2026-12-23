package model

import (
	"strings"
	"unicode/utf8"
)

// Herkunft eines Inserat-Textes (Job.TextRang). Höher gilt mehr: der Originaltext ist die Quelle der Wahrheit.
const (
	TextRangZusammenfassung = 1 // Zusammenfassung oder von aussen eingetragen (API, Import, von Hand)
	TextRangPortal          = 2 // Text aus Portal, Job-Mail oder Adzuna
	TextRangFirmenseite     = 3 // Originaltext von der Firmenseite, vom Crawler gelesen
)

// TextRangAusArt ist der Rang eines Textes, den eine Quelle dieser Art liefert.
func TextRangAusArt(art string) int {
	switch art {
	case ArtFirma:
		return TextRangFirmenseite
	case ArtPortal, ArtMail, ArtAdzuna:
		return TextRangPortal
	}
	return TextRangZusammenfassung
}

// gleichRangMinAnteil: Ein Text gleichen Rangs, der kürzer als dieser Anteil des vorhandenen ist,
// gilt als klar unvollständig.
const gleichRangMinAnteil = 0.4

// TextErsetzt sagt, ob ein neuer Text (neuText, Rang neuRang) den vorhandenen (altText, altRang) ersetzt.
//   - Ein leerer neuer Text ersetzt nie etwas; ein leerer vorhandener weicht jedem nicht leeren.
//   - Klar unvollständig ist ein Text, der nach Abschneiden von Leerraum auf «…» oder «...» endet,
//     oder bei gleichem Rang weniger als 40 % so lang ist wie der vorhandene. Er ersetzt nie.
//   - Höherer Rang ersetzt, tieferer nie, bei gleichem Rang gilt der neuere (der, der jetzt kommt).
func TextErsetzt(altText string, altRang int, neuText string, neuRang int) bool {
	neu := strings.TrimSpace(neuText)
	if neu == "" {
		return false
	}
	if strings.TrimSpace(altText) == "" {
		return true
	}
	if strings.HasSuffix(neu, "…") || strings.HasSuffix(neu, "...") {
		return false
	}
	switch {
	case neuRang > altRang:
		return true
	case neuRang < altRang:
		return false
	}
	alt := strings.TrimSpace(altText)
	return float64(utf8.RuneCountInString(neu)) >= gleichRangMinAnteil*float64(utf8.RuneCountInString(alt))
}
