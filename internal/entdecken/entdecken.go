package entdecken

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	// neuPruefenNach: Firmen ohne Karriereseite und die Firmenliste aus OpenStreetMap
	// werden nach so langer Zeit neu geholt.
	neuPruefenNach = 30 * 24 * time.Hour
	// Wie viele Firmen ein Durchgang prüft und wie viele zugleich. Verschiedene
	// Hosts dürfen parallel laufen, der Client hält pro Host trotzdem 5 Sekunden Abstand.
	standardProDurchgang = 100
	standardParallel     = 8

	schluesselStand = "entdeckung_stand"
)

// Speicher ist, was die Entdeckung von der Datenbank braucht (store.Store).
type Speicher interface {
	EinstellungenLesen(ctx context.Context) (map[string]string, error)
	EinstellungenSchreiben(ctx context.Context, werte map[string]string) error
	FirmenErsetzen(ctx context.Context, liste []store.Kandidat, neuPruefenNach time.Duration) error
	FirmenOffen(ctx context.Context, limit int) ([]store.Kandidat, error)
	FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error
	Quellen(ctx context.Context) ([]model.Quelle, error)
	QuelleAnlegen(ctx context.Context, name, art, adresse string) (model.Quelle, error)
}

// Firmenquelle liefert die Firmen im Umkreis (umgesetzt von *Overpass).
type Firmenquelle interface {
	Firmen(ctx context.Context, mitte model.Punkt, radiusKm int) ([]Firma, error)
}

// Dienst entdeckt Firmen. Pro Aufruf von Lauf wird nur ein Teil geprüft; über
// mehrere Läufe sind alle dran.
type Dienst struct {
	Speicher     Speicher
	Firmen       Firmenquelle
	Client       firmen.Holer
	Log          *slog.Logger
	ProDurchgang int // Vorgabe 100
	Parallel     int // Vorgabe 8
	Jetzt        func() time.Time
}

// stand merkt sich, für welchen Umkreis die Firmenliste geholt wurde.
type stand struct {
	Lat    float64   `json:"lat"`
	Lon    float64   `json:"lon"`
	Km     int       `json:"km"`
	Geholt time.Time `json:"geholt"`
}

// Lauf holt bei Bedarf die Firmenliste und prüft die nächsten Firmen. Er gibt
// zurück, wie viele neue Quellen angelegt wurden. Fehler einzelner Firmen
// brechen den Durchgang nicht ab.
func (d *Dienst) Lauf(ctx context.Context, mitte model.Punkt, radiusKm int) (neueQuellen int, err error) {
	if d.Jetzt == nil {
		d.Jetzt = time.Now
	}
	if err := d.listeAktualisieren(ctx, mitte, radiusKm); err != nil {
		return 0, err
	}
	limit, parallel := d.ProDurchgang, d.Parallel
	if limit <= 0 {
		limit = standardProDurchgang
	}
	if parallel <= 0 {
		parallel = standardParallel
	}
	offen, err := d.Speicher.FirmenOffen(ctx, limit)
	if err != nil || len(offen) == 0 {
		return 0, err
	}
	quellen, err := d.Speicher.Quellen(ctx)
	if err != nil {
		return 0, err
	}
	bekannt := map[string]bool{}
	namen := map[string]bool{}
	for _, q := range quellen {
		bekannt[hostSchluessel(q.Adresse)] = true
		namen[strings.ToLower(q.Name)] = true
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, parallel)
	for _, k := range offen {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			ergebnis, seite := d.pruefen(ctx, k)
			if ctx.Err() != nil {
				return // abgebrochen: nichts festhalten, die Firma bleibt offen
			}
			if ergebnis == store.PruefGefunden {
				mu.Lock()
				name := k.Name
				if namen[strings.ToLower(name)] {
					name = k.Name + " (" + k.Host + ")"
				}
				doppelt := bekannt[k.Host]
				bekannt[k.Host], namen[strings.ToLower(name)] = true, true
				mu.Unlock()
				if !doppelt {
					if _, err := d.Speicher.QuelleAnlegen(ctx, name, model.ArtFirma, seite); err != nil {
						d.Log.Error("Quelle anlegen", "firma", k.Name, "fehler", err)
						return
					}
					mu.Lock()
					neueQuellen++
					mu.Unlock()
				}
			}
			if err := d.Speicher.FirmaErgebnis(ctx, k.Host, ergebnis, seite); err != nil {
				d.Log.Error("Prüfergebnis speichern", "firma", k.Name, "fehler", err)
			}
		}()
	}
	wg.Wait()
	d.Log.Info("Firmen im Umkreis geprüft", "geprueft", len(offen), "neue_quellen", neueQuellen)
	return neueQuellen, ctx.Err()
}

// listeAktualisieren holt die Firmenliste, wenn sie fehlt, älter als 30 Tage
// ist oder der Umkreis oder die Mitte (auf einen Kilometer genau) sich geändert hat.
func (d *Dienst) listeAktualisieren(ctx context.Context, mitte model.Punkt, radiusKm int) error {
	roh, err := d.Speicher.EinstellungenLesen(ctx)
	if err != nil {
		return err
	}
	var alt stand
	_ = json.Unmarshal([]byte(roh[schluesselStand]), &alt) // leer oder kaputt: neu holen
	neu := stand{Lat: runden(mitte.Lat), Lon: runden(mitte.Lon), Km: radiusKm, Geholt: d.Jetzt()}
	if alt.Lat == neu.Lat && alt.Lon == neu.Lon && alt.Km == neu.Km && d.Jetzt().Sub(alt.Geholt) < neuPruefenNach {
		return nil
	}
	liste, err := d.Firmen.Firmen(ctx, mitte, radiusKm)
	if err != nil {
		return err
	}
	var kandidaten []store.Kandidat
	gesehen := map[string]bool{}
	for _, f := range liste {
		h := hostSchluessel(f.Website)
		if h == "" || gesehen[h] || f.Name == "" {
			continue
		}
		gesehen[h] = true
		kandidaten = append(kandidaten, store.Kandidat{Host: h, Name: f.Name, Ort: f.Ort, Website: f.Website})
	}
	if err := d.Speicher.FirmenErsetzen(ctx, kandidaten, neuPruefenNach); err != nil {
		return err
	}
	d.Log.Info("Firmenliste aus OpenStreetMap geholt", "firmen", len(kandidaten), "km", radiusKm)
	b, _ := json.Marshal(neu)
	return d.Speicher.EinstellungenSchreiben(ctx, map[string]string{schluesselStand: string(b)})
}

func runden(v float64) float64 { return float64(int(v*100+0.5)) / 100 }

// pruefen schaut die Startseite einer Firma an und folgt Links auf Karriereseiten.
// Ergebnis ist eines der store.Pruef*-Ergebnisse; seite ist die Karriereseite bei «gefunden».
func (d *Dienst) pruefen(ctx context.Context, k store.Kandidat) (ergebnis, seite string) {
	log := d.Log.With("firma", k.Name)
	start, err := d.Client.Holen(ctx, k.Website)
	if r, ok := alsErgebnis(err); ok {
		return r, ""
	}
	if err != nil || start.Status != 200 {
		return store.PruefKeine, ""
	}
	for _, link := range karriereLinks(start.URL, start.Body) {
		ok, err := firmen.HatStellen(ctx, d.Client, link)
		if r, hart := alsErgebnis(err); hart {
			return r, ""
		}
		if err != nil {
			log.Debug("Karriereseite nicht lesbar", "fehler", err)
			continue
		}
		if ok {
			return store.PruefGefunden, link
		}
	}
	return store.PruefKeine, ""
}

// alsErgebnis übersetzt eine Sperre oder ein Verbot. Sperren umgehen wir nie:
// die Firma wird übersprungen und erst nach 30 Tagen wieder versucht.
func alsErgebnis(err error) (string, bool) {
	switch {
	case errors.Is(err, crawler.ErrGesperrt):
		return store.PruefGesperrt, true
	case errors.Is(err, crawler.ErrNichtErlaubt):
		return store.PruefVerboten, true
	}
	return "", false
}
