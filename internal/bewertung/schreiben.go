package bewertung

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
)

// maxEingabe begrenzt Anweisung und Frage, damit mit der Antwort alles in num_ctx passt: deutscher Text braucht
// rund ein Token je drei Zeichen, 1500 Token bleiben für die Antwort. Ollama kürzt zu lange Eingaben sonst still.
const maxEingabe = 3 * (kontextGroesse - 1500)

// Schreiben stellt eine Frage für das Anschreiben und nennt das Modell, das geantwortet hat. Die Modelle kommen der
// Reihe nach dran; geht eines nicht, übernimmt das nächste. Ist der Server weg, hilft kein anderes Modell.
func (c *Client) Schreiben(ctx context.Context, schema, system, nutzer string) (antwort, modell string, err error) {
	if utf8.RuneCountInString(system)+utf8.RuneCountInString(nutzer) > maxEingabe {
		return "", "", fmt.Errorf("%w: Eingabe zu lang", ErrUnbrauchbar)
	}
	fehler := error(ErrNichtLadbar)
	for i, m := range c.modelle {
		text, z, err := c.chatMitZaehlern(ctx, m, schema, system, nutzer, keepAliveZwischen)
		if err == nil && z.PromptAnzahl >= kontextGroesse-1 {
			err = fmt.Errorf("%w: Eingabe gekürzt", ErrUnbrauchbar)
		}
		if err == nil {
			return text, m, nil
		}
		if i == 0 {
			fehler = nil
		}
		fehler = errors.Join(fehler, err)
		if ctx.Err() != nil || errors.Is(err, ErrNichtErreichbar) {
			break
		}
	}
	if errors.Is(fehler, ErrNichtErreichbar) || errors.Is(fehler, ErrNichtLadbar) && !errors.Is(fehler, ErrUnbrauchbar) {
		fehler = fmt.Errorf("%w: %w", anschreiben.ErrNichtErreichbar, fehler)
	}
	return "", "", fehler
}

// Entladen wirft die Modelle dieses Clients aus dem Speicher (für die Probe, bevor das nächste kommt).
func (c *Client) Entladen(ctx context.Context) error {
	var fehler error
	for _, m := range c.modelle {
		fehler = errors.Join(fehler, c.entladen(ctx, m))
	}
	return fehler
}
