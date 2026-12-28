package vorlage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	pdfLimit   = 190 * time.Second // der Dienst wartet bis 120 s, druckt bis 30 s und räumt bis 20 s auf
	maxAnfrage = 8 << 20           // Grenze des Diensts
	maxAntwort = 32 << 20
)

// Drucker macht aus Angaben und Brief die PDF. Vertrag mit dem Dienst: browser/README.md.
type Drucker struct {
	url, token string
	http       *http.Client
}

// NeuerDrucker liefert nil ohne Adresse.
func NeuerDrucker(k config.Browser) *Drucker {
	if k.URL == "" {
		return nil
	}
	return &Drucker{url: strings.TrimRight(k.URL, "/") + "/pdf", token: k.Token, http: &http.Client{
		Timeout: pdfLimit,
		Transport: &http.Transport{
			Proxy:             nil, // der Dienst steht im selben Docker-Netz
			DialContext:       (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Dateien sind die fertigen PDF. Anschreiben und Bewerbung sind nil ohne Brief.
type Dateien struct{ Anschreiben, Lebenslauf, Bewerbung, Einspaltig []byte }

// ZuLang: der Text passt nicht auf die Seite. Saetze sind für den Nutzer, ohne Punkt am Schluss.
type ZuLang struct{ Saetze []string }

func (e *ZuLang) Error() string { return strings.Join(e.Saetze, ". ") + "." }

// NichtErreichbar: der Dienst hat nicht gedruckt, ein späterer Versuch kann klappen. Grund ist ein Satz für den Nutzer.
type NichtErreichbar struct{ Grund string }

func (e *NichtErreichbar) Error() string { return e.Grund }

// Erzeugen druckt alle Dokumente, je eine Anfrage. Fehler sind *ZuLang, *NichtErreichbar, ein Abbruch über ctx
// oder ein Satz für den Nutzer. Keiner enthält Angaben.
func (d *Drucker) Erzeugen(ctx context.Context, l angaben.Lebenslauf, brief *model.BriefFertig, foto []byte) (Dateien, error) {
	var out Dateien
	s, err := htmlBauen(l, brief, foto)
	if err != nil {
		return out, err
	}
	// Die Bewerbung kommt nach ihren Teilen: ist einer zu lang, stehen dann schon alle Sätze fest.
	var saetze []string
	for _, t := range []struct {
		html   []byte
		ziel   *[]byte
		seiten int // 0 = beliebig
		brief  bool
	}{
		{s.anschreiben, &out.Anschreiben, 1, true},
		{s.lebenslauf, &out.Lebenslauf, 2, false},
		{s.bewerbung, &out.Bewerbung, 3, true},
		{s.einspaltig, &out.Einspaltig, 0, false},
	} {
		if t.html == nil {
			continue
		}
		if t.ziel == &out.Bewerbung && len(saetze) > 0 {
			break
		}
		b, lang, err := d.drucken(ctx, t.html)
		if err != nil {
			return Dateien{}, err
		}
		if len(lang) > 0 {
			for _, u := range lang {
				if satz := u.satz(t.brief); !slices.Contains(saetze, satz) {
					saetze = append(saetze, satz)
				}
			}
			continue
		}
		if n := seitenZahl(b); n < 1 || t.seiten > 0 && n != t.seiten {
			return Dateien{}, errors.New("Der Browser-Dienst hat ein PDF mit falscher Seitenzahl geliefert.")
		}
		*t.ziel = b
	}
	if len(saetze) > 0 {
		return Dateien{}, &ZuLang{saetze}
	}
	return out, nil
}

type ueberlauf struct {
	Seite int    `json:"seite"`
	Teil  string `json:"teil"`
}

func (u ueberlauf) satz(mitBrief bool) string {
	if u.Teil == "brief" {
		return "Anschreiben: Der Brief ist zu lang"
	}
	if mitBrief {
		u.Seite-- // Seite 1 ist das Anschreiben
	}
	was := "Der Hauptteil"
	if u.Teil == "rand" {
		was = "Die Randspalte"
	}
	return fmt.Sprintf("Lebenslauf, Seite %d: %s ist zu lang", u.Seite, was)
}

func (d *Drucker) drucken(ctx context.Context, html []byte) ([]byte, []ueberlauf, error) {
	var roh bytes.Buffer
	enc := json.NewEncoder(&roh)
	enc.SetEscapeHTML(false) // sonst braucht jedes < sechs Zeichen
	if err := enc.Encode(map[string]string{"html": string(html)}); err != nil {
		return nil, nil, errors.New("Das Dokument lässt sich nicht an den Browser-Dienst schicken.")
	}
	if roh.Len() > maxAnfrage {
		return nil, nil, errors.New("Das Dokument ist zu gross. Nimm ein kleineres Foto.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, &roh)
	if err != nil {
		return nil, nil, &NichtErreichbar{"Die Adresse des Browser-Diensts ist ungültig."}
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.http.Do(req)
	if err != nil {
		return nil, nil, netzFehler(ctx, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, nil, &NichtErreichbar{"Der Browser-Dienst lehnt das Token ab (BROWSER_TOKEN)."}
	case http.StatusNotFound:
		return nil, nil, &NichtErreichbar{"Der Browser-Dienst kann noch keine PDF erzeugen. Bring ihn auf den neuen Stand."}
	case http.StatusConflict:
		return nil, nil, &NichtErreichbar{"Der Browser-Dienst ist gerade beschäftigt."}
	case http.StatusGatewayTimeout:
		return nil, nil, &NichtErreichbar{"Der Browser-Dienst hat zu lange gebraucht."}
	default:
		return nil, nil, fmt.Errorf("Der Browser-Dienst konnte das PDF nicht erzeugen (Status %d).", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAntwort))
	if err != nil {
		return nil, nil, netzFehler(ctx, err)
	}
	var antwort struct {
		PDF    []byte      `json:"pdf"`
		ZuLang []ueberlauf `json:"zu_lang"`
	}
	if json.Unmarshal(b, &antwort) != nil || len(antwort.ZuLang) == 0 && !bytes.HasPrefix(antwort.PDF, []byte("%PDF")) {
		return nil, nil, errors.New("Die Antwort des Browser-Diensts ist nicht lesbar.")
	}
	return antwort.PDF, antwort.ZuLang, nil
}

func netzFehler(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	var netz net.Error
	if errors.As(err, &netz) && netz.Timeout() {
		return &NichtErreichbar{"Der Browser-Dienst hat zu lange gebraucht."}
	}
	return &NichtErreichbar{"Der Browser-Dienst ist nicht erreichbar."}
}

// seitenZahl liefert 0, wenn das PDF nicht lesbar ist.
func seitenZahl(b []byte) (n int) {
	defer func() {
		if recover() != nil { // die PDF-Bibliothek bricht bei kaputten Dateien so ab
			n = 0
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return 0
	}
	return r.NumPage()
}
