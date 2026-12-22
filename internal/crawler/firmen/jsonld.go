package firmen

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// shortcut: JSON-LD-Blöcke und Links werden mit regulären Ausdrücken gesucht,
// nicht mit einem HTML-Parser. Reicht für saubere Seiten; bei Problemen
// golang.org/x/net/html nehmen.
var ldBlock = regexp.MustCompile(`(?is)<script\b[^>]*type\s*=\s*["']?application/ld\+json["']?[^>]*>(.*?)</script>`)

const maxTiefe = 8 // verschachtelte JSON-LD-Objekte tiefer als das ignorieren wir

// jobPostings liefert alle JobPosting-Objekte einer Seite. Kaputtes JSON wird
// übersprungen.
func jobPostings(body []byte) []map[string]any {
	var out []map[string]any
	for _, m := range ldBlock.FindAllSubmatch(body, -1) {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(string(m[1]))), &v) != nil {
			continue
		}
		sammeln(v, 0, &out)
	}
	return out
}

// sammeln geht durch Arrays, @graph und verschachtelte Objekte.
func sammeln(v any, tiefe int, out *[]map[string]any) {
	if tiefe > maxTiefe {
		return
	}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			sammeln(e, tiefe+1, out)
		}
	case map[string]any:
		if istJobPosting(x["@type"]) {
			*out = append(*out, x)
			return
		}
		for _, e := range x {
			sammeln(e, tiefe+1, out)
		}
	}
}

// istJobPosting: @type ist ein Text oder eine Liste, auch "schema:JobPosting"
// oder "https://schema.org/JobPosting".
func istJobPosting(t any) bool {
	for _, s := range texte(t) {
		if i := strings.LastIndexAny(s, "/:"); i >= 0 {
			s = s[i+1:]
		}
		if s == "JobPosting" {
			return true
		}
	}
	return false
}

// texte macht aus einem JSON-Wert (Text oder Liste von Texten) eine Liste.
func texte(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var r []string
		for _, e := range x {
			r = append(r, texte(e)...)
		}
		return r
	}
	return nil
}

// feld liest einen Text oder, bei einem Objekt, dessen Feld "name".
func feld(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		return feld(x["name"])
	}
	return ""
}

// alsListe packt ein einzelnes Objekt in eine Liste.
func alsListe(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	if v == nil {
		return nil
	}
	return []any{v}
}

// stelleAus bildet ein JobPosting auf NeueStelle ab. ok=false: überspringen
// (ohne Titel oder abgelaufen).
func stelleAus(p map[string]any, seitenURL string, q model.Quelle, jetzt time.Time) (model.NeueStelle, bool) {
	titel := kuerzen(feld(p["title"]), 300)
	if titel == "" || abgelaufen(p["validThrough"], jetzt) {
		return model.NeueStelle{}, false
	}
	firma := kuerzen(feld(p["hiringOrganization"]), 200)
	if firma == "" {
		firma = q.Name
	}
	text := kuerzen(reinerText(feld(p["description"])), 50000)
	min, max := pensum(append(texte(p["workHours"]), titel, strings.Join(texte(p["employmentType"]), " "), text))
	return model.NeueStelle{
		Titel:         titel,
		Firma:         firma,
		IstVermittler: false,
		Ort:           kuerzen(ort(p["jobLocation"]), 200),
		PensumMin:     min,
		PensumMax:     max,
		Text:          text,
		Kontakt:       kuerzen(kontakt(p["applicationContact"]), 400),
		Bewerbungsweg: bewerbungsweg(p["directApply"]),
		URL:           stellenURL(p["url"], seitenURL),
		QuelleID:      q.ID,
	}, true
}

// stellenURL nimmt die url des Postings, wenn sie ein gültiger http(s)-Link
// ist (relative Adressen werden zur Seitenadresse aufgelöst), sonst die Seite.
func stellenURL(v any, seitenURL string) string {
	basis, err := url.Parse(seitenURL)
	if err != nil {
		return seitenURL
	}
	if s := feld(v); s != "" {
		if u, err := basis.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return u.String()
		}
	}
	return seitenURL
}

// abgelaufen: validThrough liegt in der Vergangenheit. Ein reines Datum gilt
// bis zum Ende dieses Tages. Unlesbare Angaben gelten als nicht abgelaufen.
func abgelaufen(v any, jetzt time.Time) bool {
	s := feld(v)
	if s == "" {
		return false
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return !t.Add(24 * time.Hour).After(jetzt)
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Before(jetzt)
		}
	}
	return false
}

// ort: jobLocation kann ein Objekt oder eine Liste sein, address ein Objekt
// oder ein Text. Mehrere Orte werden mit ", " verbunden.
func ort(v any) string {
	var orte []string
	for _, l := range alsListe(v) {
		m, ok := l.(map[string]any)
		if !ok {
			continue
		}
		var o string
		switch a := m["address"].(type) {
		case map[string]any:
			o = feld(a["addressLocality"])
		case string:
			o = strings.TrimSpace(a)
		}
		if o != "" && !enthalten(orte, o) {
			orte = append(orte, o)
		}
	}
	return strings.Join(orte, ", ")
}

func enthalten(l []string, s string) bool {
	for _, e := range l {
		if e == s {
			return true
		}
	}
	return false
}

// kontakt: E-Mail, sonst Adresse, sonst Name oder Telefon.
func kontakt(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		for _, k := range []string{"email", "url", "name", "telephone"} {
			if s := feld(x[k]); s != "" {
				return s
			}
		}
	}
	return ""
}

// bewerbungsweg: directApply=true heisst, man bewirbt sich direkt auf der Seite.
func bewerbungsweg(v any) string {
	if b, ok := v.(bool); ok && b {
		return "direkt über die Webseite"
	}
	return ""
}

var (
	pensumBereich = regexp.MustCompile(`(\d{1,3})\s*%?\s*(?:[-–—]|bis)\s*(\d{1,3})\s*%`)
	pensumEinzeln = regexp.MustCompile(`(\d{1,3})\s*%`)
)

// pensum sucht in den Quellen der Reihe nach (zuerst workHours, dann Titel,
// zuletzt Text) das erste Prozent-Muster. 0, 0 = unbekannt.
// shortcut: im Text kann ein Prozentwert auch etwas anderes meinen ("20%
// Rabatt"); der Vorfilter und die Prüfung von Hand fangen das auf.
func pensum(quellen []string) (int, int) {
	for _, s := range quellen {
		if m := pensumBereich.FindStringSubmatch(s); m != nil {
			a, b := prozent(m[1]), prozent(m[2])
			if a > b {
				a, b = b, a
			}
			if a > 0 {
				return a, b
			}
		}
		if m := pensumEinzeln.FindStringSubmatch(s); m != nil {
			if a := prozent(m[1]); a > 0 {
				return a, a
			}
		}
	}
	return 0, 0
}

// prozent gibt 0 zurück, wenn der Wert nicht zwischen 1 und 100 liegt.
func prozent(s string) int {
	n, _ := strconv.Atoi(s)
	if n < 1 || n > 100 {
		return 0
	}
	return n
}

var (
	blockTag  = regexp.MustCompile(`(?i)<\s*(?:br|/p|/div|/li|/h[1-6]|/tr|/ul|/ol)\b[^>]*>`)
	irgendTag = regexp.MustCompile(`(?s)<[^>]*>`)
)

// reinerText macht aus der HTML-Beschreibung einfachen Text: Absätze und
// Zeilenumbrüche bleiben als Zeilenumbruch, Tags fallen weg, Entitäten werden
// aufgelöst. Manche Seiten legen die Beschreibung mit maskierten Tags
// (&lt;p&gt;) ab; deshalb werden Entitäten vorher einmal aufgelöst.
func reinerText(s string) string {
	s = htmlEntitaeten(s)
	s = blockTag.ReplaceAllString(s, "\n")
	s = irgendTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	var zeilen []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			zeilen = append(zeilen, l)
		}
	}
	return strings.Join(zeilen, "\n")
}

// htmlEntitaeten löst Entitäten auf, aber nur wenn maskierte Tags (&lt;p&gt;) drin sind.
func htmlEntitaeten(s string) string {
	if strings.Contains(s, "&lt;") {
		return html.UnescapeString(s)
	}
	return s
}

// kuerzen schneidet an einer Zeichengrenze auf höchstens n Bytes.
func kuerzen(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
