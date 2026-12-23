package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func TestSchluesselQuelle(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	st := store.New(d)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	anzahl := func() int { q, _ := st.Quellen(ctx); return len(q) }

	// Ohne Schlüssel: nichts wird angelegt.
	if err := schluesselQuelle(ctx, st, "Adzuna", model.ArtAdzuna, false, log); err != nil || anzahl() != 0 {
		t.Fatalf("ohne Schlüssel angelegt: err=%v anzahl=%d", err, anzahl())
	}
	// Mit Schlüssel: Quelle da, im Zustand ok.
	if err := schluesselQuelle(ctx, st, "Adzuna", model.ArtAdzuna, true, log); err != nil || anzahl() != 1 {
		t.Fatalf("mit Schlüssel nicht angelegt: err=%v anzahl=%d", err, anzahl())
	}
	// Schlüssel entfernt: die Quelle zeigt den Grund und läuft nicht.
	if err := schluesselQuelle(ctx, st, "Adzuna", model.ArtAdzuna, false, log); err != nil {
		t.Fatal(err)
	}
	q, _ := st.Quellen(ctx)
	if q[0].Zustand != model.ZustandFehler || q[0].ZustandGrund != keinSchluessel {
		t.Fatalf("Grund fehlt: %+v", q[0])
	}
	// Schlüssel wieder da: die Meldung verschwindet von selbst.
	if err := schluesselQuelle(ctx, st, "Adzuna", model.ArtAdzuna, true, log); err != nil {
		t.Fatal(err)
	}
	q, _ = st.Quellen(ctx)
	if q[0].Zustand != model.ZustandOK || q[0].ZustandGrund != "" {
		t.Fatalf("Meldung blieb stehen: %+v", q[0])
	}
}

func TestMailEinrichten(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	st := store.New(d)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	quellen := func() []model.Quelle { q, _ := st.Quellen(ctx); return q }

	// Ohne Zugangsdaten: keine Quelle, kein Adapter.
	adapter := map[string]crawler.Adapter{}
	if err := mailEinrichten(ctx, st, config.Mail{User: "me@example.com"}, adapter, log); err != nil || len(adapter) != 0 || len(quellen()) != 0 {
		t.Fatalf("ohne Zugangsdaten: err=%v adapter=%d quellen=%d", err, len(adapter), len(quellen()))
	}

	// Der MCP hat schon eine Quelle der Art mail angelegt: die wird genommen.
	if _, err := st.QuelleAnlegen(ctx, "Meine Mails", model.ArtMail, ""); err != nil {
		t.Fatal(err)
	}
	k := config.Mail{User: "me@example.com", Passwort: "geheim", Absender: []string{"alerts@example.com"}}
	if err := mailEinrichten(ctx, st, k, adapter, log); err != nil {
		t.Fatal(err)
	}
	if adapter[model.ArtMail] == nil || len(quellen()) != 1 || quellen()[0].Name != "Meine Mails" {
		t.Fatalf("vorhandene Quelle nicht genommen: adapter=%v quellen=%+v", adapter, quellen())
	}

	// Zugangsdaten entfernt: Quelle bleibt, zeigt den Grund, kein Adapter.
	adapter = map[string]crawler.Adapter{}
	if err := mailEinrichten(ctx, st, config.Mail{}, adapter, log); err != nil {
		t.Fatal(err)
	}
	if q := quellen(); len(adapter) != 0 || len(q) != 1 || q[0].ZustandGrund != keinSchluessel {
		t.Fatalf("ohne Zugangsdaten nach Einrichtung: %+v", q)
	}
}
