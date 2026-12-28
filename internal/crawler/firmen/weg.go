package firmen

import (
	"bytes"
	"html"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Bewerbungsweg einer Stelle: nur, was auf der Stellenseite selbst steht. Adressen werden nie
// zusammengesetzt oder aus «jobs (at) firma» erraten.

// bewerbenText sind Linktexte, die zum Bewerbungsformular führen (verglichen nach normalTitel).
var bewerbenText = map[string]bool{
	"jetzt bewerben": true, "bewerben": true, "online bewerben": true, "jetzt online bewerben": true,
	"direkt bewerben": true, "hier bewerben": true, "jetzt hier bewerben": true, "zur bewerbung": true,
	"bewerbung starten": true, "online-bewerbung": true, "onlinebewerbung": true, "bewerbungsformular": true,
	"zum bewerbungsformular": true, "auf diese stelle bewerben": true, "für diese stelle bewerben": true,
	"apply": true, "apply now": true, "apply online": true, "apply for this job": true,
}

// seitenAngaben ist, was eine Stellenseite zum Bewerben hergibt.
type seitenAngaben struct {
	mails     []string // mailto-Links im Inhalt
	bewerben  []string // mailto-Links mit «Jetzt bewerben»
	formulare []string // verschiedene Formular-Adressen
}

// angabenAus liest die Links im Inhalt einer Stellenseite. doc ist schon bereinigt (ohne Menü, Fuss und
// Seitenleiste). hatFormular: auf der Seite steht ein Formular mit Datei-Upload.
// shortcut: ein «Jetzt bewerben» in einer Seitenleiste (aside) zählt nicht, dort stehen oft andere Stellen;
// lockern, wenn viele Firmenseiten ihren Knopf nur dort haben.
func angabenAus(doc *xhtml.Node, basis *url.URL, hatFormular bool) seitenAngaben {
	var a seitenAngaben
	for _, l := range alle(doc, istLink) {
		href := strings.TrimSpace(attr(l, "href"))
		bewerben := bewerbenText[normalTitel(knotenText(l))]
		if m := mailtoAdresse(href); m != "" {
			a.mails = append(a.mails, m)
			if bewerben {
				a.bewerben = append(a.bewerben, m)
			}
			continue
		}
		if !bewerben {
			continue
		}
		u := ziel(basis, l)
		if strings.HasPrefix(href, "#") && (hatFormular || IstPortal(basis.Hostname())) {
			s := *basis // Sprungmarke auf das Formular derselben Seite
			s.Fragment = ""
			u = &s
		}
		if u == nil || u.Scheme != "https" || !darfFolgen(basis, u) {
			continue
		}
		if s := u.String(); !enthalten(a.formulare, s) {
			a.formulare = append(a.formulare, s)
		}
	}
	return a
}

// mailtoAdresse holt die eine Adresse aus einem mailto-Link. Leer bei mehreren Empfängern.
func mailtoAdresse(href string) string {
	if len(href) < 7 || !strings.EqualFold(href[:7], "mailto:") {
		return ""
	}
	roh, _, _ := strings.Cut(href[7:], "?")
	m, err := url.PathUnescape(roh)
	if m = strings.TrimSpace(m); err != nil || !model.MailGueltig(m) {
		return ""
	}
	return strings.ToLower(m)
}

// wegWaehlen: eine als Bewerbungsadresse bezeichnete Mail vor dem Formular, das Formular vor einer Adresse
// ohne Bezeichnung (oft nur für Fragen). Mehrere gleichwertige ergeben nichts.
func wegWaehlen(text string, a seitenAngaben, fundstelle string) model.Bewerbungsweg {
	mail, bezeichnet := "", false
	switch len(eindeutig(a.bewerben)) {
	case 0:
		mail, bezeichnet = model.BewerbungsMail(text, a.mails...)
	case 1:
		mail, bezeichnet = a.bewerben[0], true
	}
	w := model.Bewerbungsweg{Fundstelle: fundstelle, AusInserat: true}
	switch {
	case bezeichnet:
		w.Art, w.Adresse = model.WegMail, mail
	case len(a.formulare) == 1:
		w.Art, w.Adresse = model.WegFormular, a.formulare[0]
	case mail != "" && len(a.formulare) == 0:
		w.Art, w.Adresse = model.WegMail, mail
	default:
		return model.Bewerbungsweg{}
	}
	return w
}

func eindeutig(l []string) []string {
	var aus []string
	for _, s := range l {
		if !enthalten(aus, s) {
			aus = append(aus, s)
		}
	}
	return aus
}

var mailtoRoh = regexp.MustCompile(`(?i)mailto:[^"'\s<>]+`)

// wegAusPosting bestimmt den Weg zu einem JobPosting. einzig: die Seite kennzeichnet nur diese eine Stelle;
// nur dann gehören auch die Links der Seite sicher zu ihr.
func wegAusPosting(p map[string]any, s model.NeueStelle, seite *crawler.Antwort, einzig bool) model.Bewerbungsweg {
	basis, err := url.Parse(seite.URL)
	if err != nil {
		return model.Bewerbungsweg{}
	}
	text := s.Text
	var a seitenAngaben
	if einzig && model.AdresseKey(s.URL) == model.AdresseKey(seite.URL) {
		if doc, hatFormular := inhalt(seite); doc != nil {
			a = angabenAus(doc, basis, hatFormular)
			text += "\n" + strings.Join(textZeilen(doc), "\n")
		}
	}
	for _, m := range mailtoRoh.FindAllString(html.UnescapeString(feld(p["description"])), -1) {
		if m = mailtoAdresse(m); m != "" {
			a.mails = append(a.mails, m)
		}
	}
	for _, k := range alsListe(p["applicationContact"]) {
		if o, ok := k.(map[string]any); ok {
			a.mails = append(a.mails, strings.TrimPrefix(feld(o["email"]), "mailto:"))
		}
	}
	// directApply: Google meint damit, dass man sich unter der Adresse der Stelle direkt bewirbt.
	if direkt, _ := p["directApply"].(bool); direkt && len(a.formulare) == 0 {
		if u, err := url.Parse(s.URL); err == nil && u.Scheme == "https" && darfFolgen(basis, u) {
			a.formulare = []string{s.URL}
		}
	}
	return wegWaehlen(text, a, seite.URL)
}

// inhalt liest eine Seite und wirft Menü, Fuss, Skripte usw. weg. nil: nicht lesbar.
func inhalt(seite *crawler.Antwort) (doc *xhtml.Node, hatFormular bool) {
	doc = lesbar(seite)
	if doc == nil {
		return nil, false
	}
	hatFormular = len(alle(doc, func(n *xhtml.Node) bool {
		return n.DataAtom == atom.Input && strings.EqualFold(attr(n, "type"), "file")
	})) > 0
	bereinigen(doc, false, 0)
	return doc, hatFormular
}

// lesbar liest eine HTML-Seite ohne Skripte und ohne übermässig tief verschachtelte Teile, aber mit Kopf und Fuss.
func lesbar(seite *crawler.Antwort) *xhtml.Node {
	r, err := charset.NewReader(bytes.NewReader(seite.Body), seite.ContentType)
	if err != nil {
		return nil
	}
	doc, err := xhtml.Parse(r)
	if err != nil {
		return nil
	}
	ohneSkripte(doc, 0)
	linksMitBase(doc, seite.URL)
	return doc
}

func ohneSkripte(n *xhtml.Node, tiefe int) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case tiefe > maxHTMLTiefe, c.DataAtom == atom.Script, c.DataAtom == atom.Style, c.DataAtom == atom.Noscript, c.DataAtom == atom.Template:
			n.RemoveChild(c)
		default:
			ohneSkripte(c, tiefe+1)
		}
		c = next
	}
}

var (
	rolleAllgemein = regexp.MustCompile(`^(?:info|kontakt|contact|office|mail|hello|hallo|empfang|welcome|personal|hr|sekretariat|verwaltung|administration)$`)
	kontaktWort    = regexp.MustCompile(`(?i)kontakt|contact|impressum|imprint`)
)

// AllgemeineMail sucht auf einer Seite der Firma die Adresse, an die man eine Bewerbung ohne Inserat-Angabe
// schicken könnte: zuerst eine Bewerbungsadresse (bewerbung@, jobs@), dann eine allgemeine (info@, kontakt@).
// Sie muss zum Host der Firma gehören. Gibt es davon mehrere, ist das Ergebnis leer. Mit auchEinzelne gilt auch
// die einzige Adresse der Seite, egal wie sie heisst (kleine Firmen mit Adresse bei einem Mail-Anbieter).
func AllgemeineMail(seite *crawler.Antwort, firmaHost string, auchEinzelne bool) string {
	if seite == nil || istPDF(seite) {
		return ""
	}
	doc := lesbar(seite)
	if doc == nil {
		return ""
	}
	var links []string
	for _, l := range alle(doc, istLink) {
		links = append(links, mailtoAdresse(strings.TrimSpace(attr(l, "href"))))
	}
	alleMails := model.MailsImText(strings.Join(textZeilen(doc), "\n") + "\n" + strings.Join(links, "\n"))
	var bewerbung, allgemein []string
	for _, m := range alleMails {
		name, host, _ := strings.Cut(m, "@")
		switch {
		case !gleicheDomain(host, firmaHost):
		case model.IstBewerbungsadresse(m):
			bewerbung = append(bewerbung, m)
		case rolleAllgemein.MatchString(name):
			allgemein = append(allgemein, m)
		}
	}
	switch {
	case len(bewerbung) == 1:
		return bewerbung[0]
	case len(bewerbung) == 0 && len(allgemein) == 1:
		return allgemein[0]
	case auchEinzelne && len(alleMails) == 1:
		return alleMails[0]
	}
	return ""
}

// gleicheDomain: a und b sind gleich, oder das eine ist eine Unterdomäne des anderen. «www.» zählt nicht.
func gleicheDomain(a, b string) bool {
	a, b = strings.TrimPrefix(strings.ToLower(a), "www."), strings.TrimPrefix(strings.ToLower(b), "www.")
	return a != "" && b != "" && (a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a))
}

// KontaktLinks liefert höchstens zwei Links derselben Seite auf Kontakt oder Impressum.
func KontaktLinks(seite *crawler.Antwort) []string {
	basis, err := url.Parse(seite.URL)
	if err != nil || istPDF(seite) {
		return nil
	}
	doc := lesbar(seite)
	if doc == nil {
		return nil
	}
	var aus []string
	for _, l := range alle(doc, istLink) {
		u := ziel(basis, l)
		if u == nil || !strings.EqualFold(u.Host, basis.Host) || u.Path == basis.Path ||
			!(kontaktWort.MatchString(u.Path) || kontaktWort.MatchString(knotenText(l))) {
			continue
		}
		if s := u.String(); !enthalten(aus, s) {
			aus = append(aus, s)
		}
		if len(aus) == 2 {
			break
		}
	}
	return aus
}
