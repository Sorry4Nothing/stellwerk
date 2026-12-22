package main

import (
	"context"
	"log/slog"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// keinSchluessel steht als Grund bei einer Quelle, deren Schlüssel in der Umgebung fehlt.
const keinSchluessel = "Kein Schlüssel eingerichtet"

// schluesselQuelle legt die Quelle an, wenn der Schlüssel gesetzt ist, und nimmt eine
// frühere Meldung «kein Schlüssel» zurück. Ohne Schlüssel wird nichts angelegt; eine
// schon vorhandene Quelle (Schlüssel wurde entfernt) zeigt den Grund und läuft nicht.
// Der Schlüssel selbst kommt hier nie vor.
func schluesselQuelle(ctx context.Context, st *store.Store, name, art string, hatSchluessel bool, log *slog.Logger) error {
	if !hatSchluessel {
		quellen, err := st.Quellen(ctx)
		if err != nil {
			return err
		}
		for _, q := range quellen {
			if q.Name == name && q.Art == art && q.ZustandGrund != keinSchluessel {
				log.Info("Quelle ohne Schlüssel bleibt aus", "quelle", name)
				return st.QuelleZustandSetzen(ctx, q.ID, model.ZustandFehler, keinSchluessel)
			}
		}
		return nil
	}
	q, err := st.QuelleAnlegen(ctx, name, art, "")
	if err != nil {
		return err
	}
	if q.ZustandGrund == keinSchluessel {
		return st.QuelleZustandSetzen(ctx, q.ID, model.ZustandOK, "")
	}
	return nil
}
