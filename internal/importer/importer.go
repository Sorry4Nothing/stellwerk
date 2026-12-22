// Paket importer liest eine Stellenliste als Markdown-Tabelle ein (die erste Datenquelle,
// bevor der Crawler läuft). Die Datei ist persönlich und liegt ausserhalb von Git.
package importer

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Zeile ist eine Stelle aus der Tabelle.
type Zeile struct {
	Match         *int
	Titel         string
	Firma         string
	IstVermittler bool
	Ort           string
	PensumMin     int
	PensumMax     int
	Passt         string
	Fehlt         string
	Status        model.Status
	URL           string
	BeworbenAm    *time.Time // optionale Spalte «Beworben am» (TT.MM.JJJJ)
}

// statusNamen übersetzt die Wörter der Liste in die Status der Datenbank.
var statusNamen = map[string]model.Status{
	"neu":         model.StatusGefunden,
	"gefunden":    model.StatusGefunden,
	"dossier":     model.StatusDossierBereit,
	"beworben":    model.StatusBeworben,
	"antwort":     model.StatusAntwort,
	"gespräch":    model.StatusGespraech,
	"zusage":      model.StatusZusage,
	"abgesagt":    model.StatusAbsage,
	"absage":      model.StatusAbsage,
	"passt nicht": model.StatusPasstNicht,
}

var (
	vermittlerHinweis = regexp.MustCompile(`(?i)\s*\((vermittler)\)`)
	zahlen            = regexp.MustCompile(`\d+`)
)

// Lesen liest alle Datenzeilen der ersten Tabelle, die eine Spalte «Stelle» hat.
// Zeilen, die nicht gelesen werden können, kommen als Fehler zurück; die übrigen
// werden trotzdem geliefert (ein Tippfehler soll nicht die ganze Liste blockieren).
func Lesen(r io.Reader) ([]Zeile, []error) {
	var (
		zeilen  []Zeile
		fehler  []error
		spalten map[string]int
	)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	nr := 0
	for sc.Scan() {
		nr++
		l := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(l, "|") {
			continue
		}
		zellen := teilen(l)
		if spalten == nil {
			// Kopfzeile: enthält die Spalte «Stelle».
			m := map[string]int{}
			for i, z := range zellen {
				m[strings.ToLower(z)] = i
			}
			if _, ok := m["stelle"]; ok {
				spalten = m
			}
			continue
		}
		if trennzeile(zellen) {
			continue
		}
		z, err := zeile(zellen, spalten)
		if err != nil {
			fehler = append(fehler, fmt.Errorf("Zeile %d: %w", nr, err))
			continue
		}
		zeilen = append(zeilen, z)
	}
	if err := sc.Err(); err != nil {
		fehler = append(fehler, err)
	}
	return zeilen, fehler
}

func teilen(l string) []string {
	l = strings.Trim(l, "|")
	teile := strings.Split(l, "|")
	for i := range teile {
		teile[i] = strings.TrimSpace(teile[i])
	}
	return teile
}

func trennzeile(zellen []string) bool {
	for _, z := range zellen {
		if strings.Trim(z, "-: ") != "" {
			return false
		}
	}
	return true
}

func zeile(zellen []string, sp map[string]int) (Zeile, error) {
	feld := func(name string) string {
		if i, ok := sp[name]; ok && i < len(zellen) {
			return zellen[i]
		}
		return ""
	}
	z := Zeile{Titel: feld("stelle"), Ort: feld("ort"), Passt: feld("passt"), Fehlt: feld("fehlt"), URL: feld("link")}
	if z.Titel == "" {
		return z, fmt.Errorf("Stelle fehlt")
	}
	firma := feld("firma")
	if vermittlerHinweis.MatchString(firma) {
		z.IstVermittler = true
		firma = vermittlerHinweis.ReplaceAllString(firma, "")
	}
	z.Firma = strings.TrimSpace(firma)

	if m := zahlen.FindString(feld("match")); m != "" {
		n, _ := strconv.Atoi(m)
		if n > 100 {
			return z, fmt.Errorf("Match %d über 100", n)
		}
		z.Match = &n
	}
	// Pensum «80–100 %» oder «100 %»: erste und letzte Zahl.
	if p := zahlen.FindAllString(feld("pensum"), -1); len(p) > 0 {
		z.PensumMin, _ = strconv.Atoi(p[0])
		z.PensumMax, _ = strconv.Atoi(p[len(p)-1])
	}
	st, ok := statusNamen[strings.ToLower(feld("status"))]
	if !ok {
		if feld("status") != "" {
			return z, fmt.Errorf("Status %q unbekannt", feld("status"))
		}
		st = model.StatusGefunden
	}
	z.Status = st
	if d := feld("beworben am"); d != "" {
		t, err := time.ParseInLocation("02.01.2006", d, time.Local)
		if err != nil {
			return z, fmt.Errorf("Beworben am %q: erwartet TT.MM.JJJJ", d)
		}
		// Mittags, damit das Datum in keiner Zeitzone auf den Vortag oder Folgetag kippt.
		t = time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC)
		z.BeworbenAm = &t
	}
	return z, nil
}

// Ergebnis zählt, was der Import getan hat.
type Ergebnis struct {
	Neu     int // neue Stellen
	Bekannt int // schon vorhanden (ein Fundort kam allenfalls dazu)
}

// Importieren schreibt die Zeilen in die Datenbank. Läuft der Import ein zweites Mal,
// entstehen keine Doppelten (gleiche Firma, Titel und Ort). Bei bekannten Stellen
// bleiben Status und Bewertung unverändert: der Import überschreibt nie, was in
// der Datenbank schon weiter ist.
func Importieren(ctx context.Context, st *store.Store, zeilen []Zeile, vorfilter func(model.Job) (string, string)) (Ergebnis, error) {
	var e Ergebnis
	for _, z := range zeilen {
		job, neu, err := st.StelleSpeichern(ctx, model.NeueStelle{
			Titel: z.Titel, Firma: z.Firma, IstVermittler: z.IstVermittler, Ort: z.Ort,
			PensumMin: z.PensumMin, PensumMax: z.PensumMax, URL: z.URL,
		})
		if err != nil {
			return e, fmt.Errorf("%s: %w", z.Titel, err)
		}
		if !neu {
			e.Bekannt++
			continue
		}
		e.Neu++
		if vorfilter != nil {
			erg, grund := vorfilter(job)
			if err := st.VorfilterSetzen(ctx, job.ID, erg, grund); err != nil {
				return e, err
			}
		}
		if z.Match != nil {
			if err := st.MatchSetzen(ctx, job.ID, *z.Match, z.Passt, z.Fehlt); err != nil {
				return e, err
			}
		}
		if z.Status != model.StatusGefunden {
			if err := st.StatusSetzen(ctx, job.ID, z.Status, "Import aus der Stellenliste"); err != nil {
				return e, err
			}
		}
		// Ohne Spalte «Beworben am» bleibt der Importzeitpunkt, die Liste kennt kein anderes Datum.
		if z.BeworbenAm != nil && z.Status != model.StatusGefunden && z.Status != model.StatusDossierBereit {
			if err := st.JobAendern(ctx, job.ID, store.JobAenderung{BeworbenAm: z.BeworbenAm}); err != nil {
				return e, err
			}
		}
	}
	return e, nil
}
