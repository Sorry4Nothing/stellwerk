package model

import (
	"net/url"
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

// FirmaKey ist der Hilfsschlüssel für «gleiche Firma»: ohne Rechtsform («AG», «GmbH», «SA», «Sàrl»,
// «Ltd», «Inc», «Holding», «Group», «Schweiz», «Switzerland», «(CH)») und ohne Ortszusatz am Ende
// (der Ort der Stelle). Leer, wenn nichts übrig bleibt: dann gibt es keine unscharfe Zusammenlegung.
func FirmaKey(firma, ort string) string {
	var w []string
	for _, t := range strings.Fields(normal(firma)) {
		if !firmaZusaetze[t] {
			w = append(w, zuerich(t))
		}
	}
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

// istTracking sagt, ob ein Abfrageparameter entfernt wird: utm_* und die persönlichen Parameter.
func istTracking(name string) bool {
	l := strings.ToLower(name)
	return strings.HasPrefix(l, "utm_") || persoenlicheParameter[l]
}

// AdresseBereinigen entfernt Tracking- und persönliche Parameter (utm_*, gclid, fbclid, hash, profile-id,
// uid, mid, reference-date) aus der Adresse. Der Rest bleibt unverändert, auch die Reihenfolge der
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
		if n, err := url.QueryUnescape(name); err != nil || !istTracking(n) {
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
// http/https. Leer, wenn es keine brauchbare Stellenadresse ist (keine http-Adresse, oder nur eine
// Startseite).
func AdresseKey(roh string) string {
	u, err := url.Parse(strings.TrimSpace(roh))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	q := u.Query()
	for k := range q {
		if istTracking(k) {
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
	Firma   string          // FirmaKey
	Stadt   string          // Ort ohne Postleitzahl und Kanton
	Kanton  string          // "" = unbekannt
	Woerter map[string]bool // Titel ohne Geschlecht, Pensum und Füllwörter
	Folge   []string        // dieselben Wörter in der Reihenfolge des Titels (mit Wiederholungen)
}

// NeueMerkmale bereinigt Firma, Titel und Ort.
func NeueMerkmale(firma, titel, ort string) Merkmale {
	stadt, kanton := ortTeile(ort)
	m := Merkmale{Firma: FirmaKey(firma, ort), Stadt: stadt, Kanton: kanton, Woerter: map[string]bool{}}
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

// GleicheStelle: gleiche Firma (nach Bereinigung, nie leer), ähnlicher Titel
// (SchwelleTitel) und gleicher oder leerer Ort.
func (a Merkmale) GleicheStelle(b Merkmale) bool {
	return a.Firma != "" && a.Firma == b.Firma && ortGleich(a, b) && titelAehnlichkeit(a, b) >= SchwelleTitel
}

// GleicheStelleAnGleicherAdresse: a und b wurden unter derselben bereinigten Adresse gefunden.
// Dann genügt eine nicht widersprechende Firma (gleich oder eine leer) und ein klar ähnlicher
// Titel (SchwelleTitelAdresse); der Ort darf abweichen.
func (a Merkmale) GleicheStelleAnGleicherAdresse(b Merkmale) bool {
	return (a.Firma == b.Firma || a.Firma == "" || b.Firma == "") && titelAehnlichkeit(a, b) >= SchwelleTitelAdresse
}
