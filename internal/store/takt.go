package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Takt einer Quelle: normal (zu allen Suchzeiten) oder wöchentlich.
const (
	TaktNormal       = "normal"
	TaktWoechentlich = "woechentlich"
)

const (
	// taktAbstand ist der Abstand zwischen zwei Läufen einer Firma im wöchentlichen Takt.
	taktAbstand = 7 * 24 * time.Hour
	// taktBeobachtung: so lange muss eine Quelle schon gelesen werden, bevor sie als «ohne passende Stellen» gilt.
	taktBeobachtung = 14 * 24 * time.Hour
	// taktMinLaeufe: so viele Läufe ohne Fehler braucht es dafür mindestens.
	taktMinLaeufe = 3
)

// QuelleTakt ist der Takt einer Quelle, aus den Daten gerechnet.
type QuelleTakt struct {
	Takt string
	// Naechster ist bei wöchentlichem Takt der Zeitpunkt, ab dem die Quelle wieder gelesen wird (letzter Lauf + 7 Tage).
	Naechster *time.Time
	// Faellig sagt, ob der allgemeine Durchgang die Quelle jetzt liest.
	Faellig bool
}

// QuellenTakt rechnet für alle aktiven Firmen-Quellen den Takt, mit einer Abfrage.
//
// Wöchentlich gilt eine Firma, wenn alle drei zutreffen:
//   - Sie wurde schon lange genug beobachtet: der älteste Lauf ohne Fehler liegt mindestens 14 Tage zurück
//     und es gab insgesamt mindestens 3 Läufe ohne Fehler. (Insgesamt, nicht nur in den letzten 14 Tagen:
//     im wöchentlichen Takt gibt es dort nur noch 2 Läufe, sonst würde sie sofort wieder normal.)
//   - Keine ihrer nicht abgelaufenen Stellen (über den Fundort) hat den Vorfilter «ok» oder «vorbehalt»
//     oder wurde bearbeitet (Status nicht «gefunden»). Eine Firma ohne jede Stelle zählt dazu.
//   - Die Quelle steht auf «ok»: Fehler und Sperren behandelt der Runner wie bisher.
//
// Sobald eine Stelle «ok», «vorbehalt» oder bearbeitet ist, ist die Quelle sofort wieder normal.
// Nie ganz abgeschaltet: nach 7 Tagen seit dem letzten Lauf ist sie fällig. Andere Arten fehlen in der Antwort.
func (s *Store) QuellenTakt(ctx context.Context) (map[int64]QuelleTakt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.zustand, q.letzter_lauf,
		(SELECT COUNT(*) FROM lauf l WHERE l.quelle_id = q.id AND l.ende IS NOT NULL AND l.fehler = ''),
		(SELECT MIN(l.start) FROM lauf l WHERE l.quelle_id = q.id AND l.ende IS NOT NULL AND l.fehler = ''),
		EXISTS (SELECT 1 FROM fundort f JOIN job j ON j.id = f.job_id
			WHERE f.quelle_id = q.id AND j.abgelaufen = 0
			AND (j.vorfilter IN ('ok', 'vorbehalt') OR j.status <> 'gefunden'))
		FROM quelle q WHERE q.art = ? AND q.aktiv = 1`, model.ArtFirma)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jetzt := s.jetzt()
	out := map[int64]QuelleTakt{}
	for rows.Next() {
		var id int64
		var zustand string
		var letzter, aeltester sql.NullString
		var laeufe int
		var passend bool
		if err := rows.Scan(&id, &zustand, &letzter, &laeufe, &aeltester, &passend); err != nil {
			return nil, err
		}
		t := QuelleTakt{Takt: TaktNormal, Faellig: true}
		if zustand == model.ZustandOK && !passend && laeufe >= taktMinLaeufe && aeltester.Valid &&
			!zeitLesen(aeltester.String).After(jetzt.Add(-taktBeobachtung)) {
			if l := zeitZeiger(letzter); l != nil {
				n := l.Add(taktAbstand)
				t.Takt, t.Naechster, t.Faellig = TaktWoechentlich, &n, !jetzt.Before(n)
			}
		}
		out[id] = t
	}
	return out, rows.Err()
}
