package anschreiben

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	belegMin = 15 // Zeichen; kürzer kommt fast jeder Ausschnitt irgendwo vor
	belegMax = 500
)

// StandardFloskeln und StandardSperrwoerter gelten, solange der Nutzer nichts anderes einstellt.
// Verglichen werden ganze Wörter, ohne Gross- und Kleinschreibung; gebeugte Formen stehen darum einzeln.
var (
	StandardFloskeln = []string{
		"hiermit bewerbe ich mich", "mit grossem Interesse", "mit grosser Begeisterung", "mein Interesse geweckt",
		"Sehr geehrte Damen und Herren", "neue Herausforderung", "neuen Herausforderung", "neuen Herausforderungen",
		"spannende Herausforderung", "am Puls der Zeit", "über den Tellerrand",
		"wie auf mich zugeschnitten", "perfekt zu mir", "am Herzen", "brenne für", "voll und ganz", "in der heutigen Zeit",
		"optimal einbringen", "gewinnbringend einbringen", "dynamisches Team", "dynamischen Team", "hands-on", "auf Augenhöhe",
	}
	StandardSperrwoerter = []string{
		"Leidenschaft", "leidenschaftlich", "teamfähig", "Teamplayer", "Teamplayerin", "belastbar", "hochmotiviert",
		"innovativ", "innovative", "innovativen", "innovatives", "innovativer", "ganzheitlich", "ganzheitliche", "ganzheitlichen",
		"Synergien", "nahtlos", "nahtlose", "nahtlosen", "massgeschneidert", "massgeschneiderte", "massgeschneiderten",
		"zukunftsweisend", "zukunftsweisende", "zukunftsweisenden", "wegweisend", "wegweisende", "revolutionär", "revolutionäre",
		"herausragend", "herausragende", "herausragenden", "einzigartig", "einzigartige", "einzigartigen", "faszinierend",
	}
)

// Diese Themen gehören nie in einen Brief und lassen sich nicht freischalten. Anfänge gelten für alle Formen;
// «krank» steht nur als ganzes Wort da, damit Krankenkasse und Krankenhaus als Arbeitgeber möglich bleiben.
var (
	heikelAnfang = []string{"krankheit", "krankgeschrieb", "krankschreib", "erkrank", "kündig", "gekündigt", "ungekündigt", "entlass", "arbeitslos", "erwerbslos", "stellenlos", "arbeitsunfähig", "burnout", "depressi"}
	heikelWort   = menge("krank kranke kranken kranker rav arbeitsamt")
	// Kranke Menschen als Kundschaft sind ein Thema der Firma, nicht des Nutzers.
	krankeAndere = wortgrenze(`für kranken?|kranke[nr]? (?:menschen|kindern?|personen|leuten?|tieren?)`)

	klammern    = regexp.MustCompile(`[()\[\]{}<>‹›]`)
	platzhalter = regexp.MustCompile(`(?i)\b(?:xx+|xyz|todo|tbd|lorem|platzhalter|firmenname|stellentitel)\b|__|\.\.\.|…`)
	webadresse  = regexp.MustCompile(`(?i:https?:|www\.)|@|\b[a-z0-9-]+\.(?:ch|com|org|de|li|swiss)\b`)
	verkaeufer  = regexp.MustCompile(`(?i)zeige?n? (?:ich )?(?:euch|ihnen|dir)|überzeuge?n? (?:ich )?(?:euch|ihnen|sie|dich)|(?:lasst|lassen sie) (?:euch|sich)[^.!?]* überzeugen|überzeugen sie sich|profitier(?:t ihr|en sie|t von mi|en von mi)|mehrwert|(?:ideale|perfekte|richtige)[rn]? (?:besetzung|kandidat|person|verstärkung)|(?:bin|wäre) [^.!?]*(?:ideale|perfekte|richtige) wahl|(?:ideale|perfekte|richtige) wahl für (?:euch|eure|sie|ihre?|dich|deine?)|(?:der|die) richtige für`)

	// Aussagen über das eigene Können. Sie stehen nur im festen Text, nie in einem geschriebenen Teil.
	// Erlaubte Wörter zählen nur direkt am Verb oder am Ende des Teilsatzes, wo das zweite Verb steht.
	kannMuster  = wortgrenze(`ich (?:\p{L}+ )?kann|kann ich`)
	kannErlaubt = regexp.MustCompile(` (?:(?:` + lernen + `|vorstellen) (?:kann )?|mitdenken kann )$`)
	habeMuster  = wortgrenze(`ich (?:\p{L}+ )?habe|habe ich|ich bin|bin ich`)
	habeErlaubt = wortgrenze(`(?:habe|bin) (?:ich )?` + fuellwort + `(?:freude|lust|interesse|gespannt|neugierig|überzeugt|interessiert|begeistert|offen)`)
	gelesen     = regexp.MustCompile(` (?:gelesen|gesehen|gefunden|gefragt|gestossen|aufmerksam geworden|gespannt|neugierig|überzeugt|interessiert|begeistert|offen) (?:(?:habe|bin) )?$`)
	koennen     = wortgrenze(`(?:ich (?:\p{L}+ )?(?:` + verbenIch + `|` + verbenDamals + `|weiss)|(?:` + verbenIch + `|` + verbenDamals + `|weiss) ich|ich (?:pflege|betrieb)|(?:pflege|betrieb) ich` +
		`|mein(?:e|en|em|er|es)? (?:\p{L}+ )?(?:\p{L}*erfahrung(?:en)?|\p{L}*kenntnisse?n?|\p{L}*fähigkeit(?:en)?|stärken?|kompetenz(?:en)?|expertise|\p{L}*wissen|können|know how)` +
		`|mein(?:e|en|em|er|es)? (?:letzt|bisherig|früher|aktuell|jetzig|heutig)\p{L}*` +
		`|als (?:erfahren|versiert|langjährig|ausgewiesen|qualifiziert|gelernt|ausgebildet|diplomiert|zertifiziert)\p{L}*` +
		`|(?:fällt|fallen|liegt|liegen) mir|vertraut mit|jahrelang\p{L}*)`)
	// «weil ich gern Abläufe optimiere», «… und baue Möbel»: das Verb steht am Ende oder ohne «ich» am Anfang.
	koennenRand = regexp.MustCompile(` ich (?:.* )?(?:` + verbenIch + `|` + verbenDamals + `) $|^ (?:` + verbenIch + `) | (?:ich setze|setze ich) .*ein $`)
	// Eine Dauer zählt nur, wenn der Teilsatz vom Nutzer handelt: «dass ihr seit 50 Jahren Möbel baut» ist harmlos.
	dauer    = wortgrenze(`seit (?:\p{L}+ |\d+ )?jahren|seit (?:langem|längerem|jeher|langer zeit)`)
	nurDauer = regexp.MustCompile(`^ (?:\p{L}+ )?seit (?:\p{L}+ |\d+ )?(?:jahren|langem|längerem|jeher|zeit) $`)
)

const (
	verbenIch = `beherrsche|kenne|verfüge|besitze|bringe|arbeite|entwickle|baue|programmiere|leite|betreue|plane|führe|nutze|verwende|betreibe|administriere|unterrichte` +
		`|löse|optimiere|automatisiere|erstelle|gestalte|realisiere|implementiere|installiere|konfiguriere|teste|analysiere|berate|koordiniere|organisiere|verkaufe|produziere|konstruiere|repariere|montiere|verantworte`
	// Am Anfang eines Teilsatzes ohne «ich» gehören diese oft zu jemand anderem: «…, war eure Planung».
	verbenDamals = `war|hatte|konnte|arbeitete|entwickelte|baute|leitete|betreute|plante|führte|sammelte` +
		`|schrieb|löste|optimierte|automatisierte|erstellte|gestaltete|realisierte|implementierte|installierte|konfigurierte|testete|analysierte|beriet|koordinierte|organisierte|verkaufte|produzierte|konstruierte|reparierte|montierte|verantwortete` +
		`|programmierte|administrierte|unterrichtete|nutzte|verwendete|pflegte|entwarf|wartete|behob|wusste|beherrschte|verfügte|besass|brachte|machte|übernahm|unterstützte|begleitete|half|lieferte`
	lernen    = `\p{L}*lernen|dazuzulernen|einarbeiten|mitarbeiten|mitgestalten|mitwirken|mitentwickeln|mithelfen|weiterentwickeln|verstehen`
	fuellwort = `(?:(?:sehr|gross\p{L}*|viel|besonders|vor|allem|auch|schon|daran|darauf|dafür|darum|gerne?|mich) )*`
	// So geht ein Satz weiter, wenn «ich» nicht nochmals dasteht: «… und setze Kubernetes ein».
	fortsetzung = verbenIch + `|` + verbenDamals + `|weiss|pflege|habe|bin|kann|möchte|will|würde|setze|schreibe|erfahrung|kenntnisse`
)

// Fachbegriffe, die nur im Inserat stehen: Spricht der Satz vom Nutzer, muss jeder Teilsatz über ihn Interesse
// oder einen Lernwunsch ausdrücken, und keiner darf nebenbei auf Früheres verweisen.
var (
	vonMir    = regexp.MustCompile(` (?:ich|mir|mich|mein(?:e|en|em|er|es)?|weiter zu) |^ (?:` + fortsetzung + `) `)
	interesse = regexp.MustCompile(` (?:mich ` + fuellwort + `(?:reizt|reizen|interessiert|interessieren|freut|freuen)|(?:reizt|reizen|interessiert|interessieren|freut|freuen) mich` +
		`|mich (?:spricht|sprechen) (?:.* )?an|(?:spricht|sprechen) mich (?:.* )?an|(?:macht|machen) mich ` + fuellwort + `neugierig|mich (?:macht|machen) ` + fuellwort + `neugierig` +
		`|mir ` + fuellwort + `(?:gefällt|gefallen)|(?:gefällt|gefallen) mir|(?:freue|interessiere|bewerbe) (?:ich )?mich` +
		`|(?:habe|bin) (?:ich )?` + fuellwort + `(?:lust|interesse|gespannt|neugierig|interessiert)) ` +
		`| (?:möchte|will|würde|kann|darf) .*(?:` + lernen + `|arbeiten) $| (?:` + lernen + `|arbeiten) (?:möchte|will|würde|kann|darf) $` +
		`| (?:möchte|will|würde) (?:.* )?(?:eure|ihre|deine)[nmrs]? (?:.* )?(?:weiterbringen|voranbringen) $` +
		`| (?:ich finde|finde ich|für mich) (?:.* )?(?:spannend|spannender|interessant) ` +
		`| (?:kennenlerne|dazulerne|neues lerne) $| lerne .*kennen $`)
	schonDa = wortgrenze(`\p{L}*erfahrung(?:en)?|\p{L}*kenntnisse?n?|vertraut|täglich|weiterhin|alltag` +
		`|bisher|bereits|wieder|erneut|weiter (?:mit|an|in)|wie (?:schon|früher|immer|zuvor|damals|gewohnt)|wie (?:in|bei) (?:der|den|einem|einer)` +
		`|(?:früher|vergangen|vorig|letzt)e[nmrs]? (?:projekt|stelle|firma|arbeit|beruf|job)\p{L}*|(?:nach|aus|in|bei) (?:\d+|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|einigen|mehreren|vielen) (?:projekten|firmen|stellen|einsätzen)|nach (?:\p{L}+ |\d+ )(?:jahren|monaten)` +
		`|geübt|erprobt|geprägt|im gepäck|im rucksack|als (?:\p{L}+ )?(?:profi|kenner|kennerin|experte|expertin)`)

	// «…, die bereits auf Kubernetes läuft» beschreibt die Firma, ausser es geht um Früheres oder Erfahrung.
	relativ     = regexp.MustCompile(`^ (?:(?:in|auf|mit|bei|an) )?(?:die|der|das|dem|den|denen) `)
	vergangenes = regexp.MustCompile(`früher|vergangen|vorig|letzt|damals|erfahrung|kenntnis|projekt|stellen `)

	vonEuch = wortgrenze(`ihr|sie|euch|ihnen|du|dir|dich|(?:eure?|ihre|deine?)[nmrs]?`)
	// Das Verb trennt den Vorspann vom Rest: «Nach drei Projekten mit Kubernetes | reizt mich eure Werkstatt».
	hauptverb = wortgrenze(`möchte|will|würde|kann|darf|habe|bin|freue|finde|bewerbe|interessiere|lerne|reizt|reizen|interessiert|interessieren|gefällt|gefallen|freut|freuen|macht|machen|spricht|sprechen`)
	// Ein solcher Vorspann mit Fachbegriff erzählt, was der Nutzer mitbringt. Bei «Nach eurem Umstieg» geht es um die Firma.
	vorspann      = regexp.MustCompile(`^ (?:(?:als|nach|dank|seit|durch|trotz) |mit \S+ \S+ )`)
	vorspannFirma = regexp.MustCompile(`^ \S+ (?:euch|ihnen|(?:eure?|ihre?|deine?)[nmrs]?) `)
	meines        = wortgrenze(`mein(?:e|en|em|er|es)?`)
)

// wortgrenze rahmt ein Muster für Text aus phrase(): dort trennt genau ein Leerzeichen die Wörter.
func wortgrenze(m string) *regexp.Regexp { return regexp.MustCompile(` (?:` + m + `) `) }

// woerter zerlegt Text in kleine Wörter ohne Satzzeichen. «C++» und «C#» bleiben ganz.
func woerter(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#'
	})
}

// phrase macht Text vergleichbar: kleine Wörter, je ein Leerzeichen, auch vorne und hinten.
func phrase(s string) string { return " " + strings.Join(woerter(s), " ") + " " }

func woerterZaehlen(s string) int {
	n := 0
	for _, w := range strings.Fields(s) {
		if hatBuchstabe(w) {
			n++
		}
	}
	return n
}

// PruefenTeil sagt in kurzen Sätzen, warum ein Teil nicht in den Brief darf. Leer heisst in Ordnung.
// Es gilt gleich für das Modell, MCP und Text von Hand; nur braucht Text von Hand keinen Beleg.
func PruefenTeil(v Vorgabe, teil string, t model.BriefTeil) []string {
	var g []string
	melden := func(s string, args ...any) { g = append(g, fmt.Sprintf(s, args...)) }

	var grenze int
	switch teil {
	case TeilEinstieg:
		grenze = v.Brief.Regeln.EinstiegWoerterMax
	case TeilFirmensatz:
		grenze = v.Brief.Regeln.FirmensatzWoerterMax
	default:
		return []string{"Diesen Teil gibt es nicht"}
	}
	text := t.Text
	if strings.TrimSpace(text) == "" {
		return []string{"Text fehlt"}
	}
	if n := woerterZaehlen(text); n > grenze {
		melden("%d Wörter, höchstens %d", n, grenze)
	}
	if strings.ContainsAny(text, "ßẞ") {
		melden("«ß» statt «ss»")
	}
	if klammern.MatchString(text) {
		melden("Klammern sind nicht erlaubt")
	}
	if platzhalter.MatchString(text) {
		melden("Platzhalter im Text")
	}
	if strings.ContainsFunc(text, steuerzeichen) {
		melden("Zeilenumbruch oder Steuerzeichen im Text")
	}
	// Ab hier zählt der Firmenname nicht mit: «beispielportal.ch» oder «Innovative Beispiel AG» darf dastehen.
	text = ohneFirma(text, v.Job.Firma)
	if webadresse.MatchString(text) {
		melden("Web- oder Mailadresse im Text")
	}

	p := phrase(text)
	for _, liste := range []struct {
		name  string
		werte []string
	}{{"Floskel", v.Floskeln}, {"Gesperrtes Wort", v.Sperrwoerter}} {
		for _, w := range liste.werte {
			if f := phrase(w); strings.TrimSpace(f) != "" && strings.Contains(p, f) {
				melden("%s: «%s»", liste.name, einzeilig(w))
			}
		}
	}
	for _, w := range strings.Fields(krankeAndere.ReplaceAllString(strings.ReplaceAll(p, "burn out", "burnout"), " ")) {
		if heikelWort[w] || slices.ContainsFunc(heikelAnfang, func(a string) bool { return strings.HasPrefix(w, a) }) {
			melden("Krankheit, Kündigung und Arbeitslosigkeit gehören nicht in den Brief")
			break
		}
	}
	if verkaeufer.MatchString(text) {
		melden("Klingt nach Verkaufen")
	}
	g = append(g, anredeGruende(text, v.Teile.Form)...)
	if behauptet(text) {
		melden("Behauptet eine Fähigkeit oder Erfahrung, das steht nur im festen Text")
	}
	fremd, nurInserat := fremdeBegriffe(v, text)
	if len(fremd) > 0 {
		melden("Steht weder in den Angaben noch im Inserat: %s", strings.Join(fremd, ", "))
	}
	if len(nurInserat) > 0 {
		melden("Steht nur im Inserat, geht nur als Interesse oder Lernwunsch: %s", strings.Join(nurInserat, ", "))
	}
	if t.Von != model.TeilHand {
		g = append(g, belegGruende(v.Job.Text, t.Beleg)...)
	}
	return g
}

// steuerzeichen: auch unsichtbare Zeichen (Format, Zeilen- und Absatztrenner).
func steuerzeichen(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) || r == utf8.RuneError
}

var rechtsformEnde = regexp.MustCompile(`\s+(?:AG|SA|GmbH|KLG|Sàrl)$`)

// ohneFirma nimmt den Firmennamen heraus, bei mehreren Wörtern auch ohne Rechtsform («Innovative Beispiel»).
// shortcut: gebeugte Namen («der Innovativen Beispiel AG») bleiben stehen. Heisst die Firma genau wie eine
// Technik, fällt auch die Technik aus der Prüfung; dann zählt der Blick des Nutzers bei der Freigabe.
func ohneFirma(text, firma string) string {
	firma = einzeilig(firma)
	namen := []string{firma}
	if kurz := rechtsformEnde.ReplaceAllString(firma, ""); strings.Contains(kurz, " ") {
		namen = append(namen, kurz)
	}
	for _, n := range namen {
		if n != "" {
			text = regexp.MustCompile(`(^|[^\p{L}\d])`+regexp.QuoteMeta(n)+`($|[^\p{L}\d])`).ReplaceAllString(text, "$1 $2")
		}
	}
	return text
}

var (
	satzende = regexp.MustCompile(`[.!?;]+(?:\s|$)`)
	kurzwort = regexp.MustCompile(`(?i)\b(z|b|u|a|d|h|inkl|bzw|ca|usw|evtl)\.`) // ihr Punkt beendet keinen Satz
	teilsatz = regexp.MustCompile(`[.!?;:,–]`)
	undIch   = regexp.MustCompile(`(?i)\s(?:und|oder|aber|doch|denn)\s+((?:ich|mich|mir|` + fortsetzung + `)\s)`)
)

// aussagen trennt an Satzzeichen und dort, wo nach «und» eine neue Aussage über den Nutzer beginnt.
func aussagen(text string) []string {
	return teilsatz.Split(undIch.ReplaceAllString(text, ", $1"), -1)
}

// behauptet erkennt Aussagen über das eigene Können an festen Mustern, Teilsatz für Teilsatz.
// shortcut: Muster statt Sprachverständnis; der Rest fällt dem Nutzer bei der Freigabe auf.
func behauptet(text string) bool {
	mir := false
	for _, satz := range aussagen(text) {
		p := phrase(satz)
		mir = vonMir.MatchString(p) || mir && nurDauer.MatchString(p) // «Ich mag Holz, seit vielen Jahren.»
		if koennen.MatchString(p) || koennenRand.MatchString(p) && !strings.HasSuffix(p, " nicht kenne ") || mir && dauer.MatchString(p) ||
			kannMuster.MatchString(p) && !kannErlaubt.MatchString(p) ||
			habeMuster.MatchString(p) && !habeErlaubt.MatchString(p) && !gelesen.MatchString(p) {
			return true
		}
	}
	return false
}

// Bekannte Namen, die wie gewöhnliche Wörter aussehen. Andere fallen durch ihre Schreibweise auf (siehe fachlich).
// shortcut: die Liste ist nicht vollständig; erweitern, wenn ein erfundener Begriff durchrutscht.
var bekannteTechnik = menge(`kotlin java javascript typescript python rust ruby swift scala perl golang php dart elixir haskell
	docker kubernetes podman terraform ansible jenkins gitlab github openshift helm grafana prometheus kafka rabbitmq redis
	react angular vue svelte node django flask spring laravel symfony flutter compose hibernate quarkus dotnet blazor
	postgres postgresql mysql mariadb oracle mongodb sqlite elasticsearch snowflake databricks linux windows debian ubuntu
	azure cloudflare vmware proxmox citrix cisco fortinet sharepoint salesforce servicenow jira confluence figma photoshop
	scrum kanban devops cobol matlab tableau excel solidworks autocad revit ollama tensorflow pytorch c++ c# f#`)

var allgemein = menge("it ag kmu gmbh sa öv")

var begriff = regexp.MustCompile(`[\p{L}\d][\p{L}\d+#]*`)

// fachlich: Ziffern, «+», «#» oder Grossbuchstaben im Wort («AWS», «GraphQL») deuten auf einen Fachbegriff oder eine Zahl.
func fachlich(w string) bool {
	klein := strings.ToLower(w)
	if allgemein[klein] || strings.HasSuffix(w, "Innen") {
		return false
	}
	if bekannteTechnik[klein] || strings.ContainsAny(w, "0123456789+#") {
		return true
	}
	_, n := utf8.DecodeRuneInString(w)
	return strings.ContainsFunc(w[n:], unicode.IsUpper)
}

// fremdeBegriffe nennt Fachbegriffe, die nirgends stehen, und solche, die nur im Inserat stehen und im Text trotzdem
// als Können des Nutzers erscheinen könnten.
// shortcut: geprüft wird Satz für Satz. «Kubernetes läuft täglich.» ohne «ich» geht durch, und Begriffe,
// die fachlich nicht erkennt, bleiben unbemerkt.
func fremdeBegriffe(v Vorgabe, text string) (fremd, nurInserat []string) {
	// Muster und Auftrag beschreiben andere Firmen, sie belegen kein Können.
	eigen := v.Brief
	eigen.Einstieg, eigen.Werdegang.Firmensatz = angaben.Auftrag{}, angaben.Auftrag{}
	angabe := wortmenge(append(texte(reflect.ValueOf(v.Lebenslauf)), texte(reflect.ValueOf(eigen))...))
	bekannt := wortmenge(append(texte(reflect.ValueOf(v.Brief)), v.Job.Text, v.Job.Titel, v.Job.Firma, v.Job.Ort))
	titel := wortmenge([]string{v.Job.Titel})

	for _, satz := range satzende.Split(kurzwort.ReplaceAllString(text, "$1"), -1) {
		var hier []string
		for _, w := range fachbegriffe(satz, titel) {
			switch {
			case angabe[grundform(w)]:
			case bekannt[grundform(w)]:
				hier = append(hier, w)
			case !slices.Contains(fremd, w):
				fremd = append(fremd, w)
			}
		}
		if len(hier) > 0 && !nurInteresse(satz, titel, hier) {
			nurInserat = append(nurInserat, hier...)
		}
	}
	slices.Sort(nurInserat)
	return fremd, slices.Compact(nurInserat)
}

// nurInteresse: Jeder Teilsatz über den Nutzer drückt Interesse aus, oder er sagt ohne Fachbegriff,
// was der Nutzer gelesen hat («Im Inserat habe ich gelesen, dass …»). fremd sind die Fachbegriffe nur aus dem Inserat.
func nurInteresse(satz string, titel map[string]bool, fremd []string) bool {
	if !slices.ContainsFunc(aussagen(satz), func(t string) bool { return vonMir.MatchString(phrase(t)) }) {
		return true
	}
	for _, t := range aussagen(satz) {
		p := phrase(t)
		ich := vonMir.MatchString(p)
		if !ich && (vonEuch.MatchString(p) || relativ.MatchString(p) && !vergangenes.MatchString(p)) {
			continue
		}
		if bringtMit(p, fremd) || !ich && schonDa.MatchString(p) {
			return false
		}
		if ich && (schonDa.MatchString(p) || !interesse.MatchString(p)) &&
			!(gelesen.MatchString(p) && len(fachbegriffe(t, titel)) == 0) {
			return false
		}
	}
	return true
}

// bringtMit erkennt einen fremden Fachbegriff im Vorspann, nach «mein» oder nach «als»: «Als Kubernetes-Profi reizt mich …».
func bringtMit(p string, fremd []string) bool {
	vorne, hinten := p, ""
	if ort := hauptverb.FindStringIndex(p); ort != nil {
		vorne, hinten = p[:ort[0]+1], p[ort[0]:]
	}
	return slices.ContainsFunc(fremd, func(w string) bool {
		w = " " + strings.ToLower(w) + " "
		return strings.Contains(p, " als"+w) ||
			strings.Contains(vorne, w) && (meines.MatchString(vorne) || vorspann.MatchString(vorne) && !vorspannFirma.MatchString(vorne)) ||
			strings.Contains(hinten, w) && meines.MatchString(hinten)
	})
}

// fachbegriffe sucht die Fachbegriffe. Der Stellentitel nach «als» ist keiner: «als DevOps Engineer».
func fachbegriffe(text string, titel map[string]bool) (out []string) {
	imTitel := false
	for _, w := range begriff.FindAllString(text, -1) {
		if imTitel = strings.EqualFold(w, "als") || imTitel && titel[grundform(w)]; !imTitel && fachlich(w) {
			out = append(out, w)
		}
	}
	return out
}

func grundform(w string) string { return strings.TrimSuffix(strings.ToLower(w), "s") } // «API» und «APIs»

func wortmenge(texte []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range texte {
		for _, w := range woerter(s) {
			m[grundform(w)] = true
		}
	}
	return m
}

// texte sammelt alle Texte aus den Angaben.
func texte(w reflect.Value) (out []string) {
	switch w.Kind() {
	case reflect.String:
		return []string{w.String()}
	case reflect.Struct:
		for i := range w.NumField() {
			out = append(out, texte(w.Field(i))...)
		}
	case reflect.Slice, reflect.Array:
		for i := range w.Len() {
			out = append(out, texte(w.Index(i))...)
		}
	}
	return out
}

// Gleichwertige Zeichen für den Vergleich des Belegs. Unsichtbare Zeichen fallen weg.
var typografie = strings.NewReplacer(
	"„", `"`, "“", `"`, "”", `"`, "«", `"`, "»", `"`, "‚", "'", "‘", "'", "’", "'", "‹", "'", "›", "'", "<", "'", ">", "'",
	"–", "-", "—", "-", "‑", "-", "‐", "-", "…", "...", "\u00ad", "", "\u200b", "", "\ufeff", "")

func vergleichbar(s string) string { return strings.Join(strings.Fields(typografie.Replace(s)), " ") }

func belegGruende(inserat, beleg string) []string {
	b := vergleichbar(beleg)
	switch {
	case b == "":
		return []string{"Textstelle aus dem Inserat fehlt"}
	case utf8.RuneCountInString(b) < belegMin || len(strings.Fields(b)) < 2:
		return []string{"Textstelle aus dem Inserat ist zu kurz"}
	case utf8.RuneCountInString(b) > belegMax:
		return []string{"Textstelle aus dem Inserat ist zu lang"}
	case !strings.Contains(vergleichbar(inserat), b):
		return []string{"Die Textstelle steht nicht wörtlich im Inserat"}
	}
	return nil
}

// PruefenBrief prüft den ganzen Brief. Die Gründe sind Warnungen; was die Freigabe verhindert, sagt Sperren.
func PruefenBrief(v Vorgabe) []string {
	b := Zusammensetzen(v)
	var g []string
	brief := strings.Join(b.Absaetze, "\n")
	if n := woerterZaehlen(brief); n > v.Brief.Regeln.WoerterMax {
		g = append(g, fmt.Sprintf("Der Brief hat %d Wörter, höchstens %d", n, v.Brief.Regeln.WoerterMax))
	}
	alles := strings.Join(append(append([]string{}, b.Empfaenger...), b.OrtDatum, b.Betreff, b.Anrede, brief, b.Gruss), "\n")
	if strings.ContainsAny(alles, "ßẞ") {
		g = append(g, "«ß» statt «ss»")
	}
	if strings.ContainsAny(alles, "{}") {
		g = append(g, "Im Brief ist eine Lücke offen")
	}
	du, sie, _ := anredeZaehlen(brief)
	if v.Teile.Form == model.AnredeDu && sie > 0 || v.Teile.Form != model.AnredeDu && (du > 0 || ihrVerb.MatchString(brief)) {
		g = append(g, "«du» und «Sie» sind gemischt")
	}
	if strings.TrimSpace(v.Teile.Firmensatz.Text) == "" {
		g = append(g, "Firmensatz fehlt")
	}
	return g
}

// Sperren nennt, was die Freigabe verhindert.
func Sperren(v Vorgabe) []string {
	g := []string{}
	if strings.TrimSpace(v.Teile.Einstieg.Text) == "" {
		g = append(g, "Einstieg fehlt")
	}
	if beispielText(v) == "" {
		g = append(g, "Beispiel fehlt")
	}
	if !slices.Contains(v.Brief.Werdegang.TechnikErlaubt, v.Teile.Technik) {
		g = append(g, "Technik fehlt")
	}
	b := Zusammensetzen(v)
	if len(b.Empfaenger) == 0 {
		g = append(g, "Empfänger fehlt")
	}
	if strings.TrimSpace(b.Betreff) == "" {
		g = append(g, "Betreff fehlt")
	}
	if strings.TrimSpace(b.Anrede) == "" {
		g = append(g, "Anrede fehlt")
	}
	if v.Teile.Technik != "" && strings.ContainsAny(b.Betreff+b.Anrede+strings.Join(b.Empfaenger, "")+strings.Join(b.Absaetze, ""), "{}") {
		g = append(g, "Im Brief ist eine Lücke offen")
	}
	if startVorbei(schluss(v), v.Jetzt) {
		g = append(g, "Startdatum ist vorbei")
	}
	return g
}

var (
	datumWort = regexp.MustCompile(`(?i)(?:\b(\d{1,2})\.\s*)?\b(` + strings.Join(monate, "|") + `)\s+(\d{4})\b`)
	datumZahl = regexp.MustCompile(`\b(\d{1,2})\.\s?(\d{1,2})\.\s?(\d{4}|\d{2})\b`)
)

// startVorbei sucht im Schluss ein Datum vor heute. Ein Monat ohne Tag gilt bis zu seinem Ende.
// shortcut: ein Datum ohne Jahr («1. Februar») bleibt unbeachtet, das Jahr wäre geraten.
func startVorbei(text string, jetzt time.Time) bool {
	heute := time.Date(jetzt.Year(), jetzt.Month(), jetzt.Day(), 0, 0, 0, 0, time.UTC)
	for _, m := range datumWort.FindAllStringSubmatch(text, -1) {
		monat := 1 + slices.IndexFunc(monate, func(s string) bool { return strings.EqualFold(s, m[2]) })
		jahr, _ := strconv.Atoi(m[3])
		tag, _ := strconv.Atoi(m[1])
		if m[1] == "" {
			monat, tag = monat+1, 0 // letzter Tag des Monats
		}
		if time.Date(jahr, time.Month(monat), tag, 0, 0, 0, 0, time.UTC).Before(heute) {
			return true
		}
	}
	for _, m := range datumZahl.FindAllStringSubmatch(text, -1) {
		tag, _ := strconv.Atoi(m[1])
		monat, _ := strconv.Atoi(m[2])
		jahr, _ := strconv.Atoi(m[3])
		if jahr < 100 {
			jahr += 2000
		}
		if time.Date(jahr, time.Month(monat), tag, 0, 0, 0, 0, time.UTC).Before(heute) {
			return true
		}
	}
	return false
}
