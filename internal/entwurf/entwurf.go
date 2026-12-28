// Paket entwurf führt vom Menschen gelieferte Angaben zu Anschreiben und Lebenslauf. Es verschickt nichts.
package entwurf

import (
	"context"
	"log/slog"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

const druckLimit = 50 * time.Second // der Server beendet eine Anfrage nach 60 Sekunden

// Drucker macht aus Angaben und Brief die PDF (vorlage.Drucker).
type Drucker interface {
	Erzeugen(ctx context.Context, l angaben.Lebenslauf, brief *model.BriefFertig, foto []byte) (vorlage.Dateien, error)
}

// Teile zum Bau des Dienstes.
type Teile struct {
	Store   *store.Store
	Angaben *angaben.Speicher
	Drucker Drucker // nil = Browser-Dienst nicht eingerichtet
	Log     *slog.Logger
}

type Dienst struct{ Teile }

func Neu(t Teile) *Dienst {
	if t.Log == nil {
		t.Log = slog.Default()
	}
	return &Dienst{Teile: t}
}
