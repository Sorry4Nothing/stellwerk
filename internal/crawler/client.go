package crawler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// UserAgent sagt ehrlich, wer anklopft.
const UserAgent = "Stellwerk/1.0 (+https://github.com/Sorry4Nothing/stellwerk)"

// AbstandStandard ist die Pause zwischen zwei Anfragen an denselben Host.
const AbstandStandard = 5 * time.Second

const (
	maxAntwort    = 5 << 20 // 5 MiB reichen für jede Stellenseite
	robotsGueltig = 24 * time.Hour
)

// Antwort ist eine erfolgreich gelesene Seite.
type Antwort struct {
	URL         string // endgültige Adresse
	Status      int
	ContentType string // Kopfzeile Content-Type, leer wenn der Server keine schickt
	Body        []byte
}

// Client ruft Seiten höflich ab. Er ist für mehrere Goroutinen gleichzeitig benutzbar.
type Client struct {
	// UserAgent und Abstand sind vor dem ersten Abruf zu setzen.
	UserAgent string
	Abstand   time.Duration

	http  *http.Client
	jetzt func() time.Time

	mu      sync.Mutex
	zuletzt map[string]time.Time // Host -> Zeitpunkt der letzten Anfrage
	robots  map[string]robotsEintrag
}

type robotsEintrag struct {
	regeln robotsRegeln
	holte  time.Time
}

// NewClient erstellt einen Client mit den Regeln aus dem Paketkommentar.
func NewClient() *Client {
	return newClient(false)
}

// newClient: erlaubePrivat nur in Tests, damit sie gegen 127.0.0.1 laufen.
func newClient(erlaubePrivat bool) *Client {
	c := &Client{
		UserAgent: UserAgent,
		Abstand:   AbstandStandard,
		jetzt:     time.Now,
		zuletzt:   map[string]time.Time{},
		robots:    map[string]robotsEintrag{},
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !erlaubePrivat {
		// Adressen, die jemand in die Oberfläche tippt, dürfen nie auf das eigene
		// Netz zeigen (SSRF, SR-26). Control läuft nach der Namensauflösung.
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
	c.http = &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, ResponseHeaderTimeout: 20 * time.Second},
		// Weiterleitungen nur innerhalb desselben Hosts: sonst wären robots.txt
		// und Abstand des neuen Hosts nicht geprüft.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("zu viele Weiterleitungen")
			}
			if model.PortalHostGesperrt(req.URL.Hostname()) {
				return errPortal
			}
			if req.URL.Host != via[0].URL.Host {
				return errors.New("Weiterleitung auf einen anderen Host")
			}
			return nil
		},
	}
	return c
}

// errPortal: Portale, die automatisches Lesen verbieten (docs/entscheide/004), ruft der Client nie ab.
var errPortal = fmt.Errorf("%w: dieses Portal verbietet automatisches Lesen", ErrNichtErlaubt)

var captchaTitel = regexp.MustCompile(`(?is)<title[^>]*>[^<]*(captcha|just a moment|attention required|access denied|are you a human|robot check)[^<]*</title>`)

// Holen lädt eine Seite mit GET. Fehler:
//   - ErrNichtErlaubt: robots.txt verbietet die Adresse
//   - ErrGesperrt: HTTP 403 oder 429 oder eine Captcha-Seite
func (c *Client) Holen(ctx context.Context, adresse string) (*Antwort, error) {
	u, err := url.Parse(adresse)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("ungültige Adresse %q", adresse)
	}
	if model.PortalHostGesperrt(u.Hostname()) {
		return nil, errPortal
	}

	regeln, err := c.robotsFuer(ctx, u)
	if err != nil {
		return nil, err
	}
	if !regeln.erlaubt(u.EscapedPath() + queryAnhang(u)) {
		return nil, fmt.Errorf("%w: %s", ErrNichtErlaubt, u.Path)
	}
	return c.abrufen(ctx, u)
}

func queryAnhang(u *url.URL) string {
	if u.RawQuery == "" {
		return ""
	}
	return "?" + u.RawQuery
}

// robotsFuer liefert die Regeln des Hosts, aus dem Zwischenspeicher oder frisch.
func (c *Client) robotsFuer(ctx context.Context, u *url.URL) (robotsRegeln, error) {
	host := strings.ToLower(u.Host)
	c.mu.Lock()
	e, ok := c.robots[host]
	c.mu.Unlock()
	if ok && c.jetzt().Sub(e.holte) < robotsGueltig {
		return e.regeln, nil
	}

	ru := &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/robots.txt"}
	a, err := c.abrufen(ctx, ru)
	var regeln robotsRegeln
	switch {
	case errors.Is(err, ErrGesperrt):
		return regeln, err // 403/429 schon bei robots.txt: anhalten
	case err != nil:
		return regeln, fmt.Errorf("%w: robots.txt nicht lesbar (%v)", ErrNichtErlaubt, err)
	case a.Status == http.StatusOK:
		regeln = robotsLesen(string(a.Body), c.UserAgent)
	case a.Status >= 400 && a.Status < 500:
		// Keine robots.txt (404 u. ä.): nichts ist verboten (RFC 9309).
	default:
		return regeln, fmt.Errorf("%w: robots.txt antwortet mit HTTP %d", ErrNichtErlaubt, a.Status)
	}
	c.mu.Lock()
	c.robots[host] = robotsEintrag{regeln: regeln, holte: c.jetzt()}
	c.mu.Unlock()
	return regeln, nil
}

// abrufen wartet den Abstand ab, holt die Seite und erkennt Sperren.
func (c *Client) abrufen(ctx context.Context, u *url.URL) (*Antwort, error) {
	if err := c.warten(ctx, strings.ToLower(u.Host)); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/pdf;q=0.9,text/plain;q=0.8,*/*;q=0.5")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAntwort))
	if err != nil {
		return nil, err
	}
	a := &Antwort{URL: resp.Request.URL.String(), Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: body}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return a, fmt.Errorf("%w: HTTP %d", ErrGesperrt, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusOK && captchaTitel.Match(body[:min(len(body), 64<<10)]) {
		return a, fmt.Errorf("%w: Captcha oder Prüfseite", ErrGesperrt)
	}
	return a, nil
}

// warten sorgt dafür, dass zwischen zwei Anfragen an einen Host mindestens
// c.Abstand liegt. Der Platz wird unter dem Schloss reserviert, damit auch
// mehrere Goroutinen nacheinander drankommen.
func (c *Client) warten(ctx context.Context, host string) error {
	c.mu.Lock()
	frei := c.zuletzt[host].Add(c.Abstand)
	jetzt := c.jetzt()
	if frei.Before(jetzt) {
		frei = jetzt
	}
	c.zuletzt[host] = frei
	c.mu.Unlock()

	pause := frei.Sub(jetzt)
	if pause <= 0 {
		return nil
	}
	t := time.NewTimer(pause)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
