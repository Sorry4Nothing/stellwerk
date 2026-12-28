package entwurf

import (
	"context"
	"errors"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	maxProTag = 20
	takt      = 10 * time.Minute
)

func (d *Dienst) heute() time.Time {
	j := d.Jetzt().In(d.Zone)
	return time.Date(j.Year(), j.Month(), j.Day(), 0, 0, 0, 0, d.Zone)
}

// Laufend erzeugt Dossiers von selbst, wenn das in den Einstellungen an ist. Freigeben tut es nie etwas.
func (d *Dienst) Laufend(ctx context.Context) {
	if err := d.Store.AnschreibenUnterbrochen(ctx); err != nil {
		d.Log.Error("Anschreiben aufräumen", "fehler", err)
	}
	t := time.NewTicker(takt)
	defer t.Stop()
	for {
		if err := d.Automatik(ctx); err != nil && ctx.Err() == nil {
			d.Log.Warn("Anschreiben: von selbst erzeugen", "fehler", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Automatik schreibt für die besten neuen Stellen, höchstens 20 pro Tag. Geht das Modell oder der Browser-Dienst gerade
// nicht, hört sie auf und versucht dieselbe Stelle beim nächsten Mal wieder.
func (d *Dienst) Automatik(ctx context.Context) error {
	for ctx.Err() == nil {
		e, err := d.Einstellungen(ctx)
		if err != nil || e.DossiersAbMatch < 1 || d.Schreiber == nil { // jedes Mal neu: ausschalten wirkt sofort
			return err
		}
		if b, _, err := d.bereit(); err != nil || !b.Bereit {
			return err
		}
		n, err := d.Store.AnschreibenAutomatischSeit(ctx, d.heute())
		if err != nil || n >= maxProTag {
			return err
		}
		ids, err := d.Store.AnschreibenKandidaten(ctx, e.DossiersAbMatch, 1)
		if err != nil || len(ids) == 0 {
			return err
		}
		var ab *Abgelehnt
		if err := d.beginnen(ctx, ids[0], "", true); errors.As(err, &ab) {
			return nil // jemand war schneller, der nächste Takt sieht weiter
		} else if err != nil {
			return err
		}
		if err := d.lauf(ctx, ids[0], ""); err != nil {
			return errors.Join(err, d.vergessen(context.WithoutCancel(ctx), ids[0]))
		}
	}
	return nil
}

// vergessen macht einen Versuch ohne Ergebnis rückgängig, damit die Stelle nochmals drankommt.
func (d *Dienst) vergessen(ctx context.Context, jobID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil || s == nil || s.Zustand != model.AnschreibenFehler {
		return err
	}
	return d.Store.AnschreibenLoeschen(ctx, jobID)
}
