// Stellwerk sucht Stellen, filtert sie grob und führt Bewerbungen.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/api"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/dossier"
	"github.com/Sorry4Nothing/stellwerk/internal/server"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
	"github.com/Sorry4Nothing/stellwerk/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("Programm beendet", "fehler", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}

	// Bei Strg+C oder docker stop sauber herunterfahren.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d, err := db.Oeffnen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	st := store.New(d)

	apiHandler, err := api.Handler(api.Deps{
		Store:          st,
		Log:            log,
		Token:          cfg.Token,
		Vorfilter:      vorfilter.Neu(cfg.Datei.Vorfilter),
		Dossier:        dossier.Neu(st, cfg.DatenOrdner),
		ProfilPfad:     cfg.ProfilPfad,
		StammdatenPfad: cfg.StammdatenPfad,
	})
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", server.Health)
	mux.Handle("/api/", apiHandler)
	mux.Handle("/", web.Handler())
	srv := server.Neu(cfg.Adresse, mux)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("Server startet", "adresse", cfg.Adresse)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
