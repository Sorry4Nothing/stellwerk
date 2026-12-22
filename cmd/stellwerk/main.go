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

	deps := api.Deps{
		Store:          st,
		Log:            log,
		Token:          cfg.Token,
		Vorfilter:      vorfilter.Neu(cfg.Datei.Vorfilter),
		Dossier:        dossier.Neu(st, cfg.DatenOrdner),
		ProfilPfad:     cfg.ProfilPfad,
		StammdatenPfad: cfg.StammdatenPfad,
	}

	// Dashboard-Port: Oberfläche und API ohne Token. Das Netz ist hier die
	// Zugangskontrolle: dieser Port gehört nur ins Heimnetz oder ins Tailscale,
	// nie ins Internet.
	dashAPI, err := api.HandlerOhneAnmeldung(deps)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", server.Health)
	mux.Handle("/api/", dashAPI)
	mux.Handle("/", web.Handler())
	srvs := []*http.Server{server.Neu(cfg.Adresse, mux)}

	// API-Port mit Token für den MCP-Server, nur wenn STELLWERK_API_ADRESSE
	// gesetzt ist. Nicht nach aussen veröffentlichen.
	if cfg.APIAdresse != "" {
		tokenAPI, err := api.Handler(deps)
		if err != nil {
			return err
		}
		apiMux := http.NewServeMux()
		apiMux.Handle("/api/", tokenAPI)
		srvs = append(srvs, server.Neu(cfg.APIAdresse, apiMux))
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, s := range srvs {
			_ = s.Shutdown(shutdownCtx)
		}
	}()

	// Jeder Server läuft in einer eigenen Goroutine; der erste Fehler beendet das Programm.
	fehler := make(chan error, len(srvs))
	for _, s := range srvs {
		log.Info("Server startet", "adresse", s.Addr)
		go func() { fehler <- s.ListenAndServe() }()
	}
	for range srvs {
		if err := <-fehler; err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop()
			return err
		}
	}
	return nil
}
