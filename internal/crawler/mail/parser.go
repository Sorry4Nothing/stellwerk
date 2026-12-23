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

// LinkParser liest die Stellen aus einer Job-Alert-Mail.
//
// Bekannter Aufbau (HTML, geprüft an einer Bestätigungsmail von jobs.ch): pro Stelle zwei Links auf
// dieselbe Detailseite, erst das Logo ohne Text, dann der Titel in fetter Schrift. Im nächsten
// Absatz mit der Klasse «body2» steht «Firma, Ort». Der Textteil der Mail hat dasselbe als Zeile
// «- Titel, Firma, Ort» mit dem Link in der Zeile darunter.
//
// Der tägliche Alert kann abweichen. Darum übernimmt der Parser nur, was eindeutig erkennbar ist:
//   - Titel und Link: ein http(s)-Link, dessen Pfad ein Wort wie «job» oder «stelle» und danach
//     noch eine Angabe (die Kennung der Stelle) enthält; der Linktext ist der Titel. Gleiche
//     Adressen (nach dem Bereinigen, siehe model.AdresseBereinigen) zählen einmal.
//   - Firma und Ort: nur aus dem Absatz «body2» direkt nach dem Titel, getrennt am letzten Komma.
//     Fehlt der Absatz oder das Komma, bleiben beide leer.
//   - Pensum: aus dem Titel, wenn dort genau eine Angabe steht («80%-100%», «(80–100 %)», «- 100%»).
//     Sonst aus dem umgebenden Block (Tabellenzeile, Listenpunkt usw.), wenn dort genau eine
//     Prozentangabe steht und der Block nur diese eine Stelle enthält.
//   - Liefert das HTML keine Stelle, wird der Textteil gelesen (nur der beschriebene Aufbau).
//
// Der Link wird nie abgerufen.
type LinkParser struct{}

const (
	maxLinks  = 200
	maxTitel  = 200
	maxAdress = 2000
	maxFirma  = 120
)

// detailWoerter sind Pfadstücke, die auf eine Stellenseite deuten.
var detailWoerter = map[string]bool{
	"job": true, "jobs": true, "stelle": true, "stellen": true, "stellenangebot": true,
	"stellenangebote": true, "stelleninserat": true, "vacancy": true, "vacancies": true,
}

// Eine Prozentangabe wie «80 %», «60-80%», «80%-100%» oder «80 bis 100 %».
var (
	pensumMuster = regexp.MustCompile(`\b(\d{2,3})\s*(?:(?:-|–|bis)\s*(\d{2,3})\s*)?%`)
	pensumTitel  = regexp.MustCompile(`\b(\d{2,3})(?:\s*%)?\s*(?:(?:-|–|—|bis)\s*(\d{2,3})\s*%|%)`)
)

// Lesen liefert die Stellen einer Mail.
func (LinkParser) Lesen(m Mail) []model.NeueStelle {
	if s := ausHTML(m.HTML); len(s) > 0 {
		return s
	}
	return ausText(m.Text)
}

type stellenLink struct {
	a    *html.Node
	link string
}

func ausHTML(h string) []model.NeueStelle {
	if h == "" {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(h))
	if err != nil {
		return nil
	}
	var links []stellenLink
	var sammeln func(*html.Node)
	sammeln = func(n *html.Node) {
		if len(links) >= maxLinks {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			if l, ok := linkVon(n); ok {
				links = append(links, stellenLink{n, l})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			sammeln(c)
		}
	}
	sammeln(doc)

	var stellen []model.NeueStelle
	gesehen := map[string]bool{}
	for _, l := range links {
		titel := bereinigt(text(l.a))
		// Das Logo hat keinen Text; sein Link zählt nicht, sonst fehlte der Titel-Link als Zweiter.
		if gesehen[l.link] || utf8.RuneCountInString(titel) < 3 {
			continue
		}
		gesehen[l.link] = true
		s := model.NeueStelle{Titel: kuerzen(titel, maxTitel), URL: l.link}
		s.Firma, s.Ort = firmaOrtNach(l.a)
		s.PensumMin, s.PensumMax = pensumAusTitel(titel)
		if s.PensumMin == 0 {
			s.PensumMin, s.PensumMax = pensumImBlock(l.a, links)
		}
		stellen = append(stellen, s)
	}
	return stellen
}

// ausText liest Zeilen der Form «- Titel, Firma, Ort» mit dem Link in der nächsten nicht leeren
// Zeile. Titel dürfen Kommas enthalten (von rechts getrennt); mit weniger als zwei Kommas bleibt
// die ganze Zeile der Titel und Firma und Ort leer. Ein Komma im Firmennamen lässt sich hier nicht
// vom Titel unterscheiden: der Namensanfang landet dann im Titel.
func ausText(t string) []model.NeueStelle {
	zeilen := strings.Split(strings.ReplaceAll(t, "\r", ""), "\n")
	var stellen []model.NeueStelle
	gesehen := map[string]bool{}
	for i := 0; i < len(zeilen) && len(stellen) < maxLinks; i++ {
		z := strings.TrimSpace(zeilen[i])
		kopf, ok := strings.CutPrefix(z, "- ")
		if !ok {
			continue
		}
		j := i + 1
		for j < len(zeilen) && strings.TrimSpace(zeilen[j]) == "" {
			j++
		}
		if j >= len(zeilen) {
			break
		}
		link, ok := adresse(strings.TrimSpace(zeilen[j]))
		kopf = bereinigt(kopf)
		if !ok || gesehen[link] || utf8.RuneCountInString(kopf) < 3 {
			continue
		}
		gesehen[link] = true
		s := model.NeueStelle{Titel: kopf, URL: link}
		if rest, ort, ok := letztesKomma(kopf); ok {
			if titel, firma, ok := letztesKomma(rest); ok && gueltigFirmaOrt(firma, ort) && utf8.RuneCountInString(titel) >= 3 {
				s.Titel, s.Firma, s.Ort = titel, firma, ort
			}
		}
		s.Titel = kuerzen(s.Titel, maxTitel)
		s.PensumMin, s.PensumMax = pensumAusTitel(s.Titel)
		stellen = append(stellen, s)
		i = j
	}
	return stellen
}

// linkVon gibt die bereinigte Adresse des Links zurück, wenn er auf eine Stellenseite deutet.
func linkVon(a *html.Node) (string, bool) {
	for _, at := range a.Attr {
		if at.Key == "href" {
			return adresse(strings.TrimSpace(at.Val))
		}
	}
	return "", false
}

// adresse prüft, ob href auf eine Stellenseite deutet, und gibt sie ohne persönliche und
// wechselnde Parameter zurück.
func adresse(href string) (string, bool) {
	if href == "" || len(href) > maxAdress || strings.ContainsAny(href, " \t") {
		return "", false
	}
	u, err := url.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	teile := strings.Split(strings.Trim(strings.ToLower(u.Path), "/"), "/")
	for i, t := range teile {
		if detailWoerter[t] && i+1 < len(teile) && teile[i+1] != "" {
			return model.AdresseBereinigen(href), true
		}
	}
	return "", false
}

// inline sind Elemente, die den Link nur umhüllen. Der Absatz mit «Firma, Ort» folgt auf den Block darüber.
var inline = map[string]bool{"b": true, "strong": true, "span": true, "em": true, "i": true, "font": true, "u": true}

// firmaOrtNach liest «Firma, Ort» aus dem Absatz mit der Klasse «body2», der direkt auf den Block
// mit dem Titel-Link folgt. Sonst leer.
func firmaOrtNach(a *html.Node) (firma, ort string) {
	n := a.Parent
	for n != nil && n.Type == html.ElementNode && inline[n.Data] {
		n = n.Parent
	}
	if n == nil || n.Type != html.ElementNode || n.Data == "body" || n.Data == "html" {
		return "", ""
	}
	s := n.NextSibling
	for s != nil && s.Type != html.ElementNode {
		s = s.NextSibling
	}
	if s == nil || !hatKlasse(s, "body2") {
		return "", ""
	}
	rest, ort, ok := letztesKomma(bereinigt(text(s)))
	if !ok || !gueltigFirmaOrt(rest, ort) {
		return "", ""
	}
	return rest, ort
}

func hatKlasse(n *html.Node, klasse string) bool {
	for _, at := range n.Attr {
		if at.Key == "class" {
			for _, k := range strings.Fields(at.Val) {
				if k == klasse {
					return true
				}
			}
		}
	}
	return false
}

// letztesKomma trennt s am letzten Komma in den Teil davor und den danach (je ohne Leerraum).
func letztesKomma(s string) (vorn, hinten string, ok bool) {
	i := strings.LastIndex(s, ",")
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), true
}

func gueltigFirmaOrt(firma, ort string) bool {
	return firma != "" && ort != "" && utf8.RuneCountInString(firma) <= maxFirma && utf8.RuneCountInString(ort) <= maxFirma
}

// pensumAusTitel liest das Pensum aus dem Titel, wenn dort genau eine Angabe steht. Sonst 0, 0.
func pensumAusTitel(titel string) (min, max int) {
	return pensumAusTreffern(pensumTitel.FindAllStringSubmatch(titel, -1))
}

func pensumAusTreffern(treffer [][]string) (min, max int) {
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

// pensumImBlock sucht den grössten Block um den Link, der keine andere Stelle enthält (nie
// body oder html), und liest daraus eine einzige Prozentangabe. Sonst 0, 0.
func pensumImBlock(a *html.Node, links []stellenLink) (min, max int) {
	var block *html.Node
	for n := a.Parent; n != nil && n.Data != "body" && n.Data != "html" && n.Type == html.ElementNode; n = n.Parent {
		if anzahlStellen(n, links) != 1 {
			break
		}
		block = n
	}
	if block == nil {
		return 0, 0
	}
	return pensumAusTreffern(pensumMuster.FindAllStringSubmatch(bereinigt(text(block)), -1))
}

// anzahlStellen zählt, wie viele verschiedene Stellenadressen unter n liegen.
func anzahlStellen(n *html.Node, links []stellenLink) int {
	adressen := map[string]bool{}
	for _, l := range links {
		for p := l.a; p != nil; p = p.Parent {
			if p == n {
				adressen[l.link] = true
				break
			}
		}
	}
	return len(adressen)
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

func kuerzen(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}

func bereinigt(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
}
