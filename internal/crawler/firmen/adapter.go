// Paket firmen liest Karriereseiten von Firmen aus. Die meisten Firmen
// kennzeichnen ihre Stellen für Suchmaschinen mit JSON-LD (schema.org
// JobPosting). Das ist strukturiert und stabil, darum lesen wir nur das und
// kein HTML-Layout.
package firmen

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// maxDetailseiten begrenzt, wie viele Links einer Übersichtsseite wir folgen.
const maxDetailseiten = 30

// holer ist das, was der Adapter vom Client braucht. *crawler.Client erfüllt
// es; in Tests steht eine Attrappe dafür da (der echte Client sperrt
// 127.0.0.1 absichtlich).
type holer interface {
	Holen(ctx context.Context, adresse string) (*crawler.Antwort, error)
}

// Holer ist das, was HatStellen vom Client braucht.
type Holer = holer

// pruefDetailseiten: so viele Links einer Übersicht schauen wir an, wenn nur
// gefragt wird, ob die Seite Stellen kennzeichnet.
const pruefDetailseiten = 3

// HatStellen sagt, ob die Seite (oder eine der ersten Detailseiten) Stellen als
// JSON-LD JobPosting kennzeichnet. Sperren und Verbote kommen als Fehler zurück.
func HatStellen(ctx context.Context, h Holer, adresse string) (bool, error) {
	seite, err := h.Holen(ctx, adresse)
	if err != nil {
		return false, err
	}
	if seite.Status != 200 {
		return false, nil
	}
	if len(jobPostings(seite.Body)) > 0 {
		return true, nil
	}
	for i, link := range detailLinks(seite) {
		if i == pruefDetailseiten {
			break
		}
		d, err := h.Holen(ctx, link)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			return false, err
		}
		if err == nil && d.Status == 200 && len(jobPostings(d.Body)) > 0 {
			return true, nil
		}
	}
	return false, nil
}

type adapter struct {
	jetzt func() time.Time
}

// Neu liefert den Firmen-Adapter.
func Neu() crawler.Adapter {
	return &adapter{jetzt: time.Now}
}

func (a *adapter) Art() string { return model.ArtFirma }

// Suchen liest q.Adresse. Der Suchbegriff-Filter (suche) gilt hier nicht: bei
// einer Firma interessieren alle ihre Stellen, der Vorfilter sortiert später.
func (a *adapter) Suchen(ctx context.Context, q model.Quelle, c *crawler.Client, _ config.Suche) ([]model.NeueStelle, error) {
	return a.suchen(ctx, c, q)
}

func (a *adapter) suchen(ctx context.Context, h holer, q model.Quelle) ([]model.NeueStelle, error) {
	seite, err := h.Holen(ctx, q.Adresse)
	if err != nil {
		return nil, fmt.Errorf("Karriereseite %s: %w", q.Name, err)
	}
	if seite.Status != 200 {
		return nil, fmt.Errorf("Karriereseite %s: HTTP %d", q.Name, seite.Status)
	}

	stellen := a.stellenAus(seite, q)
	if len(stellen) > 0 {
		return stellen, nil
	}

	// Keine Stelle auf der Seite selbst: wahrscheinlich eine Übersicht.
	for _, link := range detailLinks(seite) {
		if err := ctx.Err(); err != nil {
			return stellen, err
		}
		d, err := h.Holen(ctx, link)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			return stellen, fmt.Errorf("Detailseite %s: %w", link, err)
		}
		if err != nil || d.Status != 200 {
			continue // eine kaputte Detailseite bricht den Lauf nicht ab
		}
		stellen = append(stellen, a.stellenAus(d, q)...)
	}
	return stellen, nil
}

// stellenAus liest alle JobPostings einer Seite und lässt abgelaufene weg.
func (a *adapter) stellenAus(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle {
	var stellen []model.NeueStelle
	for _, p := range jobPostings(seite.Body) {
		s, ok := stelleAus(p, seite.URL, q, a.jetzt())
		if ok {
			stellen = append(stellen, s)
		}
	}
	return stellen
}

var linkRegex = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// Pfade, die nach einer einzelnen Stelle aussehen. "karriere/x" heisst: unter
// karriere muss noch etwas folgen, die Übersicht selbst zählt nicht.
var stellenPfad = regexp.MustCompile(`(?i)(job|stelle|vacanc|karriere/[^/]|career/[^/])`)

// detailLinks sammelt Links auf demselben Host, die nach Stellen aussehen.
// Höchstens maxDetailseiten, ohne Duplikate und ohne die Seite selbst.
func detailLinks(seite *crawler.Antwort) []string {
	basis, err := url.Parse(seite.URL)
	if err != nil {
		return nil
	}
	gesehen := map[string]bool{basis.String(): true}
	var links []string
	for _, m := range linkRegex.FindAllSubmatch(seite.Body, -1) {
		roh := string(m[1]) + string(m[2])
		u, err := basis.Parse(strings.TrimSpace(html.UnescapeString(roh)))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		if !strings.EqualFold(u.Host, basis.Host) || !stellenPfad.MatchString(u.Path) {
			continue
		}
		u.Fragment = ""
		l := u.String()
		if gesehen[l] {
			continue
		}
		gesehen[l] = true
		links = append(links, l)
		if len(links) == maxDetailseiten {
			break
		}
	}
	return links
}
