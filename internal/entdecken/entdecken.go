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
	// listeNeuNach: die Firmenliste aus OpenStreetMap wird nach so langer Zeit neu geholt.
	listeNeuNach = 30 * 24 * time.Hour
	// listeFehlerPause: nach einem Fehler beim Holen der Liste fragen wir so lange nicht mehr.
	listeFehlerPause = time.Hour
	// Wie viele Firmen zugleich laufen. Verschiedene Hosts dürfen parallel laufen,
	// der Client hält pro Host trotzdem 5 Sekunden Abstand.
	standardParallel = 8
	// standardPause: so lange wartet die laufende Prüfung, wenn nichts fällig ist.
	standardPause = 5 * time.Minute
	// listeRegel zählt hoch, wenn sich ändert, was die Firmenliste enthält (z. B.
	// die IT-Regel): die Liste wird dann einmal neu geholt.
	listeRegel = 1

	schluesselStand = "entdeckung_stand"
)

// Speicher ist, was die Entdeckung von der Datenbank braucht (store.Store).
type Speicher interface {
	EinstellungenLesen(ctx context.Context) (map[string]string, error)
	EinstellungenSchreiben(ctx context.Context, werte map[string]string) error
	FirmenErsetzen(ctx context.Context, liste []store.Kandidat) error
	FirmenOffen(ctx context.Context, limit int) ([]store.Kandidat, error)
	FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error
	Quellen(ctx context.Context) ([]model.Quelle, error)
	QuelleAnlegen(ctx context.Context, name, art, adresse string) (model.Quelle, error)
}

// Firmenquelle liefert die Firmen im Umkreis (umgesetzt von *Overpass).
type Firmenquelle interface {
	Firmen(ctx context.Context, mitte model.Punkt, radiusKm int) ([]Firma, error)
}

// Dienst entdeckt Firmen: Aktualisieren holt die Firmenliste, Laufend prüft die
// Firmen ununterbrochen im Hintergrund. Der Zustand steht in der Datenbank,
// ein Neustart setzt dort fort, wo die Prüfung stand.
type Dienst struct {
	Speicher  Speicher
	Firmen    Firmenquelle
	Client    firmen.Holer
	Log       *slog.Logger
	Einladung func(context.Context, firmen.Einladung) // optional: die Karriereseite lädt zu Initiativbewerbungen ein
	Parallel  int                                     // Vorgabe 8
	Pause     time.Duration                           // Vorgabe 5 Minuten, wenn nichts fällig ist
	Jetzt     func() time.Time

	mu          sync.Mutex // schützt die Liste: nie zwei Abfragen zugleich
	listeSperre time.Time  // vorher nicht erneut versuchen (nach einem Fehler)
}

// stand merkt sich, für welchen Umkreis die Firmenliste geholt wurde.
type stand struct {
	Lat    float64   `json:"lat"`
	Lon    float64   `json:"lon"`
	Km     int       `json:"km"`
	Geholt time.Time `json:"geholt"`
	Regel  int       `json:"regel"`
}

func (d *Dienst) jetzt() time.Time {
	if d.Jetzt != nil {
		return d.Jetzt()
	}
	return time.Now()
}

// Laufend prüft Firma für Firma, bis ctx endet, unabhängig von den Suchzeiten.
// ort liefert Mitte und Umkreis aus den Einstellungen (ok=false: noch keine
// Adresse, nichts zu tun). Ist nichts fällig, wartet die Prüfung die Pause ab.
func (d *Dienst) Laufend(ctx context.Context, ort func(context.Context) (mitte model.Punkt, radiusKm int, ok bool)) {
	pause := d.Pause
	if pause <= 0 {
		pause = standardPause
	}
	for ctx.Err() == nil {
		n := 0
		if mitte, km, ok := ort(ctx); ok {
			if err := d.Aktualisieren(ctx, mitte, km); err != nil && ctx.Err() == nil {
				d.Log.Warn("Firmenliste holen fehlgeschlagen", "fehler", err)
			}
			var err error
			if n, err = d.Runde(ctx); err != nil && ctx.Err() == nil {
				d.Log.Warn("Firmen prüfen fehlgeschlagen", "fehler", err)
			}
		}
		if n == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	}
}

// Runde prüft die nächsten fälligen Firmen (IT zuerst, höchstens vier pro
// Arbeiter) und gibt zurück, wie viele mit Ergebnis gespeichert sind. Fehler
// einzelner Firmen brechen die Runde nicht ab. Eine Firma läuft nie zweimal
// zugleich: die Runde wartet auf alle, bevor die nächste beginnt.
func (d *Dienst) Runde(ctx context.Context) (int, error) {
	parallel := d.Parallel
	if parallel <= 0 {
		parallel = standardParallel
	}
	offen, err := d.Speicher.FirmenOffen(ctx, 4*parallel)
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
	gespeichert, neueQuellen := 0, 0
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
				return
			}
			mu.Lock()
			gespeichert++
			mu.Unlock()
		}()
	}
	wg.Wait()
	d.Log.Info("Firmen im Umkreis geprüft", "geprueft", gespeichert, "neue_quellen", neueQuellen)
	return gespeichert, ctx.Err()
}

// Aktualisieren holt die Firmenliste, wenn sie fehlt, älter als 30 Tage ist, die
// Regel sich geändert hat oder der Umkreis oder die Mitte (auf einen Kilometer
// genau) sich geändert hat. Nach einem Fehler fragt es eine Stunde lang nicht
// mehr. Aufrufe von mehreren Stellen gleichzeitig sind sicher.
func (d *Dienst) Aktualisieren(ctx context.Context, mitte model.Punkt, radiusKm int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	roh, err := d.Speicher.EinstellungenLesen(ctx)
	if err != nil {
		return err
	}
	var alt stand
	_ = json.Unmarshal([]byte(roh[schluesselStand]), &alt) // leer oder kaputt: neu holen
	neu := stand{Lat: runden(mitte.Lat), Lon: runden(mitte.Lon), Km: radiusKm, Geholt: d.jetzt(), Regel: listeRegel}
	if alt.Lat == neu.Lat && alt.Lon == neu.Lon && alt.Km == neu.Km && alt.Regel == listeRegel && d.jetzt().Sub(alt.Geholt) < listeNeuNach {
		return nil
	}
	if d.jetzt().Before(d.listeSperre) {
		return nil
	}
	liste, err := d.Firmen.Firmen(ctx, mitte, radiusKm)
	if err != nil {
		d.listeSperre = d.jetzt().Add(listeFehlerPause)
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
		k := store.Kandidat{Host: h, Name: f.Name, Ort: f.Ort, Website: f.Website}
		if f.IT {
			k.Prioritaet = 1
		}
		kandidaten = append(kandidaten, k)
	}
	if err := d.Speicher.FirmenErsetzen(ctx, kandidaten); err != nil {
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
	start, err := firmen.Abrufen(ctx, d.Client, k.Website)
	if r, ok := alsErgebnis(err); ok {
		return r, ""
	}
	if err != nil || start.Status != 200 {
		return store.PruefKeine, ""
	}
	for _, link := range karriereLinks(start.URL, start.Body) {
		ok, err := firmen.Pruefen(ctx, d.Client, model.Quelle{Name: k.Name, Adresse: link}, d.Einladung)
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
// die Firma wird übersprungen und erst nach der langen Frist (store.FristSperre) wieder versucht.
func alsErgebnis(err error) (string, bool) {
	switch {
	case errors.Is(err, crawler.ErrGesperrt):
		return store.PruefGesperrt, true
	case errors.Is(err, crawler.ErrNichtErlaubt):
		return store.PruefVerboten, true
	}
	return "", false
}
