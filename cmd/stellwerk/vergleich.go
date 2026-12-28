package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/Sorry4Nothing/stellwerk/internal/bewertung"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// vergleichen ist «stellwerk bewertung-vergleich»: dieselben Stellen mit mehreren Modellen bewerten
// und nebeneinander zeigen. Es liest nur und schreibt nichts in die Datenbank. Die Tabellen gehen
// nach stdout (sie enthalten Inhalte aus der Datenbank), geloggt wird nichts davon.
func vergleichen(log *slog.Logger, args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("bewertung-vergleich", flag.ContinueOnError)
	modelle := fs.String("modelle", "", "Modelle, mit Komma getrennt (Vorgabe: STELLWERK_LLM_MODELLE)")
	stellen := fs.String("stellen", "", "Stellen-IDs, mit Komma getrennt, zum Beispiel 1,5,16")
	erwartet := fs.String("erwartet", "", "erwartete Matches, zum Beispiel 1=91,5=80")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ids, err := idsLesen(*stellen)
	if err != nil {
		return err
	}
	soll, err := erwartetLesen(*erwartet, ids)
	if err != nil {
		return err
	}

	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.LLMURL == "" {
		return errors.New("STELLWERK_LLM_URL ist nicht gesetzt: ohne Adresse des Modell-Servers gibt es nichts zu vergleichen")
	}
	liste := cfg.LLMModelle
	if *modelle != "" {
		liste = nil
		for _, m := range strings.Split(*modelle, ",") {
			if m = strings.TrimSpace(m); m != "" {
				liste = append(liste, m)
			}
		}
	}
	if len(liste) == 0 {
		return errors.New("keine Modelle: -modelle angeben oder STELLWERK_LLM_MODELLE setzen")
	}
	llm, err := bewertung.NeuClient(cfg.LLMURL, liste, cfg.LLMZeitlimit)
	if err != nil {
		return err
	}

	// Strg+C beendet sauber: das laufende Modell wird noch entladen.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d, err := db.Oeffnen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	st := store.New(d)
	einst := &einstellungen.Dienst{Store: st, Datei: cfg.Datei, Log: log, Profil: &vorfilter.ProfilDatei{Pfad: cfg.ProfilPfad, Log: log}}
	v := &bewertung.Vergleich{Store: st, Client: llm, ProfilPfad: cfg.ProfilPfad, PromptPfad: cfg.BewertungPrompt, MinPensum: einst.Vorfilter(ctx).MinPensum, Erwartet: soll, Log: log}
	return v.Ausfuehren(ctx, ids, aus)
}

func idsLesen(s string) ([]int64, error) {
	var ids []int64
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		id, err := strconv.ParseInt(t, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("-stellen: %q ist keine Stellen-ID", t)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("-stellen fehlt, zum Beispiel -stellen 1,5,16")
	}
	return ids, nil
}

// erwartetLesen liest «1=91,5=80». Jede Stelle muss auch in -stellen stehen.
func erwartetLesen(s string, ids []int64) (map[int64]int, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	dabei := map[int64]bool{}
	for _, id := range ids {
		dabei[id] = true
	}
	soll := map[int64]int{}
	for _, t := range strings.Split(s, ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(t), "=")
		id, err1 := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
		m, err2 := strconv.Atoi(strings.TrimSpace(b))
		if !ok || err1 != nil || err2 != nil || m < 0 || m > 100 {
			return nil, fmt.Errorf("-erwartet: %q passt nicht zu «Stelle=Match» (Match 0 bis 100)", t)
		}
		if !dabei[id] {
			return nil, fmt.Errorf("-erwartet: Stelle %d steht nicht in -stellen", id)
		}
		soll[id] = m
	}
	return soll, nil
}
