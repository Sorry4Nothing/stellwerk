package versand

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	browserLimit   = 340 * time.Second // der Dienst wartet bis 120 s, hat 90 s je Auftrag und braucht bis 100 s zum Aufräumen
	maxBrowserAntw = 64 << 20          // ein Bild je Schritt
	maxAnhaenge    = 28 << 20          // der Dienst nimmt 40 MiB, Base64 braucht einen Drittel mehr
	maxAnhang      = 15 << 20
	maxAnzahl      = 12
)

// Browser füllt Online-Formulare aus. Vertrag: browser/README.md.
type Browser interface {
	Pruefen(ctx context.Context, a model.FormularAuftrag, dateien [][]byte) (BrowserErgebnis, error)
	Absenden(ctx context.Context, a model.FormularAuftrag, dateien [][]byte, fingerabdruck string) (BrowserErgebnis, error)
}

// BrowserErgebnis ist die Antwort des Browser-Diensts. Texte daraus sind fremder Inhalt.
type BrowserErgebnis struct {
	Zustand       string               `json:"zustand"`
	Grund         string               `json:"grund"`
	Felder        []model.FormularFeld `json:"felder"`
	Fingerabdruck string               `json:"fingerabdruck"`
	Abgesendet    bool                 `json:"abgesendet"`
	Screenshots   [][]byte             `json:"screenshots"` // Base64 in JSON
	URL           string               `json:"url"`
}

// nichtGesendet: der Dienst hat den Auftrag sicher nicht ausgeführt.
type nichtGesendet struct{ grund string }

func (e *nichtGesendet) Error() string { return e.grund }

type browserClient struct {
	basis, token string
	http         *http.Client
}

// NeuerBrowser baut den Client, nil ohne Adresse.
func NeuerBrowser(k config.Browser) Browser {
	if k.URL == "" {
		return nil
	}
	return &browserClient{basis: strings.TrimRight(k.URL, "/"), token: k.Token, http: &http.Client{
		Timeout: browserLimit,
		Transport: &http.Transport{
			Proxy:       nil, // der Dienst steht im selben Docker-Netz
			DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			// Go wiederholt eine Anfrage von selbst, wenn eine benutzte Verbindung abbricht. Hier nie.
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type browserDatei struct {
	Art    string `json:"art"`
	Name   string `json:"name"`
	Typ    string `json:"typ"`
	Inhalt string `json:"inhalt"`
}

func (c *browserClient) Pruefen(ctx context.Context, a model.FormularAuftrag, dateien [][]byte) (BrowserErgebnis, error) {
	return c.senden(ctx, "/pruefen", a, dateien, "")
}

func (c *browserClient) Absenden(ctx context.Context, a model.FormularAuftrag, dateien [][]byte, fingerabdruck string) (BrowserErgebnis, error) {
	return c.senden(ctx, "/absenden", a, dateien, fingerabdruck)
}

func (c *browserClient) senden(ctx context.Context, pfad string, a model.FormularAuftrag, dateien [][]byte, fingerabdruck string) (BrowserErgebnis, error) {
	var out BrowserErgebnis
	liste := make([]browserDatei, len(a.Dateien))
	for i, d := range a.Dateien {
		liste[i] = browserDatei{d.Art, d.Name, d.Typ, base64.StdEncoding.EncodeToString(dateien[i])}
	}
	roh, err := json.Marshal(map[string]any{"url": a.URL, "erlaubte_hosts": a.Hosts, "angaben": a.Angaben, "dateien": liste,
		"zuordnung": a.Zuordnung, "antworten": a.Antworten, "einwilligungen": a.Einwilligungen, "fingerabdruck": fingerabdruck})
	if err != nil {
		return out, &nichtGesendet{"Der Auftrag für den Browser-Dienst ist ungültig."}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.basis+pfad, bytes.NewReader(roh))
	if err != nil {
		return out, &nichtGesendet{"Die Adresse des Browser-Diensts ist ungültig."}
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		var netz *net.OpError
		if errors.As(err, &netz) && netz.Op == "dial" {
			return out, &nichtGesendet{"Der Browser-Dienst ist nicht erreichbar."}
		}
		return out, fmt.Errorf("Browser-Dienst: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return out, &nichtGesendet{"Der Browser-Dienst lehnt das Token ab (BROWSER_TOKEN)."}
	case http.StatusConflict:
		return out, &nichtGesendet{"Der Browser-Dienst ist gerade beschäftigt."}
	case http.StatusBadRequest, http.StatusNotFound, http.StatusLengthRequired, http.StatusRequestEntityTooLarge:
		return out, &nichtGesendet{fmt.Sprintf("Der Browser-Dienst nimmt den Auftrag nicht an (Status %d).", res.StatusCode)}
	default:
		return out, fmt.Errorf("Browser-Dienst: Status %d", res.StatusCode)
	}
	antwort, err := io.ReadAll(io.LimitReader(res.Body, maxBrowserAntw))
	if err != nil {
		return out, fmt.Errorf("Browser-Dienst: %w", err)
	}
	if err := json.Unmarshal(antwort, &out); err != nil {
		return out, errors.New("Browser-Dienst: Antwort nicht lesbar") // ohne Inhalt: er kann persönliche Angaben enthalten
	}
	return out, nil
}
