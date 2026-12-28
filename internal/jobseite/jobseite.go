// Paket jobseite unterscheidet eine ausgeschriebene Stelle von Seiten, die keine sind: Einstieg der
// Karriereseite, Navigation, Sammelseiten, Initiativbewerbung. Der Crawler und der Vorfilter fragen
// dieselben Regeln, damit «was ist eine Stelle» nur hier entschieden wird. Nur Textvergleiche.
package jobseite

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// GrundKeineStelle steht beim Vorfilter-Ergebnis «aus».
const GrundKeineStelle = "Keine ausgeschriebene Stelle"

var (
	initiativWort = regexp.MustCompile(`(?i)initiativ[- ]?bewerb|initiativ[- ]?application|spontan[- ]?bewerb|blindbewerb|(?:spontaneous|speculative|unsolicited|open|initiative) application|candidature spontan`)
	// initiativTitel: der Titel fängt damit an oder besteht aus einer Aufforderung dazu.
	initiativTitel = regexp.MustCompile(`(?i)^(?:zur |zum |deine |ihre |jetzt |online[- ]?)*(?:initiativ|spontan|blindbewerb|(?:spontaneous|speculative|unsolicited|open|initiative) application|candidature spontan)`)
	initiativPfad  = regexp.MustCompile(`(?i)initiative-?application|initiativ-?bewerbung|spontan-?bewerbung`)

	// navigation: Titel, die nie eine Stelle nennen, egal was sonst darin steht.
	navigation = regexp.MustCompile(`(?i)^/|^(?:so (?:sind wir|profitierst|arbeiten wir|bewirbst|funktioniert|machst)|(?:details|stellen?|jobs?) (?:anzeigen|ansehen)$|(?:alle|all|offene|aktuelle|neue|weitere|unsere|our|open|current) (?:jobs?|stellen|stellenangebote|jobangebote|vakanzen|bewerbungstipps|positions|vacancies)\b` +
		`|(?:search|explore|view|see|look for|find|browse) .*\bjobs?\b|job offers?$|schnellbewerbung$|online[- ]?bewerbungsformular$|stellenangebote? (?:bei|der|des)\b|karrieremöglichkeiten$|karriere[- ]podcast|nutzungsbestimmung|einverständniserklärung|(?:unser |der )?bewerbungsprozess|deine ansprechperson)`)
	// jobseitenTitel gelten nur ohne Berufsbezeichnung im Titel.
	jobseitenTitel = regexp.MustCompile(`(?i)\bteil (?:unseres|des|eines|vom|von unserem) .*\bteams?\b|\b(?:komm|join|bereichere|verstärke) .*\bteam\b|\bjoin us\b|\b(?:jobs?|karriere|careers?|stellen)\s*(?:&|\+|und|and|\|)|(?:&|\+|und|and|\|)\s*(?:jobs?|karriere|careers?|stellen)\b` +
		`|^(?:jobs?|karriere|careers?|stellen)\b(?:\s*$|\s*[:|–-]|\s+(?:für|bei|in|im|der|des|weltweit|for|at)\b)|\bkarriere bei\b|\bentdecken? .*\bjobs?\b|\bauswahl an .*\bjobs?\b|^arbeiten (?:bei|in|im)\b|\bals arbeitgeber(?:in)?\b|^(?:berufseinstieg|einstiegsmöglichkeiten)\b|\bkarrierechancen\b|^was wir bieten|^jetzt bewerben\b`)

	berufszusatz = regexp.MustCompile(`(?i)\b[mwfda]\s*/\s*[mwfdxa]\b|\(\s*a\s*\)|\b\d{1,3}\s*%`)

	// keineOffene: Sätze, die sagen, dass gerade nichts ausgeschrieben ist.
	keineOffene = regexp.MustCompile(`(?i)\bkeine?\s+(?:(?:aktuell\w*|offen\w*|frei\w*|passend\w*|konkret\w*|weiter\w*|ausgeschrieben\w*|vakant\w*|unbesetzt\w*|zu besetzend\w*|entsprechend\w*)\s+)+(?:stellen?|stellenangebote?|stelleninserate?|vakanz(?:en)?|jobs?|positionen|position|ausschreibung(?:en)?)\b` +
		`|\b(?:derzeit|zurzeit|zur zeit|momentan|aktuell|gegenwärtig|im moment|im augenblick|leider)\b[^.!?\n]{0,50}?\bkeine?\s+(?:\p{L}+\s+)?(?:stellen?|stellenangebote?|stelleninserate?|vakanz(?:en)?|jobs?|positionen|ausschreibung(?:en)?)\b` +
		`|\bkeine?\s+(?:stellen?|vakanz(?:en)?|jobs?|positionen)\s+(?:\p{L}+\s+)?(?:ausgeschrieben|offen|frei|zu besetzen|zu vergeben|verfügbar|vakant)\b` +
		`|\balle\s+(?:unsere\s+)?stellen\s+(?:sind\s+)?(?:derzeit\s+|zurzeit\s+|aktuell\s+|momentan\s+)?besetzt\b` +
		`|\b(?:no|not any|any)\s+(?:(?:open|current|available|vacant|suitable|job)\s+)+(?:vacanc(?:y|ies)|positions?|openings?|jobs?|roles?)\b` +
		`|\bno\s+(?:vacancies|openings|jobs|positions)\s+(?:\w+\s+){0,3}(?:available|open|moment|time)\b` +
		`|\b(?:currently|at the moment|at present)\b[^.!?\n]{0,40}?\bno\s+(?:\w+\s+)?(?:vacancies|positions|openings|jobs|roles)\b` +
		`|\b(?:aucun|pas de)\s+(?:poste|offre)|\bnessuna\s+(?:posizione|offerta)`)

	aufgabenKopf     = regexp.MustCompile(`(?i)^(?:(?:ihre|deine|dein|ihr|unsere|your|die|das|key|main|hauptsächliche)\s+)*(?:aufgaben|aufgabengebiet|aufgabenbereich|tätigkeiten|verantwortung|herausforderung|stellenbeschrieb|einsatzbeschreibung|responsibilities|tasks|role|about the role|the role|what you(?:'|’)?ll do|what you will do|das erwartet (?:dich|sie)|das machst du|das bewegst du|was (?:dich|sie) erwartet|darum geht(?:'|’)?s)(?:\s+(?:&|und|and)\s+\p{L}+)?\s*[:?]?$`)
	anforderungsKopf = regexp.MustCompile(`(?i)^(?:(?:ihre|deine|dein|ihr|unsere|your|die|das)\s+)*(?:anforderungen|anforderungsprofil|profil|qualifikation(?:en)?|voraussetzungen|requirements|qualifications|skills|about you|who you are|what you bring|what we(?:'|’)?re looking for|das bringst du mit|das bringen sie mit|du bringst mit|sie bringen mit|was du mitbringst|was sie mitbringen|wir erwarten|das zeichnet (?:dich|sie) aus)(?:\s+(?:&|und|and)\s+\p{L}+)?\s*[:?]?$`)

	entwicklerBereich = regexp.MustCompile(`(?i)software|informatik|programmier|\bdeveloper|\bfront-?end\b|\bback-?end\b|\bfull-?stack\b|\bdevops\b|\bcloud\b|\bsystem(?:s)? engineer|\b(?:web|app|applikations|anwendungs)-?entwickl|\bIT[- ](?:jobs?|karriere|team|spezialist)`)
	mailAdresse       = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// berufswoerter: Wortteile, an denen man eine Berufsbezeichnung erkennt. Nur eine Hilfe gegen falsche
// Treffer bei jobseitenTitel; eine Bezeichnung, die hier fehlt, macht einen Titel noch nicht zur Jobseite.
var berufswoerter = strings.Fields(`entwickler engineer ingenieur developer manager leiter leitung berater consultant architekt architect
	administrator techniker spezialist specialist analyst assistent assistant mitarbeiter mitarbeitende sachbearbeiter fachfrau fachmann fachperson
	informatiker programmierer supporter tester designer scientist monteur mechaniker verkäufer lehrer dozent arzt ärztin pfleg
	praktikum praktikant lernende lehrstelle koordinator controller buchhalter chauffeur koch köchin betreuer therapeut officer expert partner director owner`)

func hatBeruf(titel string) bool {
	if berufszusatz.MatchString(titel) {
		return true
	}
	t := strings.ToLower(titel)
	for _, w := range berufswoerter {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// sauber entfernt unsichtbare Zeichen (Wort-Joiner u. ä.), die manche Seiten in Namen streuen.
func sauber(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s))
}

// WegweiserTitel: der Titel gehört zu einer Jobseite, einem Menüpunkt oder einer Initiativbewerbung.
func WegweiserTitel(titel string) bool {
	t := sauber(titel)
	return navigation.MatchString(t) || initiativTitel.MatchString(t) || (jobseitenTitel.MatchString(t) && !hatBeruf(t))
}

// IstInitiativ: Titel oder Adresse führen zu einer Initiativbewerbung statt zu einer Stelle.
func IstInitiativ(titel, adresse string) bool {
	return initiativTitel.MatchString(sauber(titel)) || initiativPfad.MatchString(adresse)
}

// EigenerInhalt: der Text hat je einen Abschnitt mit Aufgaben und mit Anforderungen, wie ein Inserat.
func EigenerInhalt(text string) bool {
	aufgaben, anforderungen := false, false
	for _, z := range strings.Split(text, "\n") {
		if z = strings.TrimSpace(z); utf8.RuneCountInString(z) > 60 {
			continue
		}
		aufgaben = aufgaben || aufgabenKopf.MatchString(z)
		anforderungen = anforderungen || anforderungsKopf.MatchString(z)
	}
	return aufgaben && anforderungen
}

// SagtKeineOffene: irgendwo im Text steht, dass gerade keine Stelle offen ist.
func SagtKeineOffene(text string) bool { return keineOffene.MatchString(text) }

// KeineStelle entscheidet über einen Eintrag aus Titel und Text (leer = unbekannt). Der Titel allein
// genügt nicht: hat der Text eigene Aufgaben und Anforderungen, bleibt es eine Stelle, ausser die
// Seite sagt selbst, dass nichts offen ist. Eine Initiativbewerbung ist nie eine Stelle.
func KeineStelle(titel, text string) bool {
	if initiativTitel.MatchString(sauber(titel)) {
		return true
	}
	inhalt := EigenerInhalt(text)
	if WegweiserTitel(titel) {
		return !inhalt || SagtKeineOffene(text)
	}
	return strings.TrimSpace(text) != "" && !inhalt && !hatBeruf(titel) && SagtKeineOffene(text)
}

// Offen: die Seite lädt zu Initiativbewerbungen ein. Ein Satz, der sie ablehnt, zählt nicht.
func Offen(text string) bool {
	for _, z := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '.' || r == '!' }) {
		if initiativWort.MatchString(z) && !initiativNein.MatchString(z) {
			return true
		}
	}
	return false
}

var initiativNein = regexp.MustCompile(`(?i)\bkeine\b|\bnicht\b|\bverzicht|\bno\b|\bnot\b`)

// NenntEntwickler: der Text nennt Bereiche wie Software, Frontend oder DevOps.
func NenntEntwickler(text string) bool { return entwicklerBereich.MatchString(text) }

// Mail ist die Adresse, die in der Nähe der Initiativbewerbung steht; leer, wenn dort keine steht.
func Mail(text string) string {
	zeilen := strings.Split(text, "\n")
	for i, z := range zeilen {
		if !initiativWort.MatchString(z) {
			continue
		}
		for _, n := range zeilen[i:min(i+4, len(zeilen))] {
			if m := mailAdresse.FindString(n); m != "" {
				return m
			}
		}
	}
	return ""
}
