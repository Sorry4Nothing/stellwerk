package main

import (
	"context"
	"log/slog"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/mail"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// mailName ist der Name der Quelle, wenn noch keine Quelle der Art mail existiert.
const mailName = "Job-Mails"

// mailEinrichten trägt die Quelle für die Job-Mails ein und setzt den Adapter, wenn die
// Zugangsdaten da sind. Ohne sie gibt es keinen Adapter und keine Verbindung; eine schon
// vorhandene Quelle zeigt dann «Kein Schlüssel eingerichtet». Existiert schon eine Quelle der
// Art mail (der MCP kann eine anlegen), wird sie genommen, es kommt keine zweite dazu.
func mailEinrichten(ctx context.Context, st *store.Store, k config.Mail, adapter map[string]crawler.Adapter, log *slog.Logger) error {
	name := mailName
	quellen, err := st.Quellen(ctx)
	if err != nil {
		return err
	}
	for _, q := range quellen {
		if q.Art == model.ArtMail {
			name = q.Name
			break
		}
	}
	if err := schluesselQuelle(ctx, st, name, model.ArtMail, k.Eingerichtet(), log); err != nil {
		return err
	}
	if k.Eingerichtet() {
		adapter[model.ArtMail] = mail.Neu(k, st, mail.Optionen{Log: log})
	}
	return nil
}
