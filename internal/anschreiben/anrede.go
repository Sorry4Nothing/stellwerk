package anschreiben

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

var (
	wortRegex = regexp.MustCompile(`\p{L}+`)
	duWoerter = menge("du dich dir dein deine deinen deinem deiner deines euch euer eure euren eurem eurer eures")
	// «Ihr» am Satzanfang ist auch die Mehrzahl von «du», darum steht es in keiner Liste für den Satzanfang.
	sieWoerter = menge("Sie Ihnen Ihr Ihre Ihren Ihrem Ihrer Ihres")
)

func menge(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// anredeZaehlen zählt die Anrede-Wörter. offen sind «Sie», «Ihre» usw. am Satzanfang: dort lässt sich die
// Anrede nicht von der Mehrzahl unterscheiden.
func anredeZaehlen(text string) (du, sie, offen int) {
	for _, p := range wortRegex.FindAllStringIndex(text, -1) {
		w := text[p[0]:p[1]]
		switch {
		case duWoerter[strings.ToLower(w)]:
			if !strings.HasPrefix(text[p[1]:], "-") { // «Du-Kultur» ist keine Anrede
				du++
			}
		case !sieWoerter[w]:
		case !satzanfang(text[:p[0]]):
			sie++
		case w != "Ihr":
			offen++
		}
	}
	return du, sie, offen
}

func satzanfang(davor string) bool {
	rest := strings.TrimRight(davor, " \t\u00a0«»„“”\"'(")
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(rest)
	return strings.ContainsRune(".!?:;\n\r•·*-–—|>", r)
}

// Form liest aus dem Inserat, ob es duzt oder siezt. Im Zweifel gilt «Sie».
func Form(inserat string) string {
	if du, sie, offen := anredeZaehlen(inserat); du > sie && du >= offen {
		return model.AnredeDu
	}
	return model.AnredeSie
}

// Ein Name: gross geschrieben, auch mit «von» oder Bindestrich. Reine Grossbuchstaben (AG, HR) sind keiner.
const name = `((?:(?:von|van|de|del|di|la|le|zu|der)[ \t]+)*\p{Lu}[\p{L}'’]*\p{Ll}(?:-\p{Lu}\p{L}+)?)`

var (
	frauHerr = regexp.MustCompile(`(?:^|[^\p{L}])(Frau|Herrn?)[ \t]+(?:(?:Dr|Prof)\.[ \t]*)*(?:\p{Lu}\.[ \t]*)?` + name + `(?:[ \t]+` + name + `)?`)
	// Ohne «Frau» oder «Herr» gilt ein Name nur gleich nach einem klaren Hinweis, und nur mit Vor- und Nachname.
	hinweisName = regexp.MustCompile(`(?:Ansprechperson|Ansprechpartner(?:in)?|Kontaktperson|(?:Auskunft|Auskünfte|Fragen)[^.:\n]{0,40}?[ \t](?:erteilt|gibt|beantwortet|hilft)(?:[ \t]+(?:dir|euch|Ihnen))?(?:[ \t]+gerne?)?)[ \t]*:?\s*` + name + `[ \t]+` + name)
	kontaktNah  = regexp.MustCompile(`(?i)fragen|auskunft|auskünfte|kontakt|ansprech|bewerbung|bewirb|melde|wende|telefon|erreich|freut sich|freuen sich`)
	rechtsform  = regexp.MustCompile(`^[ \t]*(?:\p{L}+[ \t]+)?(?:AG|SA|GmbH|KLG|Group|Gruppe)\b`)
	keinName    = regexp.MustCompile(`(?i)^(?:frau|herrn?|human|resources?|talent|head|chief|senior|junior|team|telefon|tel|mobile?|e?-?mail|bitte|gerne?|sie|wir|du|ihr|kontakt|inhaber(?:in)?|recruit\p{L}*|personal\p{L}*|bewerbung\p{L}*|geschäft\p{L}*|\p{L}*(?:leiter|leiterin|leitung|verantwortliche|verantwortlicher|manager|managerin|abteilung|dienst|dienste|partner|partnerin|chef|chefin))$`)
)

type person struct{ anrede, vorname, nachname string }

// ansprechperson sucht die eine Kontaktperson im Inserat. Nennt es mehrere oder keine, ist ok false.
func ansprechperson(text string) (p person, ok bool) {
	text = strings.ReplaceAll(text, "\u00a0", " ")
	var gefunden []person
	merken := func(neu person) {
		i := slices.IndexFunc(gefunden, func(a person) bool { return a.nachname == neu.nachname })
		if i < 0 {
			gefunden = append(gefunden, neu)
			return
		}
		if gefunden[i].anrede == "" {
			gefunden[i].anrede = neu.anrede
		}
		if gefunden[i].vorname == "" {
			gefunden[i].vorname = neu.vorname
		}
	}
	for _, m := range frauHerr.FindAllStringSubmatchIndex(text, -1) {
		umfeld := text[max(0, m[0]-160):m[0]] + " " + text[m[1]:min(len(text), m[1]+80)]
		if !kontaktNah.MatchString(umfeld) || keinName.MatchString(text[m[4]:m[5]]) {
			continue
		}
		neu := person{anrede: strings.TrimSuffix(text[m[2]:m[3]], "n"), nachname: text[m[4]:m[5]]}
		if m[6] >= 0 && !keinName.MatchString(text[m[6]:m[7]]) {
			neu.vorname, neu.nachname = neu.nachname, text[m[6]:m[7]]
		}
		merken(neu)
	}
	for _, m := range hinweisName.FindAllStringSubmatchIndex(text, -1) {
		vor, nach := text[m[2]:m[3]], text[m[4]:m[5]]
		if !keinName.MatchString(vor) && !keinName.MatchString(nach) && !rechtsform.MatchString(text[m[5]:]) {
			merken(person{vorname: vor, nachname: nach})
		}
	}
	if len(gefunden) != 1 {
		return person{}, false
	}
	return gefunden[0], true
}

// Anrede grüsst mit Namen, wenn das Inserat genau eine Ansprechperson nennt, sonst mit «Guten Tag».
// «Frau» und «Herr» stehen nur dort, wo sie auch im Inserat stehen.
func Anrede(inserat, form string) string {
	const ohne = "Guten Tag"
	p, ok := ansprechperson(inserat)
	switch {
	case !ok:
		return ohne
	case form == model.AnredeDu:
		if p.vorname == "" {
			return ohne // «Frau Muster» passt nicht zum Du
		}
		return ohne + " " + p.vorname
	case p.anrede != "":
		return ohne + " " + p.anrede + " " + p.nachname
	}
	return ohne + " " + p.vorname + " " + p.nachname
}

// anredeGruende sagt, ob ein Text zur Form passt.
func anredeGruende(text, form string) []string {
	du, sie, offen := anredeZaehlen(text)
	offen -= len(sieEinzahl.FindAllString(text, -1))
	ihr := ihrVerb.MatchString(text)
	if form == model.AnredeDu {
		if sie > 0 || (offen > 0 && du == 0 && !ihr) {
			return []string{"«Sie» passt nicht, das Inserat duzt"}
		}
		return nil
	}
	if du > 0 || ihr {
		return []string{"«du» oder «ihr» passt nicht, der Brief siezt"}
	}
	return nil
}

// sieEinzahl erkennt «Sie» am Satzanfang als Pronomen am Verb in der Einzahl: «Sie legt Wert auf …» meint die Werkstatt.
// shortcut: die Mehrzahl («Die Kunden … Sie planen …») sieht aus wie die Anrede und bleibt beanstandet.
var sieEinzahl = regexp.MustCompile(`(?:^|[.!?:]\s+)Sie (?:\p{L}+t|kann|will|soll|muss|darf|mag|war|wird)(?:[^\p{L}]|$)`)

// ihrVerb erkennt «ihr» als Anrede am Verb daneben: «ihr plant», «habt ihr». «ihr Team» ist besitzanzeigend.
var ihrVerb = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:ihr\s+(?:` + verbenIhr + `)|(?:seid|habt|könnt|wollt)\s+ihr)(?:[^\p{L}]|$)`)

const verbenIhr = `seid|habt|könnt|wollt|sucht|macht|plant|entwickelt|baut|arbeitet|bietet|setzt|betreibt|legt|gebt|nutzt|führt|schafft|denkt|lebt|sorgt|findet|braucht|schreibt`

func hatBuchstabe(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}
