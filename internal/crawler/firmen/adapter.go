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
	"slices"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/jobseite"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// maxDetailseiten begrenzt, wie viele Links einer Übersichtsseite wir folgen.
const maxDetailseiten = 30

// maxLinks begrenzt, wie viele Links einer Übersicht wir ansehen (nicht abrufen).
const maxLinks = 500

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
	return Pruefen(ctx, h, model.Quelle{Adresse: adresse}, nil)
}

// Pruefen wie HatStellen für die Karriereseite q.Adresse. melden (optional) bekommt eine Einladung
// zur Initiativbewerbung, auch wenn keine Stelle offen ist.
func Pruefen(ctx context.Context, h Holer, q model.Quelle, melden func(context.Context, Einladung)) (bool, error) {
	a := &adapter{jetzt: time.Now, leser: StandardLeser{}, Optionen: Optionen{Melden: melden}}
	sicher := func(seite *crawler.Antwort) bool {
		n := a.lesen(seite, q)
		if len(n) == 0 {
			return false
		}
		unsicher := unbestaetigt(seite)
		return slices.ContainsFunc(n, func(s model.NeueStelle) bool { return !unsicher(s) })
	}
	adresse := q.Adresse
	seite, err := Abrufen(ctx, h, adresse)
	if err != nil {
		return false, err
	}
	if seite.Status != 200 {
		return false, nil
	}
	a.einladung(ctx, seite, q)
	if sicher(seite) {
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
		if err == nil && d.Status == 200 && sicher(d) {
			return true, nil
		}
	}
	return false, nil
}

type adapter struct {
	jetzt func() time.Time
	leser Seitenleser
	Optionen
}

// Optionen verbinden den Adapter mit dem Rest von Stellwerk. Alle sind freiwillig.
type Optionen struct {
	// Melden bekommt jede Karriereseite, die zu Initiativbewerbungen einlädt.
	Melden func(context.Context, Einladung)
	// Bekannt liefert die Stellen, die unter der Adresse schon mit Text gespeichert sind. Ihre
	// Detailseite kommt zuletzt dran, damit die Abrufe zuerst den Stellen ohne Text dienen.
	Bekannt func(ctx context.Context, adresse string) []model.NeueStelle
	// Passt sagt, ob ein Titel zum Suchprofil passt: diese Detailseiten kommen zuerst dran.
	Passt func(titel string) bool
}

// Neu liefert den Firmen-Adapter.
func Neu() crawler.Adapter { return NeuMit(Optionen{}) }

// NeuMit liefert den Firmen-Adapter mit Optionen.
func NeuMit(o Optionen) crawler.Adapter {
	return &adapter{jetzt: time.Now, leser: StandardLeser{}, Optionen: o}
}

// Einladung: eine Karriereseite, auf der sich die Firma über Initiativbewerbungen freut.
type Einladung struct {
	Firma, Karriereseite, Kontakt string
	Entwickler                    bool // die Seite nennt Entwickler-Bereiche
}

// einladung meldet die Seite, wenn sie zu Initiativbewerbungen einlädt.
func (a *adapter) einladung(ctx context.Context, seite *crawler.Antwort, q model.Quelle) {
	if a.Melden == nil {
		return
	}
	if text := seitenText(seite); jobseite.Offen(text) {
		a.Melden(ctx, Einladung{Firma: q.Name, Karriereseite: q.Adresse, Kontakt: jobseite.Mail(text), Entwickler: jobseite.NenntEntwickler(text)})
	}
}

// unbestaetigt sagt für die Einträge einer Seite, ob sie erst mit ihrer Detailseite als Stelle gelten:
// steht «keine offenen Stellen» auf der Seite, sind Links wie «Frontend Engineer» oft nur Bereiche oder früher Gesuchtes.
func unbestaetigt(seite *crawler.Antwort) func(model.NeueStelle) bool {
	keine := jobseite.SagtKeineOffene(seitenText(seite))
	return func(s model.NeueStelle) bool {
		return keine && istRumpf(s, seite.URL)
	}
}

// Stellenseite liest die Seite einer schon bekannten Stelle, ohne weiteren Links zu folgen. n ist die Stelle
// (leerer Text: nicht erkannt). keine: die Seite ist lesbar, gehört aber zu keiner Stelle; dann ist n.Text ihr Text.
func Stellenseite(ctx context.Context, h Holer, q model.Quelle, adresse, titel string) (n model.NeueStelle, keine bool, err error) {
	d, err := Abrufen(ctx, h, adresse)
	if err != nil {
		return n, false, err
	}
	if d.Status != 200 {
		return n, false, fmt.Errorf("Stellenseite: HTTP %d", d.Status)
	}
	stellen := Neu().(*adapter).stelleZu(d, q, titel)
	for _, s := range stellen {
		// Eine Weiterleitung kann auf eine andere Stelle führen: der Titel muss passen.
		if s.Text != "" && titelPasst(s.Titel, titel) {
			return s, false, nil
		}
	}
	if text := seitenText(d); len(stellen) == 0 && (jobseite.KeineStelle(titel, text) || jobseite.AndereSeite(titel, text)) {
		return model.NeueStelle{Titel: titel, URL: d.URL, Text: kuerzen(text, maxText)}, true, nil
	}
	return n, false, nil
}

// stelleZu liest die Detailseite eines Eintrags mit bekanntem Titel. Erkennt der Leser nichts, genügt eine
// Überschrift, die zum Titel passt (inseratZu).
func (a *adapter) stelleZu(d *crawler.Antwort, q model.Quelle, titel string) []model.NeueStelle {
	var aus []model.NeueStelle
	for _, s := range a.lesen(d, q) {
		if !istRumpf(s, d.URL) { // Verweise auf weitere Stellen zählen hier nicht
			aus = append(aus, s)
		}
	}
	if len(aus) == 0 {
		if s, ok := inseratZu(d, q, titel); ok {
			aus = append(aus, s)
		}
	}
	return aus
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

	a.einladung(ctx, seite, q)
	rest := maxDetailseiten // gemeinsame Obergrenze für alle Abrufe nach der ersten Seite
	stellen, err := a.anreichern(ctx, h, seite, auswahl(a.lesen(seite, q), passt), q, &rest)
	if err != nil || len(stellen) > 0 {
		return stellen, err
	}

	// Keine Stelle auf der Seite selbst: wahrscheinlich eine Übersicht.
	links, bekannt := a.neueZuerst(ctx, detailLinks(seite))
	for i, link := range links {
		if err := ctx.Err(); err != nil {
			return stellen, err
		}
		if rest == 0 {
			for _, l := range links[i:] { // nicht mehr gelesen, aber noch verlinkt: die Stelle ist weiter offen
				stellen = append(stellen, bekannt[l]...)
			}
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
	stellen := slices.DeleteFunc(a.leser.Lesen(seite, q), func(s model.NeueStelle) bool { return jobseite.KeineStelle(s.Titel, s.Text) })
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
	unsicher := func(model.NeueStelle) bool { return false }
	if len(stellen) > 0 {
		unsicher = unbestaetigt(seite)
	}
	var aus []model.NeueStelle
	behalten := func(s ...model.NeueStelle) {
		for _, x := range s {
			if !unsicher(x) {
				aus = append(aus, x)
			}
		}
	}
	stellen, bekannt := a.wichtigeZuerst(ctx, stellen, seite.URL, *rest)
	for i, s := range stellen {
		u, err := url.Parse(s.URL)
		if b := bekannt[s.URL]; *rest == 0 && istRumpf(s, seite.URL) && len(b) > 0 {
			aus = append(aus, b...) // so, wie sie gespeichert ist: der Titel der Liste kann anders lauten
			continue
		}
		if !istRumpf(s, seite.URL) || err != nil || !darfFolgen(basis, u) || *rest == 0 {
			behalten(s)
			continue
		}
		if err := ctx.Err(); err != nil {
			behalten(stellen[i:]...)
			return aus, err
		}
		*rest--
		d, err := Abrufen(ctx, h, s.URL)
		if errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt) {
			behalten(stellen[i:]...)
			return aus, fmt.Errorf("Detailseite %s: %w", s.URL, err)
		}
		if err != nil || d.Status != 200 {
			behalten(s) // eine kaputte Detailseite bricht den Lauf nicht ab
			continue
		}
		neu := a.stelleZu(d, q, s.Titel)
		if text := seitenText(d); len(neu) == 0 && !jobseite.SagtKeineOffene(text) && !jobseite.AndereSeite(s.Titel, text) {
			behalten(s)
		}
		aus = append(aus, neu...)
	}
	return aus, nil
}

// wichtigeZuerst ordnet die Einträge für die begrenzten Abrufe: passender Titel ohne Text, übrige ohne
// Text, zuletzt die schon bekannten. Reichen die Abrufe nicht für eine Gruppe, beginnt sie jede Stunde
// woanders, damit Seiten, die nie einen Text hergeben, die anderen nicht für immer verdrängen.
func (a *adapter) wichtigeZuerst(ctx context.Context, stellen []model.NeueStelle, seitenURL string, rest int) ([]model.NeueStelle, map[string][]model.NeueStelle) {
	bekannt := map[string][]model.NeueStelle{}
	var gruppen [3][]model.NeueStelle
	for _, s := range stellen {
		g := 1
		var b []model.NeueStelle
		if a.Bekannt != nil && istRumpf(s, seitenURL) {
			b = a.Bekannt(ctx, s.URL)
		}
		switch {
		case !istRumpf(s, seitenURL):
			g = 0 // braucht keinen Abruf
		case len(b) > 0:
			bekannt[s.URL] = b
			g = 2
		case a.Passt != nil && a.Passt(s.Titel):
			g = 0
		}
		gruppen[g] = append(gruppen[g], s)
	}
	var aus []model.NeueStelle
	for _, g := range gruppen {
		aus = append(aus, a.rotiert(g, rest-len(aus))...)
	}
	return aus, bekannt
}

func (a *adapter) rotiert(g []model.NeueStelle, rest int) []model.NeueStelle {
	if len(g) <= max(rest, 0) || len(g) == 0 {
		return g
	}
	ab := int(a.jetzt().Unix()/3600) % len(g)
	return slices.Concat(g[ab:], g[:ab])
}

// neueZuerst stellt Links, deren Stelle schon mit Text gespeichert ist, ans Ende, und kürzt danach nichts:
// die Obergrenze zählt der Aufrufer.
func (a *adapter) neueZuerst(ctx context.Context, links []string) ([]string, map[string][]model.NeueStelle) {
	bekannt := map[string][]model.NeueStelle{}
	if a.Bekannt == nil {
		return links, bekannt
	}
	var neu, alt []string
	for _, l := range links {
		if b := a.Bekannt(ctx, l); len(b) > 0 {
			bekannt[l] = b
			alt = append(alt, l)
		} else {
			neu = append(neu, l)
		}
	}
	return append(neu, alt...), bekannt
}

// darfFolgen: wir folgen Links auf dem Host der Seite, von der sie kommen, und
// von einer Firmenseite aus Links auf ein Bewerbungssystem (portale.go). Von
// einem Bewerbungssystem aus geht es nicht zu einem anderen.
func darfFolgen(basis, u *url.URL) bool {
	return strings.EqualFold(u.Host, basis.Host) || (IstPortal(u.Hostname()) && !IstPortal(basis.Hostname()))
}

var linkRegex = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')`)

var baseRegex = regexp.MustCompile(`(?is)<base\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// mitBase: relative Links gelten ab <base href>. Ein fremder Host zählt nicht.
func mitBase(basis *url.URL, href string) *url.URL {
	if b, err := basis.Parse(strings.TrimSpace(href)); err == nil && strings.EqualFold(b.Host, basis.Host) {
		return b
	}
	return basis
}

// Pfade, die nach einer einzelnen Stelle aussehen. "karriere/x" heisst: unter
// karriere muss noch etwas folgen, die Übersicht selbst zählt nicht.
var stellenPfad = regexp.MustCompile(`(?i)(job|stelle|vacanc|karriere/[^/]|career/[^/])`)

// detailLinks sammelt Links auf demselben Host, die nach Stellen aussehen, und
// Links auf ein Bewerbungssystem.
// Höchstens maxLinks, ohne Duplikate und ohne die Seite selbst.
func detailLinks(seite *crawler.Antwort) []string {
	basis, err := url.Parse(seite.URL)
	if err != nil {
		return nil
	}
	gesehen := map[string]bool{basis.String(): true}
	aufloesen := basis
	if m := baseRegex.FindSubmatch(seite.Body); m != nil {
		aufloesen = mitBase(basis, html.UnescapeString(string(m[1])+string(m[2])))
	}
	var links []string
	for _, m := range linkRegex.FindAllSubmatch(seite.Body, -1) {
		roh := string(m[1]) + string(m[2])
		u, err := aufloesen.Parse(strings.TrimSpace(html.UnescapeString(roh)))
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
		if len(links) == maxLinks {
			break
		}
	}
	return links
}
