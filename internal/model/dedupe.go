package model

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Schwellen für «gleiche Stelle». Lieber zu streng als zu locker: zwei Einträge
// für eine Stelle sind lästig, eine Stelle, die eine andere verschluckt, ist ein Verlust.
const (
	// SchwelleTitel: Anteil gemeinsamer Wörter (Jaccard) bei gleicher Firma und gleichem Ort.
	// 0.75 trennt «Software Engineer Backend» von «… Frontend» (0.5) und lässt
	// nur Titel zusammen, die sich in höchstens einem Wort von sechs unterscheiden.
	SchwelleTitel = 0.75
	// SchwelleTitelAdresse: dieselbe Adresse ist ein starkes Zeichen, der Ort darf dann abweichen.
	// Aber auch Listenseiten, die für mehrere Stellen als Fundort dienen, tragen dieselbe
	// Adresse, darum muss der Titel trotzdem klar ähnlich sein (0.6 trennt «Backend»/«Frontend»).
	SchwelleTitelAdresse = 0.6
)

var (
	// Wörter, die einen Titel nicht unterscheiden.
	titelFuellwoerter = wortMenge("und", "oder", "and", "or", "the", "of", "for", "fuer", "mit", "bei",
		"in", "im", "am", "an", "der", "die", "das", "den", "dem", "ein", "eine", "zu", "zur", "zum", "von",
		"vom", "at", "to", "w", "m", "d", "gesucht", "stelle", "job", "ab", "sofort", "nach", "vereinbarung", "per")
	// Rechtsformen und Zusätze, die eine Firma nicht unterscheiden.
	firmaZusaetze = wortMenge("ag", "gmbh", "sa", "sarl", "ltd", "inc", "holding", "group", "gruppe",
		"schweiz", "switzerland", "suisse", "svizzera", "ch")
	rechtsformen = wortMenge("ag", "gmbh", "sa", "sarl", "ltd", "inc")
	// Orte, die nach einer Rechtsform nur den Standort nennen: «Muster AG (Bern)».
	// shortcut: nur grössere Orte; andere bleiben Teil des Namens (zwei Einträge statt einer falschen
	// Zusammenlegung). Bei Bedarf ergänzen.
	firmenorte = wortMenge("zuerich", "genf", "geneve", "basel", "bern", "lausanne", "winterthur", "luzern",
		"st gallen", "lugano", "biel", "thun", "bellinzona", "koeniz", "freiburg", "fribourg", "schaffhausen",
		"chur", "uster", "sion", "neuenburg", "neuchatel", "zug", "yverdon", "dietikon", "dietlikon",
		"duebendorf", "kloten", "wallisellen", "buelach", "baden", "aarau", "olten", "solothurn", "frauenfeld",
		"kreuzlingen", "wil", "rapperswil", "baar", "cham", "emmen", "kriens", "liestal", "muttenz", "pratteln",
		"glarus", "altdorf", "schwyz", "stans", "sarnen", "herisau", "appenzell", "delemont", "davos")
	// Stufen und Rollen: kommt eines nur in einem der beiden Titel vor, sind es zwei Stellen.
	titelStufen = wortMenge("senior", "junior", "lead", "leiter", "leiterin", "leitung", "head", "chef", "chefin",
		"praktikant", "praktikantin", "praktikum", "lehrling", "lernende", "lernender", "trainee", "assistent",
		"assistentin", "assistenz", "stv", "stellvertretung", "werkstudent", "intern", "apprentice")
	kantone = wortMenge("zh", "be", "lu", "ur", "sz", "ow", "nw", "gl", "zg", "fr", "so", "bs", "bl", "sh", "ar",
		"ai", "sg", "gr", "ag", "tg", "ti", "vd", "vs", "ne", "ge", "ju")
)

func wortMenge(w ...string) map[string]bool {
	m := make(map[string]bool, len(w))
	for _, x := range w {
		m[x] = true
	}
	return m
}

func nurZiffern(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func hatZiffer(s string) bool {
	return strings.ContainsAny(s, "0123456789")
}

var (
	// firmaTrenner teilt einen Firmennamen in Teile: Klammern, Komma, Strichpunkt, «|», Gedankenstrich,
	// dazu «-» und «/» zwischen Leerzeichen («Meier-Muster» bleibt ein Name). U+0096 ist ein falsch
	// dekodierter Gedankenstrich.
	firmaTrenner = regexp.MustCompile(`[()\[\],;|–—\x{96}]|\s[-/]\s`)
	firmaKuerzel = regexp.MustCompile(`^\p{Lu}{2,6}$`)
)

// firmenname ist ein zerlegter Firmenname (siehe firmaTeile).
type firmenname struct {
	woerter  []string // ohne Rechtsform, Kürzel und Standort
	zweiter  int      // Index des ersten Worts nach dem ersten Trennzeichen, 0 = der Name hat nur einen Teil
	kuerzel  []string
	standort []string // der weggelassene Ort oder Kanton
}

// firmaTeile zerlegt den Firmennamen.
//   - Ein Kürzel ist ein eigener Teil am Ende aus 2 bis 6 Grossbuchstaben: «Stadt X, Amt Y (ABC)». Folgt noch
//     ein Name, gehört es dazu: «Muster (IT) Services». Ist alles gross geschrieben, ist keines erkennbar.
//   - Ein bekannter Ort oder Kanton nach einer Rechtsform ist der Standort: «Muster AG (Bern)».
//   - Alles andere gehört zum Namen: «Stadt X – Amt Y» und «Stadt X (Amt Z)» sind zwei Arbeitgeber.
func firmaTeile(firma string) (f firmenname) {
	gemischt := firma != strings.ToUpper(firma)
	rechtsform := false
	for _, teil := range firmaTrenner.Split(firma, -1) {
		n := normal(teil)
		if len(f.woerter) > 0 && gemischt && !firmaZusaetze[n] && !(rechtsform && kantone[n]) &&
			firmaKuerzel.MatchString(strings.TrimSpace(teil)) {
			if kantone[n] { // «(BE)» nennt den Standort, auch ohne Rechtsform davor
				f.standort = append(f.standort, n)
			} else {
				f.kuerzel = append(f.kuerzel, n)
			}
			continue
		}
		t := strings.Fields(n)
		erstes := true
		for i, w := range t {
			if rechtsform && len(f.woerter) > 0 && (i == 0 || rechtsformen[t[i-1]]) && istFirmenort(t[i:]) {
				f.standort = append(f.standort, t[i:]...)
				break
			}
			rechtsform = rechtsform || rechtsformen[w]
			if firmaZusaetze[w] {
				continue
			}
			if erstes && f.zweiter == 0 {
				f.zweiter = len(f.woerter)
			}
			erstes = false
			f.woerter = append(append(f.woerter, f.kuerzel...), zuerich(w))
			f.kuerzel = nil
		}
	}
	return f
}

func istFirmenort(w []string) bool {
	if w[0] == "stadt" || w[0] == "kanton" { // ein Arbeitgeber, kein Standort
		return false
	}
	stadt, _ := ortTeile(strings.Join(w, " "))
	return firmenorte[stadt] || kantone[stadt]
}

// FirmaKey ist der Hilfsschlüssel für «gleiche Firma»: ohne Rechtsform («AG», «GmbH», «SA», «Sàrl»,
// «Ltd», «Inc», «Holding», «Group», «Schweiz», «Switzerland», «(CH)») und ohne Ortszusatz am Ende
// (der Ort der Stelle), ohne Kürzel und Standort als Zusatz (siehe firmaTeile). Er allein genügt nicht:
// Merkmale.GleicheFirma vergleicht auch Kürzel, Standort und FirmaKeyVoll.
// Leer, wenn nichts übrig bleibt: dann gibt es keine unscharfe Zusammenlegung.
func FirmaKey(firma, ort string) string {
	return ohneOrt(firmaTeile(firma).woerter, ort)
}

// FirmaKeyVoll ist wie FirmaKey, aber mit Kürzel und Standort. Er beginnt mit demselben Wort wie FirmaKey.
func FirmaKeyVoll(firma, ort string) string {
	var w []string
	for _, t := range strings.Fields(normal(firma)) {
		if !firmaZusaetze[t] {
			w = append(w, zuerich(t))
		}
	}
	return ohneOrt(w, ort)
}

// ohneOrt fügt die Wörter zusammen und lässt den Ort der Stelle am Ende weg.
func ohneOrt(w []string, ort string) string {
	stadt, _ := ortTeile(ort)
	if o := strings.Fields(stadt); len(o) > 0 && len(w) > len(o) && strings.Join(w[len(w)-len(o):], " ") == stadt {
		w = w[:len(w)-len(o)]
	}
	return strings.Join(w, " ")
}

// zuerich schreibt «zurich» wie «zuerich» (Zürich nach normal()), damit beide Schreibweisen gleich sind.
func zuerich(wort string) string {
	if wort == "zurich" {
		return "zuerich"
	}
	return wort
}

// ortTeile trennt den Ort in Ortsname und Kanton («8000 Zürich, ZH» wird «zuerich», «zh»).
// Postleitzahl, «Kanton», «Schweiz» und ein vorangestelltes «Stadt» fallen weg; «Zurich» ist «Zürich».
func ortTeile(ort string) (stadt, kanton string) {
	var w []string
	for _, t := range strings.Fields(normal(ort)) {
		switch {
		case nurZiffern(t) && len(t) >= 4:
		case t == "kanton" || t == "schweiz" || t == "switzerland" || t == "ch":
		default:
			w = append(w, zuerich(t))
		}
	}
	// «Stadt Zürich» ist Zürich.
	if len(w) > 1 && w[0] == "stadt" {
		w = w[1:]
	}
	if n := len(w); n > 1 && kantone[w[n-1]] {
		kanton, w = w[n-1], w[:n-1]
	}
	return strings.Join(w, " "), kanton
}

// persoenlicheParameter wechseln pro Mail oder gehören einer Person (Job-Alerts): sie gehören weder
// in die Fund-Adresse noch in die Datenbank.
var persoenlicheParameter = wortMenge("gclid", "fbclid", "hash", "profile-id", "uid", "mid", "reference-date")

// istTracking sagt, ob ein Abfrageparameter entfernt wird: utm_*, die persönlichen Parameter und bei
// jobs.ch «pid». Bei anderen Hosts kann «pid» die Stelle bestimmen und bleibt.
func istTracking(host, name string) bool {
	l := strings.ToLower(name)
	return strings.HasPrefix(l, "utm_") || persoenlicheParameter[l] || l == "pid" && hostGehoertZu(host, "jobs.ch")
}

// inseratNummer ist die Nummer im Pfad einer Detailseite von jobs.ch: Ziffern oder eine UUID.
var inseratNummer = regexp.MustCompile(`(?i)/detail/(\d+|[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})(?:/|$)`)

// inseratPrefix beginnt den AdresseKey eines Inserats mit Nummer. Andere Schlüssel haben nach dem Host
// immer «/» oder «?», nie «#».
const inseratPrefix = "jobs.ch#"

// IstInseratKey sagt, ob ein AdresseKey für genau ein Inserat steht (jobs.ch mit Nummer).
func IstInseratKey(key string) bool { return strings.HasPrefix(key, inseratPrefix) }

// AdresseBereinigen entfernt Tracking- und persönliche Parameter (utm_*, gclid, fbclid, hash, profile-id,
// uid, mid, reference-date, bei jobs.ch auch pid) aus der Adresse. Der Rest bleibt unverändert, auch die Reihenfolge der
// übrigen Parameter. Was keine http-Adresse ist, kommt unverändert zurück.
func AdresseBereinigen(roh string) string {
	roh = strings.TrimSpace(roh)
	u, err := url.Parse(roh)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery == "" {
		return roh
	}
	var bleibt []string
	for _, teil := range strings.Split(u.RawQuery, "&") {
		name, _, _ := strings.Cut(teil, "=")
		if n, err := url.QueryUnescape(name); err != nil || !istTracking(u.Hostname(), n) {
			if teil != "" {
				bleibt = append(bleibt, teil)
			}
		}
	}
	u.RawQuery = strings.Join(bleibt, "&")
	return u.String()
}

// AdresseKey bereinigt eine Fund-Adresse: ohne Tracking- und persönliche Parameter (siehe
// AdresseBereinigen), Fragment, abschliessenden Schrägstrich, Gross/Klein beim Host und ohne
// http/https. Eine Detailseite von jobs.ch mit Inserat-Nummer ergibt nur diese Nummer, egal unter
// welcher Sprache oder Unterdomäne (siehe IstInseratKey). Leer, wenn es keine brauchbare Stellenadresse ist (keine http-Adresse, oder nur eine
// Startseite).
func AdresseKey(roh string) string {
	u, err := url.Parse(strings.TrimSpace(roh))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	if hostGehoertZu(u.Hostname(), "jobs.ch") {
		if m := inseratNummer.FindStringSubmatch(u.Path); m != nil {
			return inseratPrefix + strings.ToLower(m[1])
		}
	}
	q := u.Query()
	for k := range q {
		if istTracking(u.Hostname(), k) {
			q.Del(k)
		}
	}
	pfad := strings.TrimRight(u.Path, "/")
	if pfad == "" && len(q) == 0 {
		return ""
	}
	s := strings.ToLower(u.Host) + pfad
	if len(q) > 0 {
		s += "?" + q.Encode()
	}
	return s
}

// Merkmale sind die bereinigten Teile einer Stelle, mit denen man Stellen vergleicht.
type Merkmale struct {
	Firma      string          // FirmaKey
	FirmaVoll  string          // FirmaKeyVoll
	Kuerzel    string          // Kürzel als Zusatz zur Firma («abc»), "" = keines
	Standort   string          // Ort als Zusatz zur Firma («Muster AG (Bern)»), "" = keiner
	mehrteilig bool            // der Name ohne Zusätze hat mehrere Teile («Stadt X, Amt Y»)
	Stadt      string          // Ort ohne Postleitzahl und Kanton
	Kanton     string          // "" = unbekannt
	Woerter    map[string]bool // Titel ohne Geschlecht, Pensum und Füllwörter
	Folge      []string        // dieselben Wörter in der Reihenfolge des Titels (mit Wiederholungen)
}

// NeueMerkmale bereinigt Firma, Titel und Ort.
func NeueMerkmale(firma, titel, ort string) Merkmale {
	stadt, kanton := ortTeile(ort)
	f := firmaTeile(firma)
	m := Merkmale{Firma: ohneOrt(f.woerter, ort), FirmaVoll: FirmaKeyVoll(firma, ort), Kuerzel: strings.Join(f.kuerzel, " "),
		Standort: strings.Join(f.standort, " "), Stadt: stadt, Kanton: kanton, Woerter: map[string]bool{}}
	m.mehrteilig = f.zweiter > 0 && len(strings.Fields(m.Firma)) > f.zweiter
	for _, t := range strings.Fields(normal(titel)) {
		if !titelFuellwoerter[t] {
			m.Woerter[t] = true
			m.Folge = append(m.Folge, t)
		}
	}
	return m
}

// TitelWoerter liefert die Wörter des bereinigten Titels, sortiert.
func (m Merkmale) TitelWoerter() []string {
	out := make([]string, 0, len(m.Woerter))
	for w := range m.Woerter {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

// titelAehnlichkeit ist der Jaccard-Wert der Wortmengen. 0, wenn ein Titel leer ist, oder wenn
// ein Unterschied eine Stufe («Senior»/«Junior») oder eine Zahl («Level 1»/«Level 2») betrifft.
func titelAehnlichkeit(a, b Merkmale) float64 {
	if len(a.Woerter) == 0 || len(b.Woerter) == 0 {
		return 0
	}
	gemeinsam := 0
	for w := range a.Woerter {
		if b.Woerter[w] {
			gemeinsam++
		}
	}
	unterschied := func(x, y map[string]bool) bool {
		for w := range x {
			if !y[w] && (titelStufen[w] || hatZiffer(w)) {
				return true
			}
		}
		return false
	}
	if unterschied(a.Woerter, b.Woerter) || unterschied(b.Woerter, a.Woerter) {
		return 0
	}
	return float64(gemeinsam) / float64(len(a.Woerter)+len(b.Woerter)-gemeinsam)
}

// ortGleich: gleicher Ort (Postleitzahl und Kanton zählen nur, wenn beide sie nennen), oder einer ist leer.
func ortGleich(a, b Merkmale) bool {
	if a.Stadt == "" || b.Stadt == "" {
		return true
	}
	return a.Stadt == b.Stadt && (a.Kanton == "" || b.Kanton == "" || a.Kanton == b.Kanton)
}

// GleicheStufe: keine Stufe oder Rolle (Senior, Praktikum, …) steht nur in einem der beiden Titel.
func (a Merkmale) GleicheStufe(b Merkmale) bool {
	for w := range titelStufen {
		if a.Woerter[w] != b.Woerter[w] {
			return false
		}
	}
	return true
}

// GleicheFirma gilt beim Speichern: der volle Name ist gleich, oder der Name ohne Zusätze ist gleich und
//   - die Kürzel sind gleich, oder eines fehlt und der Name hat mehrere Teile («Stadt X, Amt Y (ABC)»).
//     «Stadt X» und «Stadt X (ABC)» bleiben getrennt: ABC kann eines von vielen Ämtern sein.
//   - nennt ein Name einen Standort, haben beide Stellen denselben Ort. Fehlt der Ort, gilt der Standort.
func (a Merkmale) GleicheFirma(b Merkmale) bool {
	if a.Firma == "" || b.Firma == "" {
		return false
	}
	if a.FirmaVoll == b.FirmaVoll {
		return true
	}
	if a.Firma != b.Firma || a.Kuerzel != b.Kuerzel && (a.Kuerzel != "" && b.Kuerzel != "" || !a.mehrteilig && !b.mehrteilig) {
		return false
	}
	x, y := a.mitStandort(), b.mitStandort()
	return a.Standort == "" && b.Standort == "" || x.Stadt != "" && y.Stadt != "" && ortGleich(x, y)
}

// WohlGleicheFirma ist die lockere Fassung für die Paare, über die der Mensch entscheidet: gleicher Name ohne
// Zusätze, und weder Kürzel noch Standort widersprechen sich. Eine fehlende Angabe ist kein Widerspruch.
func (a Merkmale) WohlGleicheFirma(b Merkmale) bool {
	return a.GleicheFirma(b) || a.Firma != "" && a.Firma == b.Firma &&
		(a.Kuerzel == "" || b.Kuerzel == "" || a.Kuerzel == b.Kuerzel) &&
		(a.Standort == "" && b.Standort == "" || ortGleich(a.mitStandort(), b.mitStandort()))
}

// MitFirmaVon liefert a mit den Firmenangaben von b.
func (a Merkmale) MitFirmaVon(b Merkmale) Merkmale {
	a.Firma, a.FirmaVoll, a.Kuerzel, a.Standort, a.mehrteilig = b.Firma, b.FirmaVoll, b.Kuerzel, b.Standort, b.mehrteilig
	return a
}

// mitStandort: ohne Ort der Stelle gilt der Standort aus dem Firmennamen als Ort.
func (a Merkmale) mitStandort() Merkmale {
	if a.Stadt == "" {
		a.Stadt, a.Kanton = ortTeile(a.Standort)
	}
	return a
}

// GleicheStelle: gleiche Firma (nach Bereinigung, nie leer), ähnlicher Titel
// (SchwelleTitel) und gleicher oder leerer Ort.
func (a Merkmale) GleicheStelle(b Merkmale) bool {
	return a.GleicheFirma(b) && ortGleich(a, b) && titelAehnlichkeit(a, b) >= SchwelleTitel
}

// GleicheStelleAnGleicherAdresse: a und b wurden unter derselben bereinigten Adresse gefunden.
// Dann genügt eine nicht widersprechende Firma (gleich oder eine leer) und ein klar ähnlicher
// Titel (SchwelleTitelAdresse); der Ort darf abweichen.
func (a Merkmale) GleicheStelleAnGleicherAdresse(b Merkmale) bool {
	return (a.GleicheFirma(b) || a.Firma == "" || b.Firma == "") && titelAehnlichkeit(a, b) >= SchwelleTitelAdresse
}

// GleicheStelleBeiAdresse: a und b wurden unter derselben Adresse mit diesem AdresseKey gefunden.
// Steht er für ein Inserat mit Nummer, ist es dieselbe Stelle, auch wenn Titel, Ort oder Firma
// abweichen. Nur wenn weder die Firma noch ein einziges Wort im Titel übereinstimmt, war der Link wohl
// falsch zugeordnet. Bei jeder anderen Adresse gilt GleicheStelleAnGleicherAdresse.
func (a Merkmale) GleicheStelleBeiAdresse(b Merkmale, key string) bool {
	if !IstInseratKey(key) {
		return a.GleicheStelleAnGleicherAdresse(b)
	}
	if a.Firma == "" || b.Firma == "" || a.Firma == b.Firma || a.FirmaVoll == b.FirmaVoll {
		return true
	}
	for w := range a.Woerter {
		if b.Woerter[w] {
			return true
		}
	}
	return false
}
