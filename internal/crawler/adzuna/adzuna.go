// Paket adzuna liest die offizielle Adzuna-API (Land Schweiz) als Quelle.
//
// Der Adapter hält sich an die Nutzungsbedingungen von Adzuna (Stand Dezember 2026):
//   - Der Schlüssel (App-ID und App-Key) kommt nur aus der Umgebung und steht nie
//     in Logs, Fehlertexten oder Rückgaben.
//   - Die Grenzen pro Konto stehen im Konto bei Adzuna und können sich ändern. Der
//     Adapter bleibt darunter: Abstand zwischen den Anfragen und eine feste
//     Obergrenze pro Lauf.
//   - Als Fundort dient die Adresse, die Adzuna selbst liefert (redirect_url).
//   - Gespeichert wird nur, was die API liefert: ein Ausschnitt der Beschreibung.
package adzuna

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	// BasisStandard ist die Adresse der API.
	BasisStandard = "https://api.adzuna.com"
	// AbstandStandard: Adzuna nennt für ein Konto 25 Anfragen pro Minute (Stand der
	// veröffentlichten Standardgrenzen); 3 Sekunden bleiben darunter.
	AbstandStandard = 3 * time.Second
	// MaxAnfragenStandard je Lauf. Bei vier Läufen am Tag sind das höchstens 60 Anfragen
	// am Tag, die Standardgrenzen liegen bei 250 am Tag und 2500 im Monat.
	MaxAnfragenStandard = 15
	// MaxSeitenStandard je Suchbegriff und Ort.
	MaxSeitenStandard = 3

	proSeite   = 50
	maxAntwort = 2 << 20
)

// Optionen stellen den Adapter ein. Null-Werte bedeuten die Vorgabe.
type Optionen struct {
	Basis       string                    // Adresse der API; Tests setzen hier einen httptest-Server
	Umkreis     func(context.Context) int // Umkreis in km, wird bei jedem Lauf gelesen; nil oder <= 0: nicht senden (Vorgabe von Adzuna)
	Abstand     time.Duration             // Pause zwischen zwei Anfragen
	MaxAnfragen int                       // Obergrenze pro Lauf
	MaxSeiten   int                       // Obergrenze je Suchbegriff und Ort

	erlaubePrivat bool // nur Tests: 127.0.0.1 zulassen
}

type adapter struct {
	id, key string
	opt     Optionen
	http    *http.Client

	mu      sync.Mutex
	zuletzt time.Time
}

// Neu liefert den Adzuna-Adapter. Ohne id oder key darf er nicht eingetragen werden;
// fehlt einer von beiden, stellt er keine Anfrage.
func Neu(id, key string, opt Optionen) crawler.Adapter {
	return neu(id, key, opt)
}

func neu(id, key string, opt Optionen) *adapter {
	if opt.Basis == "" {
		opt.Basis = BasisStandard
	}
	if opt.Abstand <= 0 {
		opt.Abstand = AbstandStandard
	}
	if opt.MaxAnfragen <= 0 {
		opt.MaxAnfragen = MaxAnfragenStandard
	}
	if opt.MaxSeiten <= 0 {
		opt.MaxSeiten = MaxSeitenStandard
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !opt.erlaubePrivat {
		// Wie im gemeinsamen Client: nie ein internes Netz ansprechen (SR-26).
		dialer.Control = func(_, adresse string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(adresse)
			if err != nil {
				return err
			}
			if a := ap.Addr().Unmap(); a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() ||
				a.IsLinkLocalMulticast() || a.IsUnspecified() || a.IsMulticast() {
				return errors.New("Adresse zeigt auf ein internes Netz")
			}
			return nil
		}
	}
	return &adapter{
		id: id, key: key, opt: opt,
		http: &http.Client{
			Timeout:   30 * time.Second,
			Transport: &http.Transport{DialContext: dialer.DialContext, ResponseHeaderTimeout: 20 * time.Second},
			// Keine Weiterleitungen: der Schlüssel steht in der Adresse und darf nie an einen anderen Host gehen.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (a *adapter) Art() string { return model.ArtAdzuna }

// Teillauf: liest nur einen Ausschnitt, der Runner markiert nichts als abgelaufen.
func (a *adapter) Teillauf() bool { return true }

type antwort struct {
	Count   int `json:"count"`
	Results []struct {
		ID           json.Number `json:"id"`
		Title        string      `json:"title"`
		Description  string      `json:"description"`
		RedirectURL  string      `json:"redirect_url"`
		ContractTime string      `json:"contract_time"`
		Company      struct {
			DisplayName string `json:"display_name"`
		} `json:"company"`
		Location struct {
			DisplayName string `json:"display_name"`
		} `json:"location"`
	} `json:"results"`
}

// Suchen fragt für jeden Suchbegriff und jeden Ort (ohne Orte: ganze Schweiz) bis zu
// MaxSeiten Seiten ab, insgesamt höchstens MaxAnfragen. Q und der Client des Runners
// werden nicht gebraucht: die API ist ein eigener Host mit eigenem Schlüssel.
func (a *adapter) Suchen(ctx context.Context, q model.Quelle, _ *crawler.Client, suche config.Suche) ([]model.NeueStelle, error) {
	begriffe, orte := bereinigen(suche.Begriffe), bereinigen(suche.Orte)
	if a.id == "" || a.key == "" || len(begriffe) == 0 {
		return nil, nil // nichts zu suchen oder kein Schlüssel: keine Anfrage
	}
	if len(orte) == 0 {
		orte = []string{""}
	}
	umkreis := 0
	if a.opt.Umkreis != nil {
		umkreis = a.opt.Umkreis(ctx)
	}

	var stellen []model.NeueStelle
	gesehen := map[string]bool{}
	anfragen := 0
	for _, was := range begriffe {
		for _, wo := range orte {
			for seite := 1; seite <= a.opt.MaxSeiten; seite++ {
				if anfragen == a.opt.MaxAnfragen {
					return stellen, nil
				}
				anfragen++
				r, err := a.abfragen(ctx, seite, was, wo, umkreis)
				if err != nil {
					return stellen, err
				}
				for _, e := range r.Results {
					titel, link := strings.TrimSpace(e.Title), strings.TrimSpace(e.RedirectURL)
					schluessel := e.ID.String()
					if schluessel == "" {
						schluessel = link
					}
					if titel == "" || link == "" || gesehen[schluessel] {
						continue
					}
					gesehen[schluessel] = true
					s := model.NeueStelle{
						Titel:    titel,
						Firma:    strings.TrimSpace(e.Company.DisplayName),
						Ort:      strings.TrimSpace(e.Location.DisplayName),
						Text:     reinerText(e.Description),
						URL:      link,
						QuelleID: q.ID,
					}
					if e.ContractTime == "full_time" {
						s.PensumMin, s.PensumMax = 100, 100
					}
					stellen = append(stellen, s)
				}
				if len(r.Results) == 0 || (r.Count > 0 && seite*proSeite >= r.Count) {
					break // keine weitere Seite
				}
			}
		}
	}
	return stellen, nil
}

// abfragen holt eine Seite. Fehlertexte enthalten nie die Adresse mit dem Schlüssel.
func (a *adapter) abfragen(ctx context.Context, seite int, was, wo string, umkreis int) (*antwort, error) {
	if err := a.warten(ctx); err != nil {
		return nil, err
	}
	p := url.Values{}
	p.Set("app_id", a.id)
	p.Set("app_key", a.key)
	p.Set("what", was)
	if wo != "" {
		p.Set("where", wo)
		if umkreis > 0 {
			p.Set("distance", strconv.Itoa(umkreis))
		}
	}
	p.Set("results_per_page", strconv.Itoa(proSeite))
	p.Set("content-type", "application/json")
	u := a.opt.Basis + "/v1/api/jobs/ch/search/" + strconv.Itoa(seite) + "?" + p.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("Adzuna: Anfrage nicht aufgebaut")
	}
	req.Header.Set("User-Agent", crawler.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // url.Error trägt die ganze Adresse samt Schlüssel
		}
		return nil, fmt.Errorf("Adzuna: Anfrage fehlgeschlagen: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: Adzuna HTTP %d", crawler.ErrGesperrt, resp.StatusCode)
	default:
		return nil, fmt.Errorf("Adzuna: HTTP %d", resp.StatusCode)
	}
	var r antwort
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAntwort)).Decode(&r); err != nil {
		return nil, errors.New("Adzuna: Antwort nicht lesbar")
	}
	return &r, nil
}

// warten hält den Abstand zur letzten Anfrage ein (auch über Läufe hinweg).
func (a *adapter) warten(ctx context.Context) error {
	a.mu.Lock()
	frei := a.zuletzt.Add(a.opt.Abstand)
	if jetzt := time.Now(); frei.Before(jetzt) {
		frei = jetzt
	}
	a.zuletzt = frei
	a.mu.Unlock()

	t := time.NewTimer(time.Until(frei))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func bereinigen(in []string) []string {
	var aus []string
	gesehen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if k := strings.ToLower(s); s != "" && !gesehen[k] {
			gesehen[k] = true
			aus = append(aus, s)
		}
	}
	return aus
}

var tag = regexp.MustCompile(`(?s)<[^>]*>`)

// reinerText nimmt Tags weg und löst Entitäten auf; ergänzt wird nichts.
func reinerText(s string) string {
	s = html.UnescapeString(tag.ReplaceAllString(s, ""))
	return strings.Join(strings.Fields(s), " ")
}
