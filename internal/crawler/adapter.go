// Paket crawler enthält die gemeinsame Schnittstelle der Quellen-Adapter und
// den höflichen HTTP-Client, den alle Adapter benutzen.
//
// Regeln, die der Client erzwingt (ein Adapter kann sie nicht umgehen):
//   - robots.txt einhalten
//   - höchstens eine Anfrage pro 5 Sekunden und Host
//   - ehrlicher User-Agent
//   - bei 403, 429 oder Captcha stoppen (ErrGesperrt), nie umgehen
package crawler

import (
	"context"
	"errors"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// ErrGesperrt heisst: die Quelle hat den Zugriff verweigert oder gebremst
// (HTTP 403 oder 429, Captcha). Der Runner hält die Quelle an. Es wird nie
// ein zweiter Versuch mit anderer Adresse oder anderer Kennung gemacht.
var ErrGesperrt = errors.New("Quelle sperrt den Zugriff")

// ErrNichtErlaubt heisst: robots.txt verbietet diese Adresse oder die Datei
// ist nicht lesbar. Die Seite wird nicht abgerufen.
var ErrNichtErlaubt = errors.New("Lesen laut robots.txt nicht erlaubt")

// Teillauf kann ein Adapter zusätzlich erfüllen, der pro Lauf nur einen Ausschnitt
// liest (begrenzte Seiten, rotierende Suchbegriffe). Der Runner markiert dann keine
// Stelle als abgelaufen: dass sie in diesem Ausschnitt fehlt, heisst nichts.
type Teillauf interface {
	Teillauf() bool
}

// Adapter liest eine Art von Quelle aus. Ein Adapter hält keinen Zustand
// zwischen den Läufen und fasst die Datenbank nicht an: er liefert nur Stellen.
type Adapter interface {
	// Art ist model.ArtPortal, model.ArtFirma oder model.ArtMail.
	Art() string

	// Suchen liest die Quelle q. Alle Abrufe laufen über c. Gibt der Client
	// ErrGesperrt oder ErrNichtErlaubt zurück, reicht der Adapter den Fehler
	// unverändert (oder mit %w) weiter. Teilergebnisse darf er zusammen mit
	// einem Fehler zurückgeben, der Runner übernimmt sie.
	Suchen(ctx context.Context, q model.Quelle, c *Client, suche config.Suche) ([]model.NeueStelle, error)
}
