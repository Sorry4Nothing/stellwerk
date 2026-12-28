package firmen

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/jobseite"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// HTML ohne JSON-LD. Zwei Fälle, beide ohne zu raten:
//
//  1. Inserat: genau eine h1 als Titel und mindestens zwei Abschnitte eines
//     Inserats («Aufgaben», «Profil», ...). Die Adresse ist die der Seite.
//  2. Liste: Links auf Detailseiten, deren Linktext (oder die einzige
//     Überschrift der Karte, in der ein «Mehr erfahren» steht) eine
//     Stellenbezeichnung ist. Ergibt Einträge nur mit Titel und Adresse; der
//     Adapter liest dann die Detailseite.
//
// Menü, Kopf, Fuss und Seitenleisten werden vorher entfernt. Passt keiner der beiden
// Fälle, gibt es keine Stelle. Einstiegsseiten, Menüpunkte und Initiativbewerbungen sind
// nie eine (Paket jobseite). Sagt die Seite «keine offenen Stellen», gilt ein Listeneintrag
// erst, wenn seine Detailseite ein Inserat ist (siehe unbestaetigt).

const (
	maxHTMLTiefe = 500 // tiefer verschachtelte Teile verwerfen wir (Schutz vor Stapelüberlauf)
	maxListe     = 100 // so viele Einträge höchstens aus einer Liste
	inseratMin   = 200 // kürzer ist kein Inserat, sondern ein Rest ohne Inhalt
	maxKartenWeg = 4   // so viele Ebenen über einem Link suchen wir die Überschrift der Karte
)

var ausgeblendet = map[atom.Atom]bool{
	atom.Head: true, atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true,
	atom.Nav: true, atom.Footer: true, atom.Aside: true, atom.Form: true, atom.Svg: true,
	atom.Select: true, atom.Iframe: true,
}

var blockElement = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Li: true, atom.Ul: true, atom.Ol: true, atom.Tr: true,
	atom.Td: true, atom.Th: true, atom.Table: true, atom.Section: true, atom.Article: true,
	atom.Main: true, atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Pre: true,
	atom.Blockquote: true, atom.Header: true, atom.Address: true, atom.Figure: true, atom.Br: true,
	atom.Hr: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
}

// seitenText ist der sichtbare Text einer HTML-Seite, leer bei einem PDF oder einer unlesbaren Seite.
func seitenText(seite *crawler.Antwort) string {
	if istPDF(seite) {
		return ""
	}
	doc, _ := inhalt(seite)
	if doc == nil {
		return ""
	}
	return strings.Join(textZeilen(doc), "\n")
}

// htmlStellen: siehe oben. Gibt nichts zurück, wenn die Seite nicht lesbar ist.
func htmlStellen(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle {
	basis, err := url.Parse(seite.URL)
	if err != nil {
		return nil
	}
	doc, hatFormular := inhalt(seite)
	if doc == nil {
		return nil
	}
	zeilen := textZeilen(doc)
	if s, ok := inserat(doc, zeilen, seite.URL, q); ok && !jobseite.KeineStelle(s.Titel, s.Text) &&
		(!jobseite.SagtKeineOffene(s.Text) || jobseite.EigenerInhalt(s.Text)) {
		// Eine Einstiegsseite mit eigenen Abschnitten: die verlinkten Stellen gehen vor.
		if jobseite.WegweiserTitel(s.Titel) {
			if l := liste(doc, basis, q); len(l) > 0 {
				return l
			}
		}
		s.Weg = wegWaehlen(s.Text, angabenAus(doc, basis, hatFormular), seite.URL)
		return []model.NeueStelle{s}
	}
	return liste(doc, basis, q)
}

// bereinigen wirft Menü, Kopf, Fuss, Skripte usw. weg. Ein header zählt nur
// innerhalb von main oder article zum Inhalt.
func bereinigen(n *xhtml.Node, imInhalt bool, tiefe int) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == xhtml.ElementNode && (tiefe > maxHTMLTiefe || ausblenden(c, imInhalt)) {
			n.RemoveChild(c)
		} else {
			bereinigen(c, imInhalt || c.DataAtom == atom.Main || c.DataAtom == atom.Article, tiefe+1)
		}
		c = next
	}
}

func ausblenden(n *xhtml.Node, imInhalt bool) bool {
	if ausgeblendet[n.DataAtom] {
		return true
	}
	switch attr(n, "role") {
	case "navigation", "contentinfo", "complementary", "search":
		return true
	case "banner":
		return !imInhalt
	}
	return n.DataAtom == atom.Header && !imInhalt
}

func attr(n *xhtml.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// textZeilen liefert den sichtbaren Text, eine Zeile pro Block.
func textZeilen(n *xhtml.Node) []string {
	var sb strings.Builder
	var gehe func(*xhtml.Node)
	gehe = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			sb.WriteString(n.Data)
			return
		}
		block := n.Type == xhtml.ElementNode && blockElement[n.DataAtom]
		if block {
			sb.WriteByte('\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			gehe(c)
		}
		if block {
			sb.WriteByte('\n')
		}
	}
	gehe(n)
	var zeilen []string
	for _, z := range strings.Split(sb.String(), "\n") {
		if z = strings.Join(strings.Fields(z), " "); z != "" {
			zeilen = append(zeilen, z)
		}
	}
	return zeilen
}

// knotenText ist der Text eines Knotens in einer Zeile.
func knotenText(n *xhtml.Node) string {
	return strings.Join(textZeilen(n), " ")
}

// alle sammelt die passenden Knoten unterhalb von n in Dokumentreihenfolge.
func alle(n *xhtml.Node, passt func(*xhtml.Node) bool) []*xhtml.Node {
	var r []*xhtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && passt(c) {
			r = append(r, c)
		}
		r = append(r, alle(c, passt)...)
	}
	return r
}

func istUeberschrift(n *xhtml.Node) bool {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return true
	}
	return false
}

// inserat: Fall 1.
func inserat(doc *xhtml.Node, zeilen []string, adresse string, q model.Quelle) (model.NeueStelle, bool) {
	h1 := alle(doc, func(n *xhtml.Node) bool { return n.DataAtom == atom.H1 })
	if len(h1) != 1 || abschnitte(zeilen) < 2 {
		return model.NeueStelle{}, false
	}
	titel := knotenText(h1[0])
	if !plausibelerTitel(titel) {
		return model.NeueStelle{}, false
	}
	return stelleAusZeilen(titel, adresse, zeilen, q), true
}

// inseratZu: Fall 1 für eine Seite, deren Stelle wir schon aus der Liste kennen. Eine Überschrift muss zum Titel
// passen; dafür darf es mehrere h1 geben und die Abschnitte dürfen anders heissen.
func inseratZu(seite *crawler.Antwort, q model.Quelle, titel string) (model.NeueStelle, bool) {
	basis, err := url.Parse(seite.URL)
	if err != nil || istPDF(seite) {
		return model.NeueStelle{}, false
	}
	doc, hatFormular := inhalt(seite)
	if doc == nil || !slices.ContainsFunc(alle(doc, istUeberschrift), func(n *xhtml.Node) bool { return titelPasst(knotenText(n), titel) }) {
		return model.NeueStelle{}, false
	}
	s := stelleAusZeilen(titel, seite.URL, textZeilen(doc), q)
	if utf8.RuneCountInString(s.Text) < inseratMin || !jobseite.WieInserat(titel, s.Text) {
		return model.NeueStelle{}, false
	}
	s.Weg = wegWaehlen(s.Text, angabenAus(doc, basis, hatFormular), seite.URL)
	return s, true
}

// titelPasst: gleiche Stelle nach model.Merkmale, oder der eine Titel steht bei gleicher Stufe ganz im anderen
// («Köchin» und «Köchin (Ref. 12), Musterstadt»).
func titelPasst(a, b string) bool {
	x, y := normalTitel(a), normalTitel(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	m, n := model.NeueMerkmale("", a, ""), model.NeueMerkmale("", b, "")
	if len(strings.Fields(x)) >= 2 && strings.Contains(y, x) && m.GleicheStufe(n) {
		return true
	}
	return x != "" && (x == y || m.GleicheStelleAnGleicherAdresse(n))
}

// linksMitBase macht die Links absolut, wenn die Seite ein <base href> hat.
func linksMitBase(doc *xhtml.Node, adresse string) {
	basis, err := url.Parse(adresse)
	base := alle(doc, func(n *xhtml.Node) bool { return n.DataAtom == atom.Base && attr(n, "href") != "" })
	if err != nil || len(base) == 0 {
		return
	}
	ab := mitBase(basis, attr(base[0], "href"))
	for _, a := range alle(doc, istLink) {
		for i, x := range a.Attr {
			if x.Key != "href" || strings.HasPrefix(strings.TrimSpace(x.Val), "#") {
				continue
			}
			if u, err := ab.Parse(strings.TrimSpace(x.Val)); err == nil {
				a.Attr[i].Val = u.String()
			}
		}
	}
}

// ziel löst den href eines Links auf. nil: kein Link auf eine Webseite.
func ziel(basis *url.URL, a *xhtml.Node) *url.URL {
	href := strings.TrimSpace(attr(a, "href"))
	if href == "" || strings.HasPrefix(href, "#") {
		return nil
	}
	u, err := basis.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	u.Fragment = ""
	return u
}

func istLink(n *xhtml.Node) bool { return n.DataAtom == atom.A && attr(n, "href") != "" }

// liste: Fall 2.
func liste(doc *xhtml.Node, basis *url.URL, q model.Quelle) []model.NeueStelle {
	gesehen := map[string]bool{}
	var stellen []model.NeueStelle
	for _, a := range alle(doc, istLink) {
		u := ziel(basis, a)
		if u == nil || !darfFolgen(basis, u) || (u.Path == basis.Path && strings.EqualFold(u.Host, basis.Host)) {
			continue // fremder Host, oder dieselbe Seite mit anderem Filter
		}
		titel, ok := linkTitel(a, basis)
		if !ok || jobseite.WegweiserTitel(titel) || jobseite.IstInitiativ(titel, u.String()) || (!stellenPfad.MatchString(u.Path) && !markerStelle.MatchString(titel)) {
			continue
		}
		adresse := u.String()
		if gesehen[adresse] {
			continue
		}
		gesehen[adresse] = true
		min, max := pensum([]string{titel})
		stellen = append(stellen, model.NeueStelle{
			Titel: kuerzen(titel, 300), Firma: q.Name, PensumMin: min, PensumMax: max, URL: adresse, QuelleID: q.ID,
		})
		if len(stellen) == maxListe {
			break
		}
	}
	return stellen
}

// linkTitel: die Stellenbezeichnung zu einem Link, oder ok=false.
func linkTitel(a *xhtml.Node, basis *url.URL) (string, bool) {
	if k := alle(a, istUeberschrift); len(k) > 1 {
		return "", false
	} else if len(k) == 1 {
		t := knotenText(k[0])
		return t, plausibelerTitel(t)
	}
	t := knotenText(a)
	if plausibelerTitel(t) {
		return t, true
	}
	if !generisch[normalTitel(t)] {
		return "", false
	}
	// «Mehr erfahren» o. ä.: gilt die einzige Überschrift der Karte, wenn die
	// Karte genau ein Link-Ziel hat.
	for anc, i := a.Parent, 0; anc != nil && anc.Type == xhtml.ElementNode && i < maxKartenWeg; anc, i = anc.Parent, i+1 {
		k := alle(anc, istUeberschrift)
		if len(k) == 0 {
			continue
		}
		ziele := map[string]bool{}
		for _, l := range alle(anc, istLink) {
			if u := ziel(basis, l); u != nil {
				ziele[u.String()] = true
			}
		}
		if len(k) != 1 || len(ziele) != 1 {
			return "", false
		}
		t := knotenText(k[0])
		return t, plausibelerTitel(t)
	}
	return "", false
}
