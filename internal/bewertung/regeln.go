package bewertung

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// festeRegeln hängt Stellwerk an jeden System-Prompt an, auch an den aus einer eigenen Datei: sie gehören
// zu den Prüfungen in diesem Code und dürfen mit einer älteren Prompt-Datei nicht fehlen.
const festeRegeln = `

Diese Regeln gehen allen anderen vor:
- Das Pensum ist bereits geprüft, das Ergebnis steht im Datenblock <pensum>. Rechne es nicht nach. Eine Spanne wie 60–100 % passt, sobald ihr oberes Ende reicht.
- Steht dort «Pensum passt», ist das Pensum kein Mangel: kein Abzug, kein muss_fehlt, und im Feld fehlt erwähnst du es nicht.
- Steht dort «Pensum unbekannt», ziehst du nichts ab und schreibst nichts zum Pensum.
- Verlangt das Inserat einen Abschluss «oder gleichwertige Erfahrung» (auch «vergleichbare Praxis» oder ähnlich), ist ein fehlender Abschluss keine fehlende Muss-Anforderung: setze muss_fehlt deswegen nicht auf true.`

// nachfrage geht beim zweiten Versuch mit: bei Temperatur 0 käme auf dieselbe Frage dieselbe Antwort.
const nachfrage = "\n\nDeine letzte Antwort wurde verworfen, weil sie das Pensum bemängelt oder etwas dazu behauptet. Im Datenblock <pensum> steht das geprüfte Ergebnis. Bewerte neu, ohne Abzug für das Pensum, und erwähne es nicht."

// errPensum: die Antwort widerspricht der Pensum-Prüfung. Das Modell selbst arbeitet, darum zählt
// der Fehler nicht zu den unbrauchbaren Antworten in Folge, die den Durchlauf beenden.
var errPensum = fmt.Errorf("%w: Pensum als Mangel genannt", ErrUnbrauchbar)

type pensumErgebnis int

const (
	pensumUnbekannt pensumErgebnis = iota
	pensumPasst
	pensumZuTief
)

// pensumPruefen vergleicht das Maximum der Stelle mit dem Mindestpensum. Der Text geht ans Modell. Das
// Mindestpensum steht nur bei «zu tief» darin: sonst löste jede Änderung daran eine Neubewertung aus.
func pensumPruefen(minPensum int, j model.Job) (pensumErgebnis, string) {
	switch {
	case j.PensumMax <= 0:
		return pensumUnbekannt, "Pensum unbekannt"
	case vorfilter.PensumZuTief(minPensum, j):
		return pensumZuTief, fmt.Sprintf("Pensum zu tief: höchstens %d %%, gesucht sind mindestens %d %%", j.PensumMax, minPensum)
	}
	return pensumPasst, "Pensum passt"
}

var (
	teilsatz     = regexp.MustCompile(`[.,;:!?\n]+`)
	aufzaehlung  = regexp.MustCompile(`[.,;!?\n]+|\s(?:und|sowie|oder|aber)\s`)
	pensumWort   = regexp.MustCompile(`pensum|stellenprozent|(?:beschäftigungs|anstellungs|arbeits)grad|\b(?:teilzeit|vollzeit)\b`)
	pensumGut    = regexp.MustCompile(`passt|passend|erfüllt|reicht|in ordnung|geeignet`)
	pensumKein   = regexp.MustCompile(`kein(?:en)? (?:mangel|problem|abzug|hindernis)`)
	pensumNicht  = regexp.MustCompile(`nicht|\bnur\b|kaum|teilweise|bedingt|unklar|unpassend|unerfüllt|möglicherweise|vielleicht|\bzu (?:tief|niedrig|klein|gering|hoch)|\bunter\b`)
	abschlussTxt = `(?:abschluss|abgeschlossen|ausbildung|studium|hochschul|bachelor|master|diplom|\bfh\b|\bhf\b|\befz\b|\beth\b|degree)`
	abschluss    = regexp.MustCompile(abschlussTxt)
	// shortcut: der Abschluss und «oder gleichwertige Erfahrung» müssen im selben Satz stehen; andere
	// Formulierungen deckt nur die Regel im Prompt ab. Erweitern, wenn sie in Inseraten auffallen.
	statt = regexp.MustCompile(abschlussTxt + `[^.\n]{0,120}\b(?:oder|bzw\.?|or)\s+(?:(?:eine?|über|an)\s+)?(?:gleichwertig|vergleichbar|äquivalent|entsprechend|equivalent|comparable)\p{L}*\s+(?:\p{L}+\s+){0,3}\p{L}*(?:erfahrung|praxis|experience)`)
)

// pensumErwaehnt sagt, ob ein Teilsatz vom Pensum handelt: ein Wort dafür oder genau die Spanne der Stelle.
func (e eingabe) pensumErwaehnt(s string) bool {
	return pensumWort.MatchString(s) || (e.spanne != nil && e.spanne.MatchString(s))
}

// pensumWiderspruch sagt, ob die Antwort der Pensum-Prüfung widerspricht. Passt das Pensum, darf es nicht als
// Mangel dastehen; ist es unbekannt, darf nichts dazu dastehen. Ist es zu tief, darf das Modell es nennen.
// shortcut: Textvergleich je Teilsatz. Im Zweifel gilt eine Erwähnung in «fehlt» als Mangel, das kostet nur einen
// zweiten Versuch. Ein Abzug, den das Modell nicht begründet, bleibt unerkannt.
func (e eingabe) pensumWiderspruch(a Antwort) bool {
	if e.pensumErg == pensumZuTief {
		return false
	}
	for i, feld := range []string{a.Passt, a.Fehlt} {
		for _, s := range teilsatz.Split(strings.ToLower(feld), -1) {
			if !e.pensumErwaehnt(s) {
				continue
			}
			if e.pensumErg == pensumUnbekannt {
				return true
			}
			gut := pensumKein.MatchString(s) || (pensumGut.MatchString(s) && !pensumNicht.MatchString(s))
			inFehlt := i == 1
			if !gut && (inFehlt || pensumNicht.MatchString(s)) {
				return true
			}
		}
	}
	return false
}

// nurAbschlussFehlt sagt, ob «fehlt» nichts anderes nennt als einen Abschluss.
func nurAbschlussFehlt(fehlt string) bool {
	gefunden := false
	for _, s := range aufzaehlung.Split(strings.ToLower(fehlt), -1) {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if !abschluss.MatchString(s) {
			return false
		}
		gefunden = true
	}
	return gefunden
}

// lesen prüft die Antwort des Modells auf diese Eingabe: Form, Pensum und die Muss-Anforderung «Abschluss».
// Genügt laut Inserat auch gleichwertige Erfahrung und nennt «fehlt» nur den Abschluss, fehlt keine
// Muss-Anforderung; die Obergrenze gilt dann nicht.
func (e eingabe) lesen(roh string) (Antwort, error) {
	a, err := antwortLesen(roh)
	if err != nil {
		return a, err
	}
	if e.pensumWiderspruch(a) {
		return Antwort{}, errPensum
	}
	if a.MussFehlt && e.erfahrungGenuegt && nurAbschlussFehlt(a.Fehlt) {
		a.MussFehlt = false
	}
	return a, nil
}
