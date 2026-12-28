package vorfilter

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// allgemeineWoerter sagen allein nichts über IT: «Galenischer Entwickler Pharma», «Facility Engineer».
// Stehen sie im Suchprofil, zählen sie bei einer Stelle ohne Text nur, wenn der Titel sonst nichts nennt.
var allgemeineWoerter = map[string]bool{
	"entwickler": true, "entwicklerin": true, "entwicklung": true, "engineer": true, "engineering": true,
	"developer": true, "development": true, "ingenieur": true, "ingenieurin": true, "techniker": true, "technikerin": true,
}

// fuellwoerter stehen neben dem Beruf, ohne ihn genauer zu machen.
var fuellwoerter = map[string]bool{
	"junior": true, "professional": true, "in": true, "innen": true, "m": true, "w": true, "d": true, "f": true, "x": true, "a": true, "und": true,
}

// itTitelZusatz: Titel, die ohne Inserat-Text klar IT sind, aber in ITTitelVorgabe fehlen.
var itTitelZusatz = []string{
	"Full Stack", "Full-Stack", "Front-End", "Front End", "Back-End", "Back End", "Web Developer", "Web Engineer", "Webentwickl", "Webdevelop",
	"App-Entwickl", "App Entwickl", "Applikationsentwickl", "Anwendungsentwickl", "Programmier", "System Engineer", "Systems Engineer",
	"Systemtechnik", "Systemadministrat", "System Administrator", "Applikationsingenieur", "Application Engineer",
	"Platform Engineer", "Security Engineer", "Network Engineer", "Network Operations", "Netzwerktechnik", "Netzwerkadmin", "Datenbank", "Database",
	"Firmware", "ABAP", "SAP Entwickl", "SAP-Entwickl", "SAP Consultant", "Kubernetes",
}

// TitelPasst sagt, ob der Titel allein zum Suchprofil passt: ein Stichwort oder ein IT-Begriff.
// Damit entscheidet der Vorfilter bei Stellen ohne Text, und Bewertung und Nachladen ordnen danach.
func TitelPasst(c config.Vorfilter, j model.Job) bool {
	var genau []string
	allgemein := false
	for _, s := range bereinigt(c.Stichworte) {
		if allgemeineWoerter[strings.ToLower(s)] {
			allgemein = true
		} else {
			genau = append(genau, s)
		}
	}
	return trifftITBegriff(j.Titel, genau) || istITStelle(c, j) || (!istLehre(j.Titel) && trifftITBegriff(j.Titel, itTitelZusatz)) ||
		(allgemein && nurAllgemein(j.Titel))
}

// nurAllgemein: «Entwickler/in 80–100 %» oder «Junior Developer (m/w/d)», ohne ein weiteres Wort.
func nurAllgemein(titel string) bool {
	treffer := false
	for _, w := range strings.FieldsFunc(strings.ToLower(titel), func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch {
		case allgemeineWoerter[w]:
			treffer = true
		case !fuellwoerter[w]:
			return false
		}
	}
	return treffer
}

var (
	// ortMitLand: «Mexico City (MX)», «Hyderabad (TG, IN)». Gruppe 1 der Ort, 2 eine Region, 3 das Land.
	ortMitLand = regexp.MustCompile(`([\p{L}'’.\- ]+?)\s*\(\s*(?:([\p{L}'’.\- ]+),\s*)?([A-Z]{2})\s*\)`)
	sprachwort = regexp.MustCompile(`(?i)\b(?:deutsch|german|französisch|french|italienisch|italian|englisch|english|spanisch|spanish)\b`)
)

// Länder, die nicht mit einem Kanton, einer Abkürzung (IT, AI, HR) oder einer Sprache (DE, FR) verwechselt werden.
// Alle anderen zählen nur mit Region («Milano (MI, IT)») oder nach einem Komma («…, Munich (DE)»).
// Liechtenstein fehlt mit Absicht: es liegt im Pendelgebiet.
const (
	landEindeutig = " US GB MX BR IN CN JP AU CA NL PL PT CZ SK HU RO BG RS UA TR IL AE ZA KR TW HK TH VN MY PH ID NZ IE DK SE NO FI CL PE AT "
	landMitOrt    = landEindeutig + "DE FR IT ES BE LU GR HR SG AR CO SI EE LT LV MT CY SA QA EG MA NG KE "
)

// auslandImTitel liest den Ort aus dem Titel, wenn er klar im Ausland liegt. Nennt der Titel auch
// einen Ort in der Schweiz («(Zurich, CH)»), gilt er nicht als Ausland.
func auslandImTitel(titel string) string {
	fund := ""
	for _, m := range ortMitLand.FindAllStringSubmatchIndex(titel, -1) {
		ort, land := strings.TrimSpace(titel[m[2]:m[3]]), titel[m[6]:m[7]]
		if land == "CH" || land == "LI" {
			return ""
		}
		davor := strings.TrimSpace(titel[:m[2]])
		mitRegion := m[4] >= 0
		getrennt := strings.HasSuffix(davor, ",") && !sprachwort.MatchString(ort)
		if strings.Contains(landEindeutig, " "+land+" ") || ((mitRegion || getrennt) && strings.Contains(landMitOrt, " "+land+" ")) {
			if fund == "" {
				fund = ort + " (" + land + ")"
			}
		}
	}
	return fund
}
