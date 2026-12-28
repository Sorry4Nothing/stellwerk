package firmen

import (
	"bytes"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Seitenleser liest Stellen aus einer geladenen Seite oder einem Dokument
// (HTML oder PDF). Der Firmen-Adapter und die Firmenentdeckung
// benutzen beide dieselbe Umsetzung, damit «was ist eine Stelle» nur an einem
// Ort entschieden wird.
type Seitenleser interface {
	// Lesen liefert die Stellen, die in seite eindeutig stehen. q gibt Firma
	// (q.Name) und QuelleID vor; beide dürfen leer sein. Eine Stelle entsteht
	// nur mit Titel und Adresse; Ort, Pensum und Kontakt nur, wenn sie
	// ausdrücklich im Dokument stehen. Ist nichts eindeutig, kommt eine leere
	// Liste zurück. Lesen ruft nichts ab und prüft den HTTP-Status nicht.
	Lesen(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle
}

// StandardLeser versucht JSON-LD (JobPosting) zuerst, dann HTML, bei einem
// PDF den Text des PDF.
type StandardLeser struct {
	// Jetzt dient dazu, abgelaufene JSON-LD-Stellen wegzulassen (validThrough).
	// Leer: time.Now.
	Jetzt func() time.Time
}

// Lesen siehe Seitenleser. Sobald eine Seite JSON-LD-Stellen kennzeichnet,
// zählt nur das: sind alle abgelaufen, bleibt das Ergebnis leer und das
// HTML wird nicht doch noch gelesen.
func (l StandardLeser) Lesen(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle {
	if seite == nil {
		return nil
	}
	if istPDF(seite) {
		return pdfStellen(seite, q)
	}
	if postings := jobPostings(seite.Body); len(postings) > 0 {
		jetzt := time.Now
		if l.Jetzt != nil {
			jetzt = l.Jetzt
		}
		var stellen []model.NeueStelle
		for _, p := range postings {
			if s, ok := stelleAus(p, seite.URL, q, jetzt()); ok {
				s.Weg = wegAusPosting(p, s, seite, len(postings) == 1)
				stellen = append(stellen, s)
			}
		}
		return stellen
	}
	return htmlStellen(seite, q)
}

// istPDF erkennt ein PDF am Content-Type oder an %PDF- am Anfang.
func istPDF(seite *crawler.Antwort) bool {
	return bytes.HasPrefix(seite.Body, []byte("%PDF-")) || hatContentType(seite.ContentType, "application/pdf")
}

func hatContentType(kopf, typ string) bool {
	return len(kopf) >= len(typ) && bytes.EqualFold([]byte(kopf[:len(typ)]), []byte(typ))
}
