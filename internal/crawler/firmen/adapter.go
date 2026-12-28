// Paket firmen liest Karriereseiten von Firmen aus. Die meisten Firmen
// kennzeichnen ihre Stellen für Suchmaschinen mit JSON-LD (schema.org
// JobPosting); das ist strukturiert und stabil und wird zuerst gelesen. Fehlt
// es, liest der Seitenleser eindeutige Stellen aus dem HTML und aus PDF
// (siehe seitenleser.go); er rät nie.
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

// HatStellen sagt, ob die Seite (oder eine der ersten Detailseiten) Stellen
// enthält, die der StandardLeser eindeutig erkennt: als JSON-LD, als HTML oder
// als PDF. Sperren und Verbote kommen als Fehler zurück.
func HatStellen(ctx context.Context, h Holer, adresse string) (bool, error) {
	leser := StandardLeser{}
	seite, err := Abrufen(ctx, h, adresse)
	if err != nil {
		return false, err
	}
	if seite.Status != 200 {
		return false, nil
	}
	if len(leser.Lesen(seite, model.Quelle{})) > 0 {
		return true, nil
	}
	for i, link := range detailLinks(seite) {
		if i == pruefDetailseiten {
			break
		}
		d, err := Abrufen(ctx, h, link)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			return false, err
		}
		if err == nil && d.Status == 200 && len(leser.Lesen(d, model.Quelle{})) > 0 {
			return true, nil
		}
	}
	return false, nil
}

type adapter struct {
	jetzt func() time.Time
	leser Seitenleser
}

// Neu liefert den Firmen-Adapter.
func Neu() crawler.Adapter {
	return &adapter{jetzt: time.Now, leser: StandardLeser{}}
}

func (a *adapter) Art() string { return model.ArtFirma }

// Suchen liest q.Adresse. Der Suchbegriff-Filter (suche) gilt hier nicht: bei
// einer Firma interessieren alle ihre Stellen, der Vorfilter sortiert später.
func (a *adapter) Suchen(ctx context.Context, q model.Quelle, c *crawler.Client, _ config.Suche) ([]model.NeueStelle, error) {
	return a.suchen(ctx, c, q)
}

func (a *adapter) suchen(ctx context.Context, h holer, q model.Quelle) ([]model.NeueStelle, error) {
	return a.suchenAuswahl(ctx, h, q, nil)
}

// Stellen liest die Karriereseite q.Adresse wie der Lauf der Quelle, folgt aber
// nur den Listeneinträgen, für die passt wahr ist. Wer nur eine bestimmte Stelle
// sucht, spart so die Abrufe der übrigen Detailseiten.
func Stellen(ctx context.Context, h Holer, q model.Quelle, passt func(model.NeueStelle) bool) ([]model.NeueStelle, error) {
	return Neu().(*adapter).suchenAuswahl(ctx, h, q, passt)
}

// suchenAuswahl: passt == nil nimmt alle Stellen.
func (a *adapter) suchenAuswahl(ctx context.Context, h holer, q model.Quelle, passt func(model.NeueStelle) bool) ([]model.NeueStelle, error) {
	seite, err := Abrufen(ctx, h, q.Adresse)
	if err != nil {
		return nil, fmt.Errorf("Karriereseite %s: %w", q.Name, err)
	}
	if seite.Status != 200 {
		return nil, fmt.Errorf("Karriereseite %s: HTTP %d", q.Name, seite.Status)
	}

	rest := maxDetailseiten // gemeinsame Obergrenze für alle Abrufe nach der ersten Seite
	stellen, err := a.anreichern(ctx, h, seite, auswahl(a.lesen(seite, q), passt), q, &rest)
	if err != nil || len(stellen) > 0 {
		return stellen, err
	}

	// Keine Stelle auf der Seite selbst: wahrscheinlich eine Übersicht.
	for _, link := range detailLinks(seite) {
		if err := ctx.Err(); err != nil {
			return stellen, err
		}
		if rest == 0 {
			break
		}
		rest--
		d, err := Abrufen(ctx, h, link)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			return stellen, fmt.Errorf("Detailseite %s: %w", link, err)
		}
		if err != nil || d.Status != 200 {
			continue // eine kaputte Detailseite bricht den Lauf nicht ab
		}
		// Eine Detailseite kann selbst eine Liste sein (Bewerbungssystem).
		neu, err := a.anreichern(ctx, h, d, auswahl(a.lesen(d, q), passt), q, &rest)
		stellen = append(stellen, neu...)
		if err != nil {
			return stellen, err
		}
	}
	return stellen, nil
}

func auswahl(stellen []model.NeueStelle, passt func(model.NeueStelle) bool) []model.NeueStelle {
	if passt == nil {
		return stellen
	}
	var aus []model.NeueStelle
	for _, s := range stellen {
		if passt(s) {
			aus = append(aus, s)
		}
	}
	return aus
}

// lesen liest eine Seite mit dem Seitenleser. Auf einem Bewerbungssystem nennt
// das JSON-LD manchmal den Namen des Systems statt der Firma; die Firma bleibt
// die der Karriereseite (q.Name).
func (a *adapter) lesen(seite *crawler.Antwort, q model.Quelle) []model.NeueStelle {
	stellen := a.leser.Lesen(seite, q)
	if u, err := url.Parse(seite.URL); err == nil && IstPortal(u.Hostname()) && q.Name != "" {
		for i := range stellen {
			stellen[i].Firma = q.Name
		}
	}
	return stellen
}

// istRumpf: ein Listeneintrag, der nur Titel und Adresse der Detailseite kennt.
func istRumpf(s model.NeueStelle, seitenURL string) bool {
	return s.Text == "" && s.URL != "" && s.URL != seitenURL
}

// anreichern liest zu jedem Listeneintrag (nur Titel und Adresse) die
// Detailseite. Gibt sie eine Stelle her, ersetzt diese den Eintrag; sonst
// bleibt der Eintrag, wie er auf der Liste stand. rest zählt die noch erlaubten
// Abrufe (Obergrenze maxDetailseiten je Quelle).
// Bei einer Sperre kommen die bisherigen und die noch offenen Einträge mit
// dem Fehler zurück.
func (a *adapter) anreichern(ctx context.Context, h holer, seite *crawler.Antwort, stellen []model.NeueStelle, q model.Quelle, rest *int) ([]model.NeueStelle, error) {
	basis, err := url.Parse(seite.URL)
	if err != nil {
		return stellen, nil
	}
	var aus []model.NeueStelle
	for i, s := range stellen {
		u, err := url.Parse(s.URL)
		if !istRumpf(s, seite.URL) || err != nil || !darfFolgen(basis, u) || *rest == 0 {
			aus = append(aus, s)
			continue
		}
		if err := ctx.Err(); err != nil {
			return append(aus, stellen[i:]...), err
		}
		*rest--
		d, err := Abrufen(ctx, h, s.URL)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			return append(aus, stellen[i:]...), fmt.Errorf("Detailseite %s: %w", s.URL, err)
		}
		if err != nil || d.Status != 200 {
			aus = append(aus, s) // eine kaputte Detailseite bricht den Lauf nicht ab
			continue
		}
		var neu []model.NeueStelle
		for _, n := range a.lesen(d, q) {
			if !istRumpf(n, d.URL) { // Verweise auf weitere Stellen zählen hier nicht
				neu = append(neu, n)
			}
		}
		if len(neu) == 0 {
			neu = []model.NeueStelle{s}
		}
		aus = append(aus, neu...)
	}
	return aus, nil
}

// darfFolgen: wir folgen Links auf dem Host der Seite, von der sie kommen, und
// von einer Firmenseite aus Links auf ein Bewerbungssystem (portale.go). Von
// einem Bewerbungssystem aus geht es nicht zu einem anderen.
func darfFolgen(basis, u *url.URL) bool {
	return strings.EqualFold(u.Host, basis.Host) || (IstPortal(u.Hostname()) && !IstPortal(basis.Hostname()))
}

var linkRegex = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// Pfade, die nach einer einzelnen Stelle aussehen. "karriere/x" heisst: unter
// karriere muss noch etwas folgen, die Übersicht selbst zählt nicht.
var stellenPfad = regexp.MustCompile(`(?i)(job|stelle|vacanc|karriere/[^/]|career/[^/])`)

// detailLinks sammelt Links auf demselben Host, die nach Stellen aussehen, und
// Links auf ein Bewerbungssystem.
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
		if !darfFolgen(basis, u) || (!stellenPfad.MatchString(u.Path) && !IstPortal(u.Hostname())) {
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
