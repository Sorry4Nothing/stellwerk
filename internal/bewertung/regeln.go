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

// pensumPruefen vergleicht das Maximum der Stelle mit dem Mindestpensum. Der Text geht ans Modell; in den
// Fingerabdruck geht nur das Ergebnis, sonst löste jede Änderung am Mindestpensum eine Neubewertung aus.
func pensumPruefen(minPensum int, j model.Job) (pensumErgebnis, string) {
	switch {
	case j.PensumMax <= 0:
		return pensumUnbekannt, "Pensum unbekannt"
	case vorfilter.PensumZuTief(minPensum, j):
		return pensumZuTief, fmt.Sprintf("Pensum zu tief: höchstens %d %%, gesucht sind mindestens %d %%", j.PensumMax, minPensum)
	}
	return pensumPasst, "Pensum passt"
}

// Pensum in der Antwort. Im Zweifel gilt die Antwort: jede verworfene kostet eine Anfrage und einen späteren Versuch.
var (
	teilsatz    = regexp.MustCompile(`[.,;!?\n]+|\sund\s`)
	pensumPaar  = regexp.MustCompile(`pensum und (?:d\p{L}+ )?\p{L}+ (passen|stimmen|reichen|sind)`) // «Pensum und Ort passen»
	pensumWort  = regexp.MustCompile(`pensum|stellenprozent|(?:beschäftigungs|anstellungs|arbeits)grad|\b(?:teilzeit|vollzeit)\b`)
	pensumGut   = regexp.MustCompile(`pass(?:t|en)|stimm(?:t|en)|erfüllt|reich(?:t|en)|in ordnung|geeignet`)
	pensumKein  = regexp.MustCompile(`kein(?:en)? (?:mangel|problem|abzug|hindernis)`)
	pensumNicht = regexp.MustCompile(`nicht|\bnur\b|kaum|teilweise|bedingt|unklar|unpassend|unerfüllt|möglicherweise|vielleicht|\bzu (?:tief|niedrig|klein|gering|hoch)|\bunter\b`)
	pensumOffen = regexp.MustCompile(`unbekannt|unklar|\boffen\b|fehl(?:t|en)\b|keine angabe|nicht (?:bekannt|angegeben|genannt|erwähnt)`)
	// andereProzente: Prozentzahlen, die nicht das Pensum meinen («100 % Homeoffice», «passt nicht zu 100 %»).
	andereProzente = regexp.MustCompile(`reise|home-?\s?office|remote|vor ort|anforderung|profil|\bzu \d+ ?(?:%|prozent)`)
	antwortGlatt   = strings.NewReplacer("\u00a0", " ", "\u202f", " ", ", was ", " was ") // «…, was zu tief ist» gehört zum Satz davor
)

// pensumZahl findet das Pensum der Stelle ohne das Wort dafür: ihre Spanne («60 bis 100») oder eine ihrer
// Zahlen oder das Mindestpensum mit Prozent, wenn kein anderes Hauptwort folgt («nur 60 %»). nil: nichts zu suchen.
func (e eingabe) pensumZahl() *regexp.Regexp {
	var zahlen, muster []string
	for _, n := range []int{e.job.PensumMin, e.job.PensumMax, e.minPensum} {
		if n > 0 {
			zahlen = append(zahlen, fmt.Sprint(n))
		}
	}
	if len(zahlen) == 0 {
		return nil
	}
	if e.job.PensumMin > 0 && e.job.PensumMin < e.job.PensumMax {
		muster = append(muster, fmt.Sprintf(`\b%d\s*%%?\s*(?:-|–|—|bis)\s*%d\b`, e.job.PensumMin, e.job.PensumMax))
	}
	muster = append(muster, `\b(?:`+strings.Join(zahlen, "|")+`)\s*(?:%|prozent)\s*(?:$|sind|ist|nicht|statt|fix|möglich|garantiert|zugesichert|verlangt|gesucht|ausgeschrieben)`)
	return regexp.MustCompile(strings.Join(muster, "|"))
}

// pensumWiderspruch sagt, ob die Antwort der Pensum-Prüfung widerspricht. Passt das Pensum, darf es nicht als
// Mangel dastehen; ist es unbekannt, darf höchstens das dastehen. Ist es zu tief, darf das Modell es nennen.
// shortcut: Textvergleich je Teilsatz. Ein Abzug, den das Modell nicht oder erst im nächsten Teilsatz begründet,
// bleibt unerkannt. Erweitern, wenn solche Antworten auffallen.
func (e eingabe) pensumWiderspruch(a Antwort) bool {
	if e.pensumErg == pensumZuTief {
		return false
	}
	zahl := e.pensumZahl()
	for i, feld := range []string{a.Passt, a.Fehlt} {
		inFehlt := i == 1
		text := pensumPaar.ReplaceAllString(antwortGlatt.Replace(strings.ToLower(feld)), "pensum $1")
		for _, s := range teilsatz.Split(text, -1) {
			if !pensumWort.MatchString(s) && (zahl == nil || !zahl.MatchString(s) || andereProzente.MatchString(s)) {
				continue
			}
			if e.pensumErg == pensumUnbekannt {
				if !pensumOffen.MatchString(s) {
					return true
				}
				continue
			}
			gut := pensumKein.MatchString(s) || (pensumGut.MatchString(s) && !pensumNicht.MatchString(s))
			if !gut && (inFehlt || pensumNicht.MatchString(s)) {
				return true
			}
		}
	}
	return false
}

// Abschluss und gleichwertige Erfahrung. Im Zweifel bleibt die Obergrenze stehen.
const (
	abschlussTxt = `(?:(?:\b|studien|lehr|berufs|fach|universitäts|bildungs)abschl[uü]ss(?:e|es)?\b|\b(?:berufs|grund)?ausbildung\b|studium\b|\bhochschul\p{L}*|\bbachelor\p{L}*|\bdipl(?:om(?:e|s|abschluss|studium|iert\p{L}*)?)?\b|\b(?:fh|hf|efz|eth|degree)\b)`
	erfahrungTxt = `(?:(?:berufs|arbeits|praxis)?erfahrung(?:en)?|(?:berufs)?praxis|experience)`
	zusatzTxt    = `(?:(?:eine?r?|über|an|(?:mehrjährig|langjährig|praktisch|beruflich|einschlägig|fachlich|relevant|work|professional|practical)\p{L}*),?\s+){0,3}`
)

var (
	// statt: im Inserat steht «Abschluss … oder gleichwertige Erfahrung», im selben Satz und ohne weitere Anforderung dazwischen.
	// Ein Komma dazwischen geht nur vor einer Fachrichtung («Informatik, Elektrotechnik oder …»). Nur «Erfahrung»
	// allein zählt: «Programmiererfahrung» ersetzt keinen Abschluss.
	// shortcut: andere Formulierungen deckt nur die Regel im Prompt ab. Erweitern, wenn sie in Inseraten auffallen.
	statt = regexp.MustCompile(`(?:` + abschlussTxt + `|\bmaster(?:abschluss|studium|'s| in | of ))` +
		`(?:[^.;\n]{0,80},[^.,;\n]{0,30}(?:informatik|technik|wissenschaft|ingenieur)\p{L}*)?[^.,;\n]{0,80}\s(?:oder|bzw\.?|or)\s+` +
		zusatzTxt + `(?:gleichwertig|vergleichbar|äquivalent|entsprechend|equivalent|comparable)\p{L}*,?\s+` +
		zusatzTxt + `(?:ausbildung(?:\s*/\s*|\s+(?:oder|bzw\.?)\s+)` + zusatzTxt + `)?` + erfahrungTxt + `\b`)
	punktImSatz = regexp.MustCompile(`\([^()\n]{0,200}\)|\b(?:dipl|inf|ing|eidg|sc)\.|\.{2,}`) // dieser Punkt beendet keinen Satz
	inseratTeil = strings.NewReplacer(" sowie ", " ; ", " und ", " ; ", "scrum master", "scrum")

	// fehltWorte: der Teilsatz besteht nur aus Wörtern rund um Abschluss und Erfahrung. Jedes andere Wort kann ein
	// weiterer Mangel sein.
	fehltWorte = regexp.MustCompile(`^(?:(?:` + abschlussTxt + `|` + erfahrungTxt + `|master(?:abschluss|studium)?|muss-anforderung|in \p{L}+|\p{L}*informatik\p{L}*|` +
		`(?:kein|fehl|formal|formell|höher|akademisch|technisch|abgeschlossen|verlangt|gefordert|vorausgesetzt|erwartet|gewünscht|erforderlich|nachgewiesen|vorhanden|gleichwertig|vergleichbar|entsprechend|mehrjährig|langjährig|praktisch|ausgleich|ausgeglichen|ersetz|genüg|reich)\p{L}*|` +
		`nicht|ohne|eine?[nmrs]?|der|die|das|dies|dein|deine|und|oder|jedoch|auch|kann|durch|wird|ist|sind|hat|du)(?:[\s/:«»"'–-]+|$))+$`)
	fehltTrenner = regexp.MustCompile(`[.,;!?()\n]+|\baber\b`)
	abschluss    = regexp.MustCompile(abschlussTxt + `|\bmaster`)
	erfahrung    = regexp.MustCompile(erfahrungTxt)
	verneint     = regexp.MustCompile(`\bkein|\bnicht\b|\bfehl|\bohne\b`)
	ausgleich    = regexp.MustCompile(`ausgleich|ausgeglichen|ersetz|genüg|reich|vorhanden`)
)

// erfahrungGenuegt sagt, ob das Inserat statt eines Abschlusses auch gleichwertige Erfahrung zulässt.
func erfahrungGenuegt(inserat string) bool {
	text := punktImSatz.ReplaceAllStringFunc(strings.ToLower(inserat), func(s string) string { return strings.ReplaceAll(s, ".", "") })
	return statt.MatchString(inseratTeil.Replace(text))
}

// nurAbschlussFehlt sagt, ob «fehlt» nichts anderes nennt als einen Abschluss. Daneben darf nur stehen, dass
// Erfahrung ihn ausgleicht. Ein unbekanntes Wort heisst nein.
func nurAbschlussFehlt(fehlt string) bool {
	gefunden := false
	for _, s := range fehltTrenner.Split(antwortGlatt.Replace(strings.ToLower(fehlt)), -1) {
		if s = strings.Trim(s, " /:«»\"'–-\t"); s == "" {
			continue
		}
		if !fehltWorte.MatchString(s) {
			return false
		}
		if erfahrung.MatchString(s) {
			if verneint.MatchString(s) || !ausgleich.MatchString(s) {
				return false
			}
			continue
		}
		gefunden = gefunden || abschluss.MatchString(s)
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
	if a.MussFehlt && nurAbschlussFehlt(a.Fehlt) && erfahrungGenuegt(e.job.Text) {
		a.MussFehlt = false
	}
	return a, nil
}
