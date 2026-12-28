// Paket entwurf führt vom Menschen gelieferte Angaben zu Anschreiben und Lebenslauf. Es verschickt nichts.
package entwurf

import (
	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Teile zum Bau des Dienstes.
type Teile struct {
	Store   *store.Store
	Angaben *angaben.Speicher
}

type Dienst struct{ Teile }

func Neu(t Teile) *Dienst { return &Dienst{Teile: t} }
