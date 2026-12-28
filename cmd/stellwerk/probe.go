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
	"strings"
	"syscall"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/bewertung"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// probieren ist «stellwerk anschreiben-probe»: schreibt für die genannten Stellen Probebriefe und zeigt sie je Modell
// nebeneinander. Es liest die Datenbank nur und ändert nichts an den Stellen. Die Briefe gehen nach stdout, nie ins Log.
func probieren(log *slog.Logger, args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("anschreiben-probe", flag.ContinueOnError)
	modelle := fs.String("modelle", "", "Modelle, mit Komma getrennt (Vorgabe: STELLWERK_LLM_MODELLE)")
	stellen := fs.String("stellen", "", "Stellen-IDs, mit Komma getrennt, zum Beispiel 1,5,16")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ids, err := idsLesen(*stellen)
	if err != nil {
		return err
	}
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.LLMURL == "" {
		return errors.New("STELLWERK_LLM_URL ist nicht gesetzt: ohne Adresse des Modell-Servers gibt es keine Probe")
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
	a, err := angaben.NeuerSpeicher(cfg.DatenOrdner).Aktuell()
	if err != nil {
		return err
	}

	// Strg+C beendet sauber: das laufende Modell wird noch entladen.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d, err := db.OeffnenNurLesen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	st := store.New(d)
	e, err := (&einstellungen.Dienst{Store: st, Datei: cfg.Datei, Log: log}).Lesen(ctx)
	if err != nil {
		return err
	}
	p := probe{Store: st, Einstellungen: e, Angaben: a, URL: cfg.LLMURL, Modelle: liste, Zeitlimit: cfg.LLMZeitlimit, Log: log}
	return p.ausfuehren(ctx, ids, aus)
}

type probe struct {
	Store         *store.Store
	Einstellungen model.Einstellungen // Floskeln und Sperrwörter gelten wie beim richtigen Schreiben
	Angaben       angaben.Angaben
	URL           string
	Modelle       []string
	Zeitlimit     time.Duration
	Log           *slog.Logger // nur Modellnamen und Fehlerarten, nie Inhalte
}

// probeBrief ist das Ergebnis einer Stelle bei einem Modell.
type probeBrief struct {
	Vorgabe anschreiben.Vorgabe
	Dauer   time.Duration
	Fehler  string // gesetzt, wenn es keinen Brief gibt
}

// ausfuehren läuft Modell für Modell, damit jedes nur einmal geladen wird. Bei Abbruch zeigt es, was da ist.
func (p probe) ausfuehren(ctx context.Context, ids []int64, aus io.Writer) error {
	if p.Angaben.Brief == nil || p.Angaben.Lebenslauf == nil {
		return errors.New("Angaben fehlen: zuerst lebenslauf.json und brief.json im Dashboard hochladen")
	}
	vorgaben := make([]anschreiben.Vorgabe, len(ids))
	for i, id := range ids {
		j, err := p.Store.Job(ctx, id)
		if errors.Is(err, store.ErrNichtGefunden) {
			return fmt.Errorf("Stelle %d gibt es nicht", id)
		}
		if err != nil {
			return err
		}
		v := anschreiben.Vorgabe{Brief: *p.Angaben.Brief, Lebenslauf: *p.Angaben.Lebenslauf, Job: j, Jetzt: time.Now(),
			Floskeln: p.Einstellungen.Floskeln, Sperrwoerter: p.Einstellungen.Sperrwoerter}
		v.Teile = anschreiben.Vorbereiten(v)
		vorgaben[i] = v
	}
	var clients []*bewertung.Client
	for _, m := range p.Modelle {
		c, err := bewertung.NeuClient(p.URL, []string{m}, p.Zeitlimit)
		if err != nil {
			return err
		}
		clients = append(clients, c)
	}

	erg := make([][]probeBrief, len(clients)) // je Modell, je Stelle
	for k, c := range clients {
		erg[k] = make([]probeBrief, len(ids))
		for i, v := range vorgaben {
			b := &erg[k][i]
			b.Vorgabe = v
			if ctx.Err() != nil {
				b.Fehler = "abgebrochen"
				continue
			}
			start := time.Now()
			teile, _, err := anschreiben.Schreiben(ctx, c, v, "")
			b.Dauer = time.Since(start)
			b.Vorgabe.Teile = teile
			if err != nil {
				b.Fehler = probeFehler(err)
				p.Log.Warn("Probebrief fehlgeschlagen", "modell", p.Modelle[k], "stelle", ids[i], "grund", b.Fehler)
			}
		}
		// Frischer Kontext: auch nach Strg+C soll das Modell aus dem Speicher.
		ectx, abbrechen := context.WithTimeout(context.Background(), 30*time.Second)
		if err := c.Entladen(ectx); err != nil {
			p.Log.Warn("Modell entladen fehlgeschlagen", "modell", p.Modelle[k], "fehler", err)
		}
		abbrechen()
	}
	p.ausgeben(aus, vorgaben, erg)
	return ctx.Err()
}

func probeFehler(err error) string {
	switch {
	case errors.Is(err, anschreiben.ErrInseratFehlt):
		return model.HinweisTextFehlt
	case errors.Is(err, context.Canceled):
		return "abgebrochen"
	case errors.Is(err, bewertung.ErrNichtErreichbar):
		return "nicht erreichbar"
	case errors.Is(err, bewertung.ErrNichtLadbar):
		return "nicht ladbar"
	case errors.Is(err, bewertung.ErrUnbrauchbar):
		return "Antwort unbrauchbar oder Zeitlimit"
	case errors.Is(err, anschreiben.ErrModell):
		return "Modell-Fehler"
	}
	return err.Error() // brief.json zu lang
}

func (p probe) ausgeben(w io.Writer, vorgaben []anschreiben.Vorgabe, erg [][]probeBrief) {
	for i, v := range vorgaben {
		fmt.Fprintf(w, "## %d: %s (%s), Anrede «%s»\n\n", v.Job.ID, probeZelle(v.Job.Titel), probeZelle(v.Job.Firma), v.Teile.Form)
		kopf, trenner := "| |", "|---|"
		for _, m := range p.Modelle {
			kopf, trenner = kopf+" "+probeZelle(m)+" |", trenner+"---|"
		}
		fmt.Fprintln(w, kopf)
		fmt.Fprintln(w, trenner)
		for _, z := range []struct {
			name string
			wert func(b probeBrief) string
		}{
			{"Dauer", func(b probeBrief) string { return fmt.Sprintf("%.1f s", b.Dauer.Seconds()) }},
			{"Einstieg", func(b probeBrief) string { return teilText(b, b.Vorgabe.Teile.Einstieg) }},
			{"Textstelle Einstieg", func(b probeBrief) string { return b.Vorgabe.Teile.Einstieg.Beleg }},
			{"Firmensatz", func(b probeBrief) string { return teilText(b, b.Vorgabe.Teile.Firmensatz) }},
			{"Textstelle Firmensatz", func(b probeBrief) string { return b.Vorgabe.Teile.Firmensatz.Beleg }},
			{"Beispiel", func(b probeBrief) string { return b.Vorgabe.Teile.Beispiel }},
			{"Technik", func(b probeBrief) string { return b.Vorgabe.Teile.Technik }},
			{"Ganzer Brief", func(b probeBrief) string {
				if b.Fehler != "" {
					return ""
				}
				return strings.Join(anschreiben.Zusammensetzen(b.Vorgabe).Absaetze, "\n\n")
			}},
			{"Beanstandet", func(b probeBrief) string {
				if b.Fehler != "" {
					return ""
				}
				return strings.Join(append(anschreiben.Sperren(b.Vorgabe), anschreiben.PruefenBrief(b.Vorgabe)...), "; ")
			}},
		} {
			zeile := "| " + z.name + " |"
			for k := range erg {
				text := probeZelle(z.wert(erg[k][i]))
				if text == "" {
					text = "–"
				}
				zeile += " " + text + " |"
			}
			fmt.Fprintln(w, zeile)
		}
		fmt.Fprintln(w)
	}
}

func teilText(b probeBrief, t model.BriefTeil) string {
	switch {
	case b.Fehler != "":
		return "Fehler: " + b.Fehler
	case t.Text == "":
		return t.Hinweis
	}
	return t.Text
}

// probeZelle macht Text tauglich für eine Tabellenzelle; Absätze bleiben sichtbar.
func probeZelle(s string) string {
	return strings.NewReplacer("|", "\\|", "<", "‹", ">", "›", "\r", "", "\n\n", "<br><br>", "\n", " ").Replace(strings.TrimSpace(s))
}
