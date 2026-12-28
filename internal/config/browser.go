package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Browser sind die Angaben zum Browser-Dienst, der Online-Formulare ausfüllt.
type Browser struct {
	URL   string // STELLWERK_BROWSER_URL, leer = aus
	Token string // BROWSER_TOKEN, derselbe Wert wie beim Dienst, nie loggen
}

func browserLaden(env func(string) string) (Browser, error) {
	b := Browser{URL: strings.TrimSpace(env("STELLWERK_BROWSER_URL")), Token: env("BROWSER_TOKEN")}
	if b.URL == "" {
		return b, nil
	}
	u, err := url.Parse(b.URL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return b, errors.New("STELLWERK_BROWSER_URL ungültig, erwartet eine Adresse wie http://browser:8090")
	}
	if len(b.Token) < MinTokenLaenge {
		return b, fmt.Errorf("BROWSER_TOKEN fehlt oder ist kürzer als %d Zeichen (nötig, weil STELLWERK_BROWSER_URL gesetzt ist)", MinTokenLaenge)
	}
	return b, nil
}
