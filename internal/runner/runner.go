// Paket runner führt die Suchläufe aus: pro Quelle der passende Adapter, die
// Ergebnisse in die Datenbank, der Vorfilter über jede neue Stelle. Der Plan
// (mehrmals täglich) und der Knopf «Jetzt suchen» laufen beide über Runner.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Runner startet Läufe. Es läuft nie mehr als ein Durchgang gleichzeitig:
// das schont die Quellen und die Datenbank.
type Runner struct {
	Store      *store.Store
	Client     *crawler.Client
	Adapter    map[string]crawler.Adapter         // nach Quellenart (model.ArtFirma ...)
	Suche      config.Suche                       // Vorgabe aus config.yaml
	SucheLesen func(context.Context) config.Suche // optional: aktuelle Suchbegriffe aus den Einstellungen, bei jedem Lauf neu
	Vorfilter  func(model.Job) (ergebnis, grund string)
	Entdecken  func(context.Context) // optional: holt bei Bedarf die Firmenliste im Umkreis; läuft vor jedem Durchgang über alle Quellen (die Prüfung der Firmen läuft getrennt im Hintergrund)
	Nachlauf   func(context.Context) // optional: läuft nach jedem Durchgang und kehrt sofort zurück (z. B. die Bewertung der neuen Stellen im Hintergrund)
	Log        *slog.Logger

	VorfilterNeu func(context.Context) // optional: prüft nach jedem Durchgang alle Stellen im Status «gefunden» neu
	// TextErgaenzen holt nach einem Durchgang über alle Quellen den fehlenden Inserat-Text bei der Karriereseite der Firma (optional).
	TextErgaenzen func(context.Context)

	mu     sync.Mutex
	laeuft bool
	basis  context.Context // gilt für Läufe, die per Knopf starten (die Anfrage ist dann längst fertig)
	wg     sync.WaitGroup
}

// Starten erfüllt api.Laufstarter: «Jetzt suchen». Es kehrt sofort zurück,
// der Lauf geht im Hintergrund weiter. Läuft schon einer, passiert nichts.
func (r *Runner) Starten(_ context.Context, quelleID int64) error {
	r.mu.Lock()
	if r.laeuft {
		r.mu.Unlock()
		r.Log.Info("Lauf übersprungen: es läuft schon einer")
		return nil
	}
	r.laeuft = true
	basis := r.basis
	r.mu.Unlock()
	if basis == nil {
		basis = context.Background()
	}

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.fertig()
		r.durchgang(basis, quelleID)
	}()
	return nil
}

// Laeuft sagt, ob gerade ein Durchgang läuft.
func (r *Runner) Laeuft() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.laeuft
}

func (r *Runner) fertig() {
	r.mu.Lock()
	r.laeuft = false
	r.mu.Unlock()
}

// Warten blockiert, bis alle gestarteten Läufe fertig sind (für Tests und das Herunterfahren).
func (r *Runner) Warten() { r.wg.Wait() }

// durchgang sucht in einer Quelle (quelleID > 0) oder in allen aktiven.
func (r *Runner) durchgang(ctx context.Context, quelleID int64) {
	// defer läuft rückwärts: erst der Vorfilter neu, dann die Bewertung, damit sie die neuen Ergebnisse sieht.
	if r.Nachlauf != nil {
		defer func() {
			if ctx.Err() == nil {
				r.Nachlauf(ctx)
			}
		}()
	}
	if r.VorfilterNeu != nil {
		defer r.VorfilterNeu(ctx) // auch nach Fehlern: Text oder Ablauf können sich trotzdem geändert haben
	}
	if quelleID == 0 && r.Entdecken != nil {
		r.Entdecken(ctx)
	}
	quellen, err := r.Store.Quellen(ctx)
	if err != nil {
		r.Log.Error("Quellen lesen", "fehler", err)
		return
	}
	// Job-Mails zuerst (Zeit bei den Suchzeiten), dann die anderen; sonst bleibt die Reihenfolge.
	sort.SliceStable(quellen, func(i, j int) bool {
		return quellen[i].Art == model.ArtMail && quellen[j].Art != model.ArtMail
	})
	// Nur der allgemeine Durchgang überspringt Firmen im wöchentlichen Takt; ein Lauf für genau eine Quelle liest sie immer.
	var takt map[int64]store.QuelleTakt
	if quelleID == 0 {
		if takt, err = r.Store.QuellenTakt(ctx); err != nil {
			r.Log.Error("Takt der Quellen lesen, alle werden gelesen", "fehler", err)
		}
	}
	for _, q := range quellen {
		if quelleID != 0 && q.ID != quelleID {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if t, ok := takt[q.ID]; ok && !t.Faellig {
			r.Log.Info("Quelle übersprungen, wöchentlich", "quelle", q.Name, "naechster_lauf", t.Naechster.Format(time.RFC3339))
			continue
		}
		r.quelle(ctx, q)
	}
	if quelleID == 0 && r.TextErgaenzen != nil && ctx.Err() == nil {
		r.TextErgaenzen(ctx)
	}
}

// quelle macht einen Lauf für genau eine Quelle.
func (r *Runner) quelle(ctx context.Context, q model.Quelle) {
	log := r.Log.With("quelle", q.Name)
	switch {
	case !q.Aktiv:
		return
	case q.Zustand == model.ZustandAngehalten:
		// Eine angehaltene Quelle bleibt still, bis sie im Dashboard fortgesetzt wird.
		log.Info("Quelle ist angehalten, übersprungen", "grund", q.ZustandGrund)
		return
	}
	adapter, ok := r.Adapter[q.Art]
	if !ok {
		if q.Art != model.ArtAdzuna && q.Art != model.ArtMail {
			log.Warn("kein Adapter für diese Art von Quelle", "art", q.Art)
		}
		return // Quellen mit Schlüssel oder Zugangsdaten (Adzuna, Job-Mails) haben ohne sie keinen Adapter: kein Lauf, keine Anfrage
	}

	lauf, err := r.Store.LaufStarten(ctx, q.ID)
	if err != nil {
		log.Error("Lauf starten", "fehler", err)
		return
	}
	suche := r.Suche
	if r.SucheLesen != nil {
		suche = r.SucheLesen(ctx)
	}
	stellen, suchFehler := adapter.Suchen(ctx, q, r.Client, suche)

	// Auch bei einem Fehler zählen die bis dahin gefundenen Stellen.
	gefunden, neu := r.speichern(ctx, q, stellen)

	fehlerText := ""
	switch {
	case suchFehler == nil:
		if err := r.Store.QuelleZustandSetzen(ctx, q.ID, model.ZustandOK, ""); err != nil {
			log.Error("Zustand setzen", "fehler", err)
		}
		if t, ok := adapter.(crawler.Teillauf); ok && t.Teillauf() {
			break // nur ein Ausschnitt gelesen: nichts als abgelaufen markieren
		}
		if n, err := r.Store.AbgelaufenMarkieren(ctx, q.ID, lauf.Start); err != nil {
			log.Error("Abgelaufene markieren", "fehler", err)
		} else if n > 0 {
			log.Info("Stellen als abgelaufen markiert", "anzahl", n)
		}
	case errors.Is(suchFehler, crawler.ErrGesperrt), errors.Is(suchFehler, crawler.ErrNichtErlaubt):
		// Sperre: anhalten und nie umgehen. Fortsetzen geht nur von Hand im Dashboard.
		fehlerText = suchFehler.Error()
		log.Warn("Quelle angehalten", "grund", fehlerText)
		if err := r.Store.QuelleZustandSetzen(ctx, q.ID, model.ZustandAngehalten, fehlerText); err != nil {
			log.Error("Zustand setzen", "fehler", err)
		}
	case errors.Is(suchFehler, context.Canceled):
		fehlerText = "abgebrochen"
	default:
		// Anderer Fehler: wird beim nächsten Lauf wieder versucht.
		fehlerText = suchFehler.Error()
		log.Error("Lauf fehlgeschlagen", "fehler", suchFehler)
		if err := r.Store.QuelleZustandSetzen(ctx, q.ID, model.ZustandFehler, fehlerText); err != nil {
			log.Error("Zustand setzen", "fehler", err)
		}
	}
	if err := r.Store.LaufBeenden(context.WithoutCancel(ctx), lauf.ID, gefunden, neu, fehlerText); err != nil {
		log.Error("Lauf beenden", "fehler", err)
	}
	log.Info("Lauf beendet", "gefunden", gefunden, "neu", neu, "fehler", fehlerText)
}

// speichern legt die Stellen an und lässt den Vorfilter über neue laufen.
func (r *Runner) speichern(ctx context.Context, q model.Quelle, stellen []model.NeueStelle) (gefunden, neu int) {
	for _, s := range stellen {
		s.QuelleID = q.ID
		s.TextRang = model.TextRangAusArt(q.Art)
		job, istNeu, err := r.Store.StelleSpeichern(ctx, s)
		if err != nil {
			titel := s.Titel
			if q.Art == model.ArtMail {
				titel = "" // Mail-Inhalte gehören nicht ins Log
			}
			r.Log.Error("Stelle speichern", "quelle", q.Name, "titel", titel, "fehler", err)
			continue
		}
		gefunden++
		if !istNeu {
			continue
		}
		neu++
		if r.Vorfilter != nil {
			ergebnis, grund := r.Vorfilter(job)
			if err := r.Store.VorfilterSetzen(ctx, job.ID, ergebnis, grund); err != nil {
				r.Log.Error("Vorfilter speichern", "fehler", err)
			}
		}
	}
	return gefunden, neu
}

// Planen führt zu den gegebenen Uhrzeiten (Vorgabe: alle vier Stunden von 06:00 bis 18:00) einen Durchgang
// aus, bis ctx endet. Es blockiert: in einer Goroutine aufrufen.
func (r *Runner) Planen(ctx context.Context, zeiten []Uhrzeit, ort *time.Location) {
	r.PlanenDynamisch(ctx, func(context.Context) ([]Uhrzeit, bool) { return zeiten, true }, ort)
}

// PlanenDynamisch wie Planen, aber die Uhrzeiten und der Schalter «tägliche Suche» werden
// laufend neu gelesen (aus den Einstellungen): eine Änderung gilt spätestens nach einer Minute.
func (r *Runner) PlanenDynamisch(ctx context.Context, zeiten func(context.Context) (uhrzeiten []Uhrzeit, aktiv bool), ort *time.Location) {
	r.mu.Lock()
	r.basis = ctx
	r.mu.Unlock()
	var gemeldet time.Time
	for {
		z, aktiv := zeiten(ctx)
		warte := time.Minute
		var naechster time.Time
		if aktiv && len(z) > 0 {
			naechster = Naechster(time.Now(), z, ort)
			warte = min(time.Until(naechster), time.Minute)
			if !naechster.Equal(gemeldet) {
				gemeldet = naechster
				r.Log.Info("nächster geplanter Lauf", "zeit", naechster.Format(time.RFC3339))
			}
		}
		t := time.NewTimer(warte)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			if !naechster.IsZero() && !time.Now().Before(naechster) {
				_ = r.Starten(ctx, 0)
			}
		}
	}
}

// SetzeBasis legt den Kontext fest, in dem Läufe per Knopf arbeiten. Planen tut
// das selbst; ohne Plan (z. B. in Tests) ruft man es auf.
func (r *Runner) SetzeBasis(ctx context.Context) {
	r.mu.Lock()
	r.basis = ctx
	r.mu.Unlock()
}

// Uhrzeit ist eine Tageszeit wie 06:00.
type Uhrzeit struct{ Stunde, Minute int }

// UhrzeitenLesen wandelt «06:00» usw. um. Leere Liste gibt die Vorgabe 06:00, 10:00, 14:00 und 18:00.
func UhrzeitenLesen(texte []string) ([]Uhrzeit, error) {
	if len(texte) == 0 {
		return []Uhrzeit{{6, 0}, {10, 0}, {14, 0}, {18, 0}}, nil
	}
	out := make([]Uhrzeit, 0, len(texte))
	for _, t := range texte {
		var u Uhrzeit
		if _, err := fmt.Sscanf(t, "%d:%d", &u.Stunde, &u.Minute); err != nil || u.Stunde < 0 || u.Stunde > 23 || u.Minute < 0 || u.Minute > 59 {
			return nil, fmt.Errorf("Uhrzeit %q ungültig, erwartet HH:MM", t)
		}
		out = append(out, u)
	}
	return out, nil
}

// Naechster gibt den nächsten Zeitpunkt nach jetzt zurück, an dem eine der Uhrzeiten
// (in ort) schlägt. Bei Sommer-/Winterzeit-Wechsel rechnet time.Date richtig.
func Naechster(jetzt time.Time, zeiten []Uhrzeit, ort *time.Location) time.Time {
	jetzt = jetzt.In(ort)
	var beste time.Time
	for tag := 0; tag <= 1; tag++ {
		for _, u := range zeiten {
			t := time.Date(jetzt.Year(), jetzt.Month(), jetzt.Day()+tag, u.Stunde, u.Minute, 0, 0, ort)
			if t.After(jetzt) && (beste.IsZero() || t.Before(beste)) {
				beste = t
			}
		}
	}
	return beste
}
