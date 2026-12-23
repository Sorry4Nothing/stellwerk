// Paket vorfilter sortiert nur klar Unpassendes aus und nennt immer den Grund.
// Unbekanntes (leerer Ort, Pensum 0) wird nie aussortiert: im Zweifel ok.
// Kein Sprachmodell, kein Netzwerk: nur einfache Textvergleiche.
package vorfilter

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Neu gibt die Prüffunktion zurück, die die API bei jeder neuen Stelle aufruft.
// Ergebnis ist model.VorfilterOK oder model.VorfilterAus, dazu der Grund.
func Neu(c config.Vorfilter) func(model.Job) (ergebnis, grund string) {
	return func(j model.Job) (string, string) { return Pruefen(c, j) }
}

// Pruefen wendet die Regeln der Reihe nach an; der erste Treffer gewinnt.
func Pruefen(c config.Vorfilter, j model.Job) (ergebnis, grund string) {
	if j.Abgelaufen {
		return model.VorfilterAus, "Inserat abgelaufen"
	}

	for _, w := range bereinigt(c.KoTitel) {
		if ganzesWort(j.Titel, w) {
			return model.VorfilterAus, fmt.Sprintf("Titel enthält «%s»", w)
		}
	}

	// Nur das Maximum zählt: «60–100 %» ist okay. Unbekannt (0) bleibt drin.
	if j.PensumMax > 0 && j.PensumMax < c.MinPensum {
		return model.VorfilterAus, fmt.Sprintf("Pensum %d %% liegt unter %d %%", j.PensumMax, c.MinPensum)
	}

	// Ein Treffer genügt, daher auch bei «Musterstadt, Beispieldorf» korrekt.
	regionen := bereinigt(c.Regionen)
	if ort := strings.TrimSpace(j.Ort); len(regionen) > 0 && ort != "" {
		if !enthaeltEines(ort, regionen) {
			return model.VorfilterAus, fmt.Sprintf("Ort «%s» liegt ausserhalb der Region", ort)
		}
	}

	// Ohne Inserat-Text (z. B. Stelle aus einer Job-Mail) sagt der Titel allein zu wenig:
	// «Kein Stichwort» gilt erst, wenn es etwas zu durchsuchen gibt. K.-o.-Wörter im Titel gelten oben weiter.
	stichworte := bereinigt(c.Stichworte)
	if len(stichworte) > 0 && strings.TrimSpace(j.Text) != "" && !enthaeltEines(j.Titel+"\n"+j.Text, stichworte) {
		return model.VorfilterAus, "Kein Stichwort aus dem Suchprofil im Inserat"
	}

	return model.VorfilterOK, ""
}

// bereinigt wirft leere Einträge weg: ein leerer String würde sonst überall
// «enthalten» sein und alles treffen.
func bereinigt(liste []string) []string {
	var aus []string
	for _, s := range liste {
		if s = strings.TrimSpace(s); s != "" {
			aus = append(aus, s)
		}
	}
	return aus
}

// enthaeltEines prüft ohne Gross-/Kleinschreibung, ob ein Eintrag als Teilwort vorkommt.
func enthaeltEines(text string, eintraege []string) bool {
	text = strings.ToLower(text)
	for _, e := range eintraege {
		if strings.Contains(text, strings.ToLower(e)) {
			return true
		}
	}
	return false
}

// ganzesWort sucht wort im text ohne Gross-/Kleinschreibung, aber nur als
// ganzes Wort: «Senior» trifft «Senior Engineer», nicht «Seniorenbetreuer».
// strings.ToLower und unicode.IsLetter kennen Umlaute (Unicode, nicht nur ASCII).
// shortcut: «Leiterin» trifft «Leiter» nicht, dann beide in ko_titel eintragen.
func ganzesWort(text, wort string) bool {
	text, wort = strings.ToLower(text), strings.ToLower(wort)
	for ab := 0; ab < len(text); {
		i := strings.Index(text[ab:], wort)
		if i < 0 {
			return false
		}
		start := ab + i
		ende := start + len(wort)
		if !buchstabeVor(text, start) && !buchstabeNach(text, ende) {
			return true
		}
		ab = start + 1
		// An den nächsten Rune-Anfang springen, damit wir nie mitten in einem Zeichen starten.
		for ab < len(text) && !runeStart(text[ab]) {
			ab++
		}
	}
	return false
}

func runeStart(b byte) bool { return b&0xC0 != 0x80 }

func istWortZeichen(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func buchstabeVor(s string, pos int) bool {
	r, n := utf8.DecodeLastRuneInString(s[:pos])
	return n > 0 && istWortZeichen(r)
}

func buchstabeNach(s string, pos int) bool {
	for _, r := range s[pos:] {
		return istWortZeichen(r)
	}
	return false
}

// Arten der Gründe, nach denen das Dashboard gruppiert. Der Grundtext enthält Wörter aus dem
// Profil und Ortsnamen und taugt nicht als Schlüssel.
const (
	ArtAbgelaufen = "abgelaufen"
	ArtTitel      = "titel"
	ArtPensum     = "pensum"
	ArtOrt        = "ort"
	ArtStichwort  = "stichwort"
	ArtAndere     = "andere"
)

// Art ordnet den Grundtext von Pruefen einer Art zu; alles Unbekannte (auch ein leerer Grund) ist «andere».
func Art(grund string) string {
	switch {
	case grund == "Inserat abgelaufen":
		return ArtAbgelaufen
	case strings.HasPrefix(grund, "Titel enthält"):
		return ArtTitel
	case strings.HasPrefix(grund, "Pensum "):
		return ArtPensum
	case strings.HasPrefix(grund, "Ort «"):
		return ArtOrt
	case strings.HasPrefix(grund, "Kein Stichwort"):
		return ArtStichwort
	}
	return ArtAndere
}
