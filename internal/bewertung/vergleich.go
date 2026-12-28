package bewertung

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Vergleich bewertet dieselben Stellen mit mehreren Modellen und zeigt die Ergebnisse nebeneinander.
// Es liest nur: nichts geht in die Datenbank, kein Status ändert sich. Prompt, Schema, Antwortprüfung
// und harte Regeln sind die der Bewertung im Betrieb. Der Vorfilter gilt hier nicht: wer die Stellen
// ausliest, will sie alle sehen.
type Vergleich struct {
	Store      *store.Store
	Client     *Client // seine Modellliste ist die der Vergleichsmodelle
	ProfilPfad string
	PromptPfad string
	MinPensum  int           // wirksames Mindestpensum, wie im Betrieb
	Erwartet   map[int64]int // Stellen-ID zu erwartetem Match, optional
	Log        *slog.Logger  // nur Modellnamen und Fehlerarten, nie Inhalte
}

// zelle ist das Ergebnis einer Stelle bei einem Modell. Text steht nur, wenn es keinen Match gibt.
type zelle struct {
	Match     *int
	Text      string // «ungültig», «Fehler: …», «Inserat-Text fehlt»
	Passt     string
	Fehlt     string
	Dauer     time.Duration
	Angefragt bool
}

type modellErgebnis struct {
	Name     string
	Zellen   []zelle
	Fehler   string // gesetzt, wenn das Modell gar nicht lief
	Speicher *[2]int64
	Zaehler  Zaehler // Summe über alle Antworten; LadeDauer: nur die erste
}

// Ausfuehren läuft Modell für Modell, Stelle für Stelle und schreibt die Tabellen nach aus.
// Bei Abbruch (ctx) wird entladen und gezeigt, was bis dahin da ist; der Fehler ist dann ctx.Err().
func (v *Vergleich) Ausfuehren(ctx context.Context, ids []int64, aus io.Writer) error {
	if v.ProfilPfad == "" {
		return errors.New("STELLWERK_PROFIL ist nicht gesetzt: ohne Suchprofil gibt es nichts, wonach bewertet wird")
	}
	profil, err := dateiLesen(v.ProfilPfad, maxProfilDatei)
	if err != nil || profil == "" {
		return errors.New("Suchprofil fehlt oder ist nicht lesbar")
	}
	system, err := systemPrompt(v.PromptPfad)
	if err != nil {
		v.log().Warn("Prompt-Datei nicht lesbar, der Standard gilt", "fehler", err)
	}
	faehig, err := faehigkeitenLesen(ctx, v.Store)
	if err != nil {
		return errors.New("Fähigkeiten im Profil nicht lesbar")
	}
	jobs := make([]model.Job, len(ids))
	for i, id := range ids {
		if jobs[i], err = v.Store.Job(ctx, id); err != nil {
			if errors.Is(err, store.ErrNichtGefunden) {
				return fmt.Errorf("Stelle %d gibt es nicht", id)
			}
			return err
		}
	}

	var erg []modellErgebnis
	for _, name := range v.Client.modelle {
		if ctx.Err() != nil {
			break
		}
		erg = append(erg, v.modell(ctx, name, profil, faehig, system, jobs))
	}
	v.ausgeben(aus, jobs, erg)
	return ctx.Err()
}

func (v *Vergleich) log() *slog.Logger {
	if v.Log != nil {
		return v.Log
	}
	return slog.Default()
}

// modell fragt alle Stellen bei einem Modell ab und entlädt es danach, bevor das nächste kommt.
func (v *Vergleich) modell(ctx context.Context, name, profil, faehig, system string, jobs []model.Job) modellErgebnis {
	e := modellErgebnis{Name: name, Zellen: make([]zelle, len(jobs))}
	moeglicherweiseGeladen, ersteAntwort := false, true
	for i, j := range jobs {
		z := &e.Zellen[i]
		switch {
		case strings.TrimSpace(j.Text) == "":
			z.Text = model.HinweisTextFehlt
			continue
		case ctx.Err() != nil:
			z.Text = "abgebrochen"
			continue
		}

		start := time.Now()
		ein := neueEingabe(profil, faehig, system, v.MinPensum, j)
		roh, zaehler, err := v.Client.chatMitZaehlern(ctx, name, antwortSchema, system, ein.nutzerText(), keepAliveZwischen)
		z.Dauer, z.Angefragt = time.Since(start), true

		if errors.Is(err, ErrNichtLadbar) && ersteAntwort {
			e.Fehler = "nicht ladbar"
			for k := i; k < len(jobs); k++ {
				if e.Zellen[k].Text == "" && strings.TrimSpace(jobs[k].Text) != "" {
					e.Zellen[k] = zelle{Text: "Fehler: nicht ladbar"}
				}
			}
			v.log().Warn("Modell nicht ladbar, das nächste kommt dran", "modell", name)
			return e
		}
		if !errors.Is(err, ErrNichtErreichbar) && !errors.Is(err, ErrNichtLadbar) {
			moeglicherweiseGeladen = true // auch nach Zeitlimit oder Abbruch kann es noch geladen sein
		}
		if err == nil || zaehler != (Zaehler{}) {
			if ersteAntwort {
				ersteAntwort = false
				e.Zaehler.LadeDauer = zaehler.LadeDauer
				if gesamt, vram, ok, perr := v.Client.geladen(ctx, name); perr == nil && ok {
					e.Speicher = &[2]int64{gesamt, vram}
				}
			}
			e.Zaehler.PromptAnzahl += zaehler.PromptAnzahl
			e.Zaehler.PromptDauer += zaehler.PromptDauer
			e.Zaehler.ErzeugungAnzahl += zaehler.ErzeugungAnzahl
			e.Zaehler.ErzeugungDauer += zaehler.ErzeugungDauer
		}

		if err == nil {
			var a Antwort
			if a, err = ein.lesen(roh); err == nil {
				match, passt, fehlt := a.Regeln()
				z.Match, z.Passt, z.Fehlt = &match, passt, fehlt
				continue
			}
		}
		z.Text = zellFehler(err)
	}
	if moeglicherweiseGeladen {
		// Frischer Kontext: auch nach Strg+C soll das Modell aus dem Speicher.
		ectx, abbrechen := context.WithTimeout(context.Background(), 30*time.Second)
		defer abbrechen()
		if err := v.Client.entladen(ectx, name); err != nil {
			v.log().Warn("Modell entladen fehlgeschlagen", "modell", name, "fehler", err)
		}
	}
	return e
}

// zellFehler sagt in der Tabelle, warum es keinen Match gibt.
func zellFehler(err error) string {
	switch {
	case errors.Is(err, ErrNichtErreichbar):
		return "Fehler: nicht erreichbar"
	case errors.Is(err, ErrNichtLadbar):
		return "Fehler: nicht ladbar"
	case errors.Is(err, context.Canceled):
		return "abgebrochen"
	case strings.Contains(err.Error(), "Zeitlimit"):
		return "Fehler: Zeitlimit"
	case errors.Is(err, errPensum):
		return "verworfen: Pensum als Mangel"
	case errors.Is(err, ErrUnbrauchbar):
		return "ungültig"
	}
	return "Fehler: unbekannt"
}

const gib = float64(1 << 30)

func (v *Vergleich) ausgeben(w io.Writer, jobs []model.Job, erg []modellErgebnis) {
	mitErwartet := len(v.Erwartet) > 0

	fmt.Fprintln(w, "## Match und Dauer")
	fmt.Fprintln(w)
	kopf, trenner := "| Stelle |", "|---|"
	if mitErwartet {
		kopf, trenner = kopf+" erwartet |", trenner+"---|"
	}
	for _, e := range erg {
		kopf += " " + zellText(e.Name) + ": Match | Dauer |"
		trenner += "---|---|"
	}
	fmt.Fprintln(w, kopf)
	fmt.Fprintln(w, trenner)
	for i, j := range jobs {
		zeile := "| " + zellText(fmt.Sprintf("%d: %s (%s)", j.ID, kuerzen(j.Titel, 60), kuerzen(j.Firma, 40))) + " |"
		erwartet, hat := v.Erwartet[j.ID]
		if mitErwartet {
			if hat {
				zeile += fmt.Sprintf(" %d |", erwartet)
			} else {
				zeile += " – |"
			}
		}
		for _, e := range erg {
			z := e.Zellen[i]
			match, dauer := z.Text, "–"
			if z.Match != nil {
				match = fmt.Sprint(*z.Match)
				if hat {
					match += fmt.Sprintf(" (%+d)", *z.Match-erwartet)
				}
			}
			if z.Angefragt {
				dauer = sekunden(z.Dauer)
			}
			zeile += " " + zellText(match) + " | " + dauer + " |"
		}
		fmt.Fprintln(w, zeile)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Begründung (auf 160 Zeichen gekürzt)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Stelle | Modell | passt | fehlt |")
	fmt.Fprintln(w, "|---|---|---|---|")
	for i, j := range jobs {
		for _, e := range erg {
			if z := e.Zellen[i]; z.Match != nil {
				fmt.Fprintf(w, "| %d | %s | %s | %s |\n", j.ID, zellText(e.Name), zellText(kuerzen(z.Passt, 160)), zellText(kuerzen(z.Fehlt, 160)))
			}
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Modelle")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Modell | Speicher (GiB) | davon Grafikspeicher (GiB) | Ladezeit | Erzeugung (Token/s) | Prompt (Token/s) |")
	fmt.Fprintln(w, "|---|---|---|---|---|---|")
	for _, e := range erg {
		if e.Fehler != "" {
			fmt.Fprintf(w, "| %s | %s | – | – | – | – |\n", zellText(e.Name), e.Fehler)
			continue
		}
		speicher, vram := "–", "–"
		if e.Speicher != nil {
			speicher, vram = fmt.Sprintf("%.1f", float64(e.Speicher[0])/gib), fmt.Sprintf("%.1f", float64(e.Speicher[1])/gib)
		}
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s | %s |\n", zellText(e.Name), speicher, vram,
			sekunden(time.Duration(e.Zaehler.LadeDauer)),
			proSekunde(e.Zaehler.ErzeugungAnzahl, e.Zaehler.ErzeugungDauer), proSekunde(e.Zaehler.PromptAnzahl, e.Zaehler.PromptDauer))
	}
}

func sekunden(d time.Duration) string { return fmt.Sprintf("%.1f s", d.Seconds()) }

// proSekunde rechnet Anzahl und Nanosekunden zu Token je Sekunde um.
func proSekunde(anzahl, nanos int64) string {
	if anzahl <= 0 || nanos <= 0 {
		return "–"
	}
	return fmt.Sprintf("%.1f", float64(anzahl)/(float64(nanos)/1e9))
}

// zellText macht Text tauglich für eine Tabellenzelle.
func zellText(s string) string {
	return strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ").Replace(s)
}
