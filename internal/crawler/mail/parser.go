package mail

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// LinkParser nimmt aus dem HTML einer Mail jeden Link auf eine Stellen-Detailseite und nimmt den
// Linktext als Titel.
//
// ACHTUNG: noch nicht an einer echten Job-Alert-Mail geprüft. Wie ein Job Alert aufgebaut ist,
// weiss niemand sicher; getestet ist er nur mit erfundenen Mails. Darum übernimmt er nur, was
// eindeutig erkennbar ist:
//   - Titel und Link: ein http(s)-Link, dessen Pfad ein Wort wie «job» oder «stelle» und danach
//     noch eine Angabe (die Kennung der Stelle) enthält; der Linktext ist der Titel.
//   - Pensum: nur, wenn im umgebenden Block (Tabellenzeile, Listenpunkt usw.) genau eine
//     Prozentangabe wie «80 - 100 %» steht und der Block nur diese eine Stelle enthält.
//   - Firma und Ort bleiben leer. Ohne bekannten Aufbau lässt sich nicht sagen, welcher Text
//     im Block die Firma und welcher der Ort ist.
//
// Der Link wird nie abgerufen. Reine Textmails ohne HTML liefern nichts.
type LinkParser struct{}

const (
	maxLinks  = 100
	maxTitel  = 200
	maxAdress = 2000
)

// detailWoerter sind Pfadstücke, die auf eine Stellenseite deuten. Geraten, nicht geprüft.
var detailWoerter = map[string]bool{
	"job": true, "jobs": true, "stelle": true, "stellen": true, "stellenangebot": true,
	"stellenangebote": true, "stelleninserat": true, "vacancy": true, "vacancies": true,
}

// Eine Prozentangabe wie «80 %», «60-80%» oder «80 bis 100 %».
var pensumMuster = regexp.MustCompile(`\b(\d{2,3})\s*(?:(?:-|–|bis)\s*(\d{2,3})\s*)?%`)

// Lesen liefert die Stellen einer Mail. Gleiche Links zählen einmal.
func (LinkParser) Lesen(m Mail) []model.NeueStelle {
	if m.HTML == "" {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(m.HTML))
	if err != nil {
		return nil
	}
	var links []*html.Node
	var sammeln func(*html.Node)
	sammeln = func(n *html.Node) {
		if len(links) >= maxLinks {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			if _, ok := stellenLink(n); ok {
				links = append(links, n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			sammeln(c)
		}
	}
	sammeln(doc)

	var stellen []model.NeueStelle
	gesehen := map[string]bool{}
	for _, a := range links {
		link, _ := stellenLink(a)
		titel := bereinigt(text(a))
		if gesehen[link] || utf8.RuneCountInString(titel) < 3 {
			continue
		}
		gesehen[link] = true
		if utf8.RuneCountInString(titel) > maxTitel {
			titel = string([]rune(titel)[:maxTitel])
		}
		s := model.NeueStelle{Titel: titel, URL: link}
		s.PensumMin, s.PensumMax = pensumImBlock(a, links)
		stellen = append(stellen, s)
	}
	return stellen
}

// stellenLink gibt die Adresse des Links zurück, wenn er auf eine Stellenseite deutet.
func stellenLink(a *html.Node) (string, bool) {
	var href string
	for _, at := range a.Attr {
		if at.Key == "href" {
			href = strings.TrimSpace(at.Val)
		}
	}
	if href == "" || len(href) > maxAdress {
		return "", false
	}
	u, err := url.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	teile := strings.Split(strings.Trim(strings.ToLower(u.Path), "/"), "/")
	for i, t := range teile {
		if detailWoerter[t] && i+1 < len(teile) && teile[i+1] != "" {
			return href, true
		}
	}
	return "", false
}

// pensumImBlock sucht den grössten Block um den Link, der keine andere Stelle enthält (nie
// body oder html), und liest daraus eine einzige Prozentangabe. Sonst 0, 0.
func pensumImBlock(a *html.Node, links []*html.Node) (min, max int) {
	var block *html.Node
	for n := a.Parent; n != nil && n.Data != "body" && n.Data != "html" && n.Type == html.ElementNode; n = n.Parent {
		if anzahlLinks(n, links) != 1 {
			break
		}
		block = n
	}
	if block == nil {
		return 0, 0
	}
	treffer := pensumMuster.FindAllStringSubmatch(bereinigt(text(block)), -1)
	if len(treffer) != 1 {
		return 0, 0
	}
	min, _ = strconv.Atoi(treffer[0][1])
	max = min
	if treffer[0][2] != "" {
		max, _ = strconv.Atoi(treffer[0][2])
	}
	if min < 10 || max > 100 || min > max {
		return 0, 0
	}
	return min, max
}

// anzahlLinks zählt, wie viele der Stellenlinks unter n liegen.
func anzahlLinks(n *html.Node, links []*html.Node) int {
	z := 0
	for _, l := range links {
		for p := l; p != nil; p = p.Parent {
			if p == n {
				z++
				break
			}
		}
	}
	return z
}

// text sammelt den sichtbaren Text unter n (ohne script und style).
func text(n *html.Node) string {
	var b strings.Builder
	var geh func(*html.Node)
	geh = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			geh(c)
		}
	}
	geh(n)
	return b.String()
}

func bereinigt(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
}
