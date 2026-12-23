package vorfilter

import (
	"context"
	"log/slog"
	"sync"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Speicher ist der Teil der Datenbank, den die Neuprüfung braucht.
type Speicher interface {
	GefundeneStellen(ctx context.Context) ([]model.Job, error)
	VorfilterSetzen(ctx context.Context, id int64, ergebnis, grund string) error
}

// Anwenden prüft eine Stelle und schreibt das Ergebnis nur, wenn es sich ändert.
func Anwenden(ctx context.Context, sp Speicher, pruefen func(model.Job) (string, string), j model.Job) (bool, error) {
	ergebnis, grund := pruefen(j)
	if ergebnis == j.Vorfilter && grund == j.VorfilterGrund {
		return false, nil
	}
	return true, sp.VorfilterSetzen(ctx, j.ID, ergebnis, grund)
}

// Neupruefer wendet den Vorfilter erneut auf alle Stellen im Status «gefunden» an.
// Der Vorfilter läuft sonst nur beim Anlegen; nach geänderten Regeln oder nachgetragenem
// Text stünde dort sonst ein veraltetes Ergebnis. Alles andere (Match, Status) bleibt unberührt.
type Neupruefer struct {
	Speicher Speicher
	Pruefen  func(model.Job) (ergebnis, grund string)
	Log      *slog.Logger

	mu      sync.Mutex
	laeuft  bool
	nochmal bool
}

// Lauf prüft alle Stellen neu und gibt die Zahl der geänderten zurück. Läuft schon ein Lauf,
// merkt sich dieser Aufruf nur «nochmal» und kehrt sofort zurück: viele Auslöser kurz hintereinander
// fallen so zu einem weiteren Durchgang zusammen. Ein Fehler bei einer Stelle bricht den Rest nicht ab.
func (n *Neupruefer) Lauf(ctx context.Context) (geaendert int, err error) {
	n.mu.Lock()
	if n.laeuft {
		n.nochmal = true
		n.mu.Unlock()
		return 0, nil
	}
	n.laeuft = true
	n.mu.Unlock()

	for {
		g, e := n.durchgang(ctx)
		geaendert += g
		if e != nil {
			err = e
		}
		n.mu.Lock()
		if !n.nochmal || ctx.Err() != nil {
			n.laeuft, n.nochmal = false, false
			n.mu.Unlock()
			break
		}
		n.nochmal = false
		n.mu.Unlock()
	}
	if geaendert > 0 {
		n.log().Info("Vorfilter neu angewendet", "geaendert", geaendert)
	}
	return geaendert, err
}

func (n *Neupruefer) durchgang(ctx context.Context) (geaendert int, err error) {
	jobs, err := n.Speicher.GefundeneStellen(ctx)
	if err != nil {
		n.log().Error("Vorfilter neu anwenden: Stellen lesen", "fehler", err)
		return 0, err
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			return geaendert, ctx.Err()
		}
		ok, e := Anwenden(ctx, n.Speicher, n.Pruefen, j)
		switch {
		case e != nil:
			n.log().Error("Vorfilter neu anwenden: speichern", "id", j.ID, "fehler", e)
			err = e
		case ok:
			geaendert++
		}
	}
	return geaendert, err
}

func (n *Neupruefer) log() *slog.Logger {
	if n.Log != nil {
		return n.Log
	}
	return slog.Default()
}
