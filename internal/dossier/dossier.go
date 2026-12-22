// Paket dossier erzeugt Anschreiben und Lebenslauf. Hier steht nur der Platzhalter
// aus dem Grundgerüst: Issue «Dossier» ersetzt den Inhalt dieser Datei.
package dossier

import (
	"context"
	"errors"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

var errNochNicht = errors.New("dossier: noch nicht umgesetzt")

// Dienst erfüllt api.DossierDienst.
type Dienst struct {
	store  *store.Store
	ordner string
}

// Neu erstellt den Dienst. ordner ist der Ablageort der Dateien (STELLWERK_DATEN).
func Neu(s *store.Store, ordner string) *Dienst { return &Dienst{store: s, ordner: ordner} }

func (d *Dienst) TextAblegen(context.Context, int64, string) (model.Dossier, error) {
	return model.Dossier{}, errNochNicht
}

func (d *Dienst) Erzeugen(context.Context, int64, int) (model.Dossier, error) {
	return model.Dossier{}, errNochNicht
}

func (d *Dienst) Datei(context.Context, int64, int, string) (string, error) {
	return "", errNochNicht
}
