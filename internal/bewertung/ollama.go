// Paket bewertung bewertet neue Stellen mit einem lokalen Sprachmodell im Heimnetz.
// Gesprochen wird nur die Ollama-API (POST /api/chat). Keine Cloud-Dienste, keine Werkzeuge
// für das Modell: es bekommt Text und liefert Text.
package bewertung

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Fehlerarten. Der Dienst entscheidet je nach Art, wie es weitergeht.
var (
	// ErrNichtErreichbar: der Server antwortet nicht. Der Lauf bricht still ab, der nächste versucht es neu.
	ErrNichtErreichbar = errors.New("Modell-Server nicht erreichbar")
	// ErrNichtLadbar: das Modell lässt sich nicht laden (meist zu wenig Speicher). Dann kommt das nächste, kleinere.
	ErrNichtLadbar = errors.New("Modell nicht ladbar")
	// ErrUnbrauchbar: der Server antwortet, aber die Antwort taugt nicht (auch bei Zeitlimit).
	ErrUnbrauchbar = errors.New("Antwort unbrauchbar")
)

// Vorgaben, die Stellwerk nicht einstellbar macht.
const (
	kontextGroesse = 12288 // num_ctx: genug für Profil und Inserat, begrenzt den Speicher des Modells
	maxAntwort     = 1 << 20
	verbindungZeit = 10 * time.Second
)

// Client spricht mit einem Ollama-Server.
type Client struct {
	basis   string
	modelle []string // nach Vorzug, das grösste zuerst
	limit   time.Duration
	http    *http.Client
}

// NeuClient prüft die Adresse (nur http und https, ohne Zugangsdaten in der Adresse) und baut den Client.
func NeuClient(adresse string, modelle []string, zeitlimit time.Duration) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(adresse))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("STELLWERK_LLM_URL muss eine http- oder https-Adresse sein, ohne Benutzer und Parameter")
	}
	if zeitlimit <= 0 {
		return nil, errors.New("STELLWERK_LLM_ZEITLIMIT muss grösser als 0 sein")
	}
	return &Client{
		basis:   strings.TrimRight(u.String(), "/"),
		modelle: modelle,
		limit:   zeitlimit,
		http: &http.Client{
			Transport: &http.Transport{
				// Das Modell steht im Heimnetz: nie über einen Proxy. Ein toter Server soll schnell auffallen.
				Proxy:       nil,
				DialContext: (&net.Dialer{Timeout: verbindungZeit}).DialContext,
			},
			// Eine Weiterleitung ist ein Fehler, kein Umweg.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

type nachricht struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatAnfrage struct {
	Model     string          `json:"model"`
	Messages  []nachricht     `json:"messages"`
	Stream    bool            `json:"stream"`
	Format    json.RawMessage `json:"format"`
	Options   map[string]any  `json:"options"`
	KeepAlive string          `json:"keep_alive"`
}

type chatAntwort struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Done       bool   `json:"done"`
	DoneReason string `json:"done_reason"`
	Zaehler
}

// Zaehler sind die Messwerte, die Ollama in der Antwort mitgibt (Dauern in Nanosekunden).
type Zaehler struct {
	LadeDauer       int64 `json:"load_duration"`
	PromptAnzahl    int64 `json:"prompt_eval_count"`
	PromptDauer     int64 `json:"prompt_eval_duration"`
	ErzeugungAnzahl int64 `json:"eval_count"`
	ErzeugungDauer  int64 `json:"eval_duration"`
}

// chat stellt eine Frage und gibt den Antworttext zurück. Das Schema erzwingt die Form der Antwort.
// keepAlive sagt, wie lange das Modell danach geladen bleibt (z. B. «2m»).
func (c *Client) chat(ctx context.Context, modell, system, nutzer, keepAlive string) (string, error) {
	text, _, err := c.chatMitZaehlern(ctx, modell, antwortSchema, system, nutzer, keepAlive)
	return text, err
}

// chatMitZaehlern wie chat, dazu die Zähler des Servers (auch bei einer abgeschnittenen Antwort).
func (c *Client) chatMitZaehlern(ctx context.Context, modell, schema, system, nutzer, keepAlive string) (string, Zaehler, error) {
	var a chatAntwort
	err := c.post(ctx, "/api/chat", chatAnfrage{
		Model:     modell,
		Messages:  []nachricht{{"system", system}, {"user", nutzer}},
		Stream:    false,
		Format:    json.RawMessage(schema),
		Options:   map[string]any{"temperature": 0, "num_ctx": kontextGroesse},
		KeepAlive: keepAlive,
	}, &a)
	if err != nil {
		return "", Zaehler{}, err
	}
	if !a.Done || a.DoneReason == "length" {
		return "", a.Zaehler, fmt.Errorf("%w: Antwort abgeschnitten", ErrUnbrauchbar)
	}
	return a.Message.Content, a.Zaehler, nil
}

// geladen fragt, wie viel Speicher ein geladenes Modell belegt (GET /api/ps, Bytes).
// ok ist false, wenn das Modell nicht in der Liste steht.
func (c *Client) geladen(ctx context.Context, modell string) (gesamt, vram int64, ok bool, err error) {
	var a struct {
		Models []struct {
			Name     string `json:"name"`
			Model    string `json:"model"`
			Size     int64  `json:"size"`
			SizeVRAM int64  `json:"size_vram"`
		} `json:"models"`
	}
	if err := c.rufen(ctx, http.MethodGet, "/api/ps", nil, &a); err != nil {
		return 0, 0, false, err
	}
	for _, m := range a.Models {
		// Ollama hängt ohne Angabe ":latest" an.
		if m.Name == modell || m.Model == modell || m.Name == modell+":latest" {
			return m.Size, m.SizeVRAM, true, nil
		}
	}
	return 0, 0, false, nil
}

// entladen wirft das Modell sofort aus dem Speicher (leere Anfrage mit keep_alive 0).
func (c *Client) entladen(ctx context.Context, modell string) error {
	return c.post(ctx, "/api/generate", map[string]any{"model": modell, "keep_alive": 0}, nil)
}

// post schickt JSON und liest die Antwort. Die Fehler sind in die drei Arten oben eingeteilt.
// Die Adresse und Texte aus der Anfrage stehen nie in einer Fehlermeldung.
func (c *Client) post(ctx context.Context, pfad string, anfrage, ziel any) error {
	return c.rufen(ctx, http.MethodPost, pfad, anfrage, ziel)
}

// rufen ist post für beide Methoden; bei GET gibt es keinen Körper (anfrage nil).
func (c *Client) rufen(ctx context.Context, methode, pfad string, anfrage, ziel any) error {
	var body []byte
	if anfrage != nil {
		var err error
		if body, err = json.Marshal(anfrage); err != nil {
			return err
		}
	}
	ctx, abbrechen := context.WithTimeout(ctx, c.limit)
	defer abbrechen()
	req, err := http.NewRequestWithContext(ctx, methode, c.basis+pfad, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if anfrage != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return fmt.Errorf("%w: Zeitlimit", ErrUnbrauchbar)
		case ctx.Err() != nil:
			return ctx.Err()
		}
		return ErrNichtErreichbar
	}
	defer resp.Body.Close()
	roh, err := io.ReadAll(io.LimitReader(resp.Body, maxAntwort))
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: Zeitlimit", ErrUnbrauchbar)
		}
		return ErrNichtErreichbar
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusInternalServerError:
		// Ollama meldet zu wenig Speicher als 500 mit einem Text im Feld «error»; ein unbekanntes
		// Modell als 404. Beides heisst: dieses Modell geht nicht, das nächste versuchen.
		return fmt.Errorf("%w (HTTP %d: %s)", ErrNichtLadbar, resp.StatusCode, serverText(roh))
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("%w (HTTP %d)", ErrNichtErreichbar, resp.StatusCode)
	default:
		return fmt.Errorf("%w (HTTP %d)", ErrUnbrauchbar, resp.StatusCode)
	}
	if ziel == nil {
		return nil
	}
	if err := json.Unmarshal(roh, ziel); err != nil {
		return fmt.Errorf("%w: kein JSON", ErrUnbrauchbar)
	}
	return nil
}

// serverText holt den Fehlertext des Servers fürs Log, gekürzt.
func serverText(roh []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(roh, &e)
	return kuerzen(e.Error, 200)
}

// kuerzen schneidet nach n Zeichen (nicht Bytes) ab.
func kuerzen(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
