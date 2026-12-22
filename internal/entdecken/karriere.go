package entdecken

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
)

// maxKarrierelinks: so viele Links der Startseite prüfen wir als Karriereseite.
const maxKarrierelinks = 3

var (
	ankerRegex = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>(.*?)</a>`)
	tagRegex   = regexp.MustCompile(`(?s)<[^>]*>`)
	// Wörter im Pfad oder im Linktext, die auf Stellen deuten.
	karriereWort = regexp.MustCompile(`(?i)karriere|career|stellenangebot|offene[-_ ]?stellen|stellen|vacanc|jobs?\b|arbeiten[-_ ]bei|work[-_ ]with[-_ ]us|join[-_ ]us`)
)

// karriereLinks sucht auf der Startseite Links, die nach einer Karriereseite
// aussehen: Pfad zuerst, dann Linktext. Nur dieselbe Firma (gleicher Host oder
// Unterhost wie jobs.beispiel.ch) und Links auf bekannte Bewerbungssysteme
// (firmen.IstPortal); die zählen auch ohne Stichwort, weil ein Link der
// Firmenseite dorthin fast sicher zu ihren Stellen führt.
// shortcut: reguläre Ausdrücke statt HTML-Parser; bei Problemen golang.org/x/net/html nehmen.
func karriereLinks(startseite string, body []byte) []string {
	basis, err := url.Parse(startseite)
	if err != nil {
		return nil
	}
	firma := hostSchluessel(startseite)
	var nachPfad, nachText []string
	gesehen := map[string]bool{basis.String(): true}
	for _, m := range ankerRegex.FindAllSubmatch(body, -1) {
		roh := strings.TrimSpace(html.UnescapeString(string(m[1]) + string(m[2])))
		if roh == "" || strings.HasPrefix(roh, "#") {
			continue
		}
		u, err := basis.Parse(roh)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		h := hostSchluessel(u.String())
		portal := firmen.IstPortal(u.Hostname())
		if h != firma && !strings.HasSuffix(h, "."+firma) && !portal {
			continue
		}
		u.Fragment = ""
		l := u.String()
		if gesehen[l] {
			continue
		}
		text := html.UnescapeString(tagRegex.ReplaceAllString(string(m[3]), " "))
		switch {
		case portal || karriereWort.MatchString(u.Path):
			gesehen[l] = true
			nachPfad = append(nachPfad, l)
		case karriereWort.MatchString(text):
			gesehen[l] = true
			nachText = append(nachText, l)
		}
	}
	alle := append(nachPfad, nachText...)
	if len(alle) > maxKarrierelinks {
		alle = alle[:maxKarrierelinks]
	}
	return alle
}
