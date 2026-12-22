package firmen

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Gemeinsames für HTML und PDF: was ein Titel sein darf und welche Angaben
// wir aus dem Text übernehmen. Übernommen wird nur, was ausdrücklich dasteht
// (Beschriftung wie «Ort:»), nie etwas aus dem Zusammenhang.

const maxText = 50000

// generisch sind Linktexte und Überschriften, die keine Stelle benennen.
var generisch = map[string]bool{
	"mehr erfahren": true, "mehr": true, "weiterlesen": true, "mehr lesen": true, "details": true,
	"detail": true, "zur stelle": true, "stelle ansehen": true, "ansehen": true, "anzeigen": true,
	"jetzt bewerben": true, "bewerben": true, "online bewerben": true, "bewerbung": true,
	"apply": true, "apply now": true, "read more": true, "more": true, "learn more": true,
	"weiter": true, "zurück": true, "zur übersicht": true, "übersicht": true, "alle stellen": true,
	"alle jobs": true, "offene stellen": true, "stellenangebote": true, "stellen": true,
	"karriere": true, "jobs": true, "job": true, "career": true, "careers": true,
	"initiativbewerbung": true, "kontakt": true, "impressum": true, "datenschutz": true,
	"agb": true, "home": true, "startseite": true, "login": true, "anmelden": true, "teilen": true,
	"drucken": true, "mehr infos": true, "mehr informationen": true, "hier klicken": true, "hier": true,
	"stellenbeschrieb": true, "stellenbeschreibung": true, "pdf": true, "download": true,
	"zum stellenbeschrieb": true, "zur ausschreibung": true, "ausschreibung": true,
}

// markerStelle: Zusätze, die nur bei einer Stellenbezeichnung stehen
// ("(m/w/d)", "80-100%").
var markerStelle = regexp.MustCompile(`(?i)\b[mwfd]\s*/\s*[mwfd](?:\s*/\s*[dxmw*])?\b|\b\d{1,3}\s*(?:[-–]\s*\d{1,3}\s*)?%`)

func normalTitel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, " \t.:;!?»«›‹>→–-…|·")
	return strings.Join(strings.Fields(s), " ")
}

// plausibelerTitel: so kurz und so gebaut, dass es eine Stellenbezeichnung sein
// kann, und kein Wegweiser wie «Mehr erfahren».
func plausibelerTitel(t string) bool {
	n := utf8.RuneCountInString(t)
	if n < 3 || n > 120 || len(strings.Fields(t)) > 14 {
		return false
	}
	buchstaben := 0
	for _, r := range t {
		if unicode.IsLetter(r) {
			buchstaben++
		}
	}
	if buchstaben < 3 || generisch[normalTitel(t)] {
		return false
	}
	return !strings.Contains(t, "@") && !strings.Contains(t, "://")
}

// abschnittWort: kurze Zeilen, die einen Abschnitt eines Stelleninserats
// einleiten. Eine Seite gilt als Inserat, wenn mindestens zwei verschiedene
// vorkommen.
var abschnittWort = regexp.MustCompile(`(?i)^(?:ihre |deine |dein |ihr |unsere |your |die |das |was )?(aufgaben|aufgabengebiet|tätigkeiten|anforderungen|profil|qualifikationen?|wir bieten|angebot|bewerbung|requirements|responsibilities|tasks|we offer|what we offer|das bringst du mit|das bringen sie mit|du bringst mit|sie bringen mit|was du mitbringst|was sie mitbringen|wir erwarten|stellenbeschrieb)\b[^\n]{0,30}$`)

func abschnitte(zeilen []string) int {
	gesehen := map[string]bool{}
	for _, z := range zeilen {
		if len(z) > 50 {
			continue
		}
		if m := abschnittWort.FindStringSubmatch(z); m != nil {
			gesehen[strings.ToLower(m[1])] = true
		}
	}
	return len(gesehen)
}

var (
	ortBeschriftung    = regexp.MustCompile(`(?i)^(?:arbeitsort|standort|einsatzort|ort|location|place of work)\s*(?::\s*(.*))?$`)
	pensumBeschriftung = regexp.MustCompile(`(?i)^(?:pensum|beschäftigungsgrad|arbeitspensum|arbeitsumfang|workload)\s*(?::\s*(.*))?$`)
	kontaktBeschrif    = regexp.MustCompile(`(?i)^(?:kontakt|kontaktperson|ansprechperson|ansprechpartner(?:in)?|auskunft|auskünfte|contact|bewerbung(?:en)?(?: an)?)\b\s*:?(.*)$`)
	mailAdresse        = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// beschriftung sucht eine Zeile «Ort: Musterstadt» oder eine Zeile «Ort» mit
// dem Wert in der nächsten Zeile. Leer, wenn es nichts Eindeutiges gibt.
func beschriftung(zeilen []string, re *regexp.Regexp) string {
	for i, z := range zeilen {
		m := re.FindStringSubmatch(z)
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[1])
		if v == "" && !strings.Contains(z, ":") && i+1 < len(zeilen) {
			v = zeilen[i+1]
			if strings.Contains(v, ":") {
				continue // die nächste Zeile ist selbst eine Beschriftung
			}
		}
		if v != "" && len(v) <= 80 {
			return v
		}
	}
	return ""
}

// kontaktAus: die E-Mail-Adresse, die in oder direkt unter einer Zeile mit
// «Kontakt», «Auskunft» o. ä. steht.
func kontaktAus(zeilen []string) string {
	for i, z := range zeilen {
		if len(z) > 120 || !kontaktBeschrif.MatchString(z) {
			continue
		}
		if a := mailAdresse.FindString(z); a != "" {
			return a
		}
		if i+1 < len(zeilen) {
			if a := mailAdresse.FindString(zeilen[i+1]); a != "" {
				return a
			}
		}
	}
	return ""
}

// stelleAusZeilen baut die Stelle. Firma ist der Name der Quelle (die Seite
// gehört ihr), alles andere kommt nur aus dem Text.
func stelleAusZeilen(titel, adresse string, zeilen []string, q model.Quelle) model.NeueStelle {
	min, max := pensum([]string{titel, beschriftung(zeilen, pensumBeschriftung)})
	return model.NeueStelle{
		Titel:     kuerzen(titel, 300),
		Firma:     q.Name,
		Ort:       kuerzen(beschriftung(zeilen, ortBeschriftung), 200),
		PensumMin: min,
		PensumMax: max,
		Text:      kuerzen(strings.Join(zeilen, "\n"), maxText),
		Kontakt:   kuerzen(kontaktAus(zeilen), 400),
		URL:       adresse,
		QuelleID:  q.ID,
	}
}

// Satz, der sagt, dass es gerade nichts gibt. Eine solche Seite ergibt nie eine Stelle.
var keineStellen = regexp.MustCompile(`(?i)\bkeine\s+(?:aktuellen?\s+|offenen?\s+|freien?\s+|zu\s+besetzenden\s+)+(?:stellen|stellenangebote|vakanzen|jobs|ausschreibungen)` +
	`|\b(?:derzeit|zurzeit|momentan|aktuell|im moment|leider)\s+(?:haben wir\s+|gibt es\s+|sind\s+)?keine\s+(?:\w+\s+)?(?:stellen|stellenangebote|vakanzen|jobs|ausschreibungen)` +
	`|\bno\s+(?:open|current|available)\s+(?:vacancies|positions|openings|jobs)` +
	`|\b(?:aucun|pas de)\s+(?:poste|offre)|\bnessuna\s+(?:posizione|offerta)`)
