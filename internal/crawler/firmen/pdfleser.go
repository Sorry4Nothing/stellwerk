package firmen

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/ledongthuc/pdf"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// maxPDFSeiten: so viele Seiten lesen wir höchstens. Ein Inserat hat eine bis
// zwei; mehr ist eher ein Jahresbericht. Die Dateigrösse begrenzt der Client
// (5 MiB).
const maxPDFSeiten = 10

// pdfStellen liest ein PDF als ein Inserat: Titel steht in einer der ersten
// drei Zeilen (bevorzugt mit «(m/w/d)» oder Prozentangabe, sonst die erste),
// und mindestens zwei Abschnitte eines Inserats kommen vor. Die Adresse ist
// die des PDF. Sonst keine Stelle.
// shortcut: nur Text-PDFs. Gescannte Seiten (Bild) und PDFs, deren Schrift
// keine Zeichentabelle mitbringt, ergeben keinen Text und damit keine Stelle;
// OCR kommt nicht in Frage.
func pdfStellen(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle {
	zeilen, err := pdfZeilen(seite.Body)
	if err != nil || len(zeilen) == 0 || abschnitte(zeilen) < 2 {
		return nil
	}
	kopf := zeilen[:min(3, len(zeilen))]
	titel := ""
	for _, z := range kopf {
		if markerStelle.MatchString(z) && plausibelerTitel(z) {
			titel = z
			break
		}
	}
	if titel == "" && plausibelerTitel(kopf[0]) {
		titel = kopf[0]
	}
	if titel == "" {
		return nil
	}
	s := stelleAusZeilen(titel, seite.URL, zeilen, q)
	s.Weg = wegWaehlen(s.Text, seitenAngaben{}, seite.URL)
	return []model.NeueStelle{s}
}

// pdfZeilen liest den Text der ersten Seiten, eine Zeile pro Textzeile (nach
// der Höhe auf der Seite gruppiert). Ein defektes PDF gibt einen Fehler, nie
// einen Absturz.
func pdfZeilen(body []byte) (zeilen []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			zeilen, err = nil, fmt.Errorf("PDF nicht lesbar: %v", r)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	var gesamt int
	for i := 1; i <= min(r.NumPage(), maxPDFSeiten); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		var zeile strings.Builder
		var letzt pdf.Text
		haben := false
		fertig := func() {
			if z := strings.Join(strings.Fields(zeile.String()), " "); z != "" {
				zeilen = append(zeilen, z)
				gesamt += len(z)
			}
			zeile.Reset()
			haben = false
		}
		for _, t := range p.Content().Text {
			if haben && math.Abs(t.Y-letzt.Y) > math.Max(1, t.FontSize/3) {
				fertig()
			}
			// Lücke zwischen zwei Textstücken derselben Zeile: ein Leerzeichen.
			if haben && t.X-(letzt.X+letzt.W) > t.FontSize/10 {
				zeile.WriteByte(' ')
			}
			zeile.WriteString(t.S)
			letzt, haben = t, true
		}
		fertig()
		if gesamt > maxText {
			break
		}
	}
	return zeilen, nil
}
