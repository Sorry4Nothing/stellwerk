package firmen

import (
	"context"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// portalVerbot ist der Fehler für Portale, die automatisches Lesen verbieten. Er gilt wie ein Verbot
// durch robots.txt (errors.Is mit crawler.ErrNichtErlaubt): die Quelle wird angehalten.
type portalVerbot struct{}

func (portalVerbot) Error() string {
	return "Dieses Portal verbietet automatisches Lesen, Stellwerk ruft es nie ab"
}
func (portalVerbot) Is(ziel error) bool { return ziel == crawler.ErrNichtErlaubt }

// Abrufen ist der eine Weg, auf dem Firmen-Adapter und Entdeckung Seiten holen. Gesperrte Portale
// (model.PortalGesperrt) lehnt es ab, bevor eine Anfrage entsteht. Umleitungen auf einen anderen Host
// folgt der Client nie; landet eine Antwort trotzdem auf einem gesperrten Portal, wird sie verworfen.
func Abrufen(ctx context.Context, h Holer, adresse string) (*crawler.Antwort, error) {
	if model.PortalGesperrt(adresse) {
		return nil, portalVerbot{}
	}
	a, err := h.Holen(ctx, adresse)
	if err == nil && model.PortalGesperrt(a.URL) {
		return nil, portalVerbot{}
	}
	return a, err
}
