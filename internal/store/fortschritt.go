package store

import (
	"context"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// FirmenFortschritt zählt, wie weit die Suche bei den Firmen im Umkreis ist.
type FirmenFortschritt struct {
	Gesamt       int `json:"gesamt"`        // Firmen im Umkreis, die geprüft werden
	Geprueft     int `json:"geprueft"`      // alle mit einem Ergebnis, auch «keine» und «nicht gelesen»
	Offen        int `json:"offen"`         // warten noch auf die Prüfung
	MitStellen   int `json:"mit_stellen"`   // Karriereseite mit Stellen gefunden
	Keine        int `json:"keine"`         // geprüft, keine Stellenseite
	NichtGelesen int `json:"nicht_gelesen"` // robots.txt verbietet es oder die Seite sperrt: wird nie umgangen
	Stellen      int `json:"stellen"`       // Stellen von Firmenseiten, die noch offen sind
	Passend      int `json:"passend"`       // davon: Vorfilter «ok»
}

// FirmenFortschritt liest die Zahlen. Eine Stelle zählt einmal, auch wenn sie mehrere Fundorte hat.
func (s *Store) FirmenFortschritt(ctx context.Context) (FirmenFortschritt, error) {
	var f FirmenFortschritt
	err := s.db.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(ergebnis != 'offen'), 0),
		COALESCE(SUM(ergebnis = 'offen'), 0),
		COALESCE(SUM(ergebnis = 'gefunden'), 0),
		COALESCE(SUM(ergebnis = 'keine'), 0),
		COALESCE(SUM(ergebnis IN ('verboten', 'gesperrt')), 0)
		FROM firma_pruefung`).Scan(&f.Gesamt, &f.Geprueft, &f.Offen, &f.MitStellen, &f.Keine, &f.NichtGelesen)
	if err != nil {
		return f, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(j.vorfilter = 'ok'), 0) FROM job j
		WHERE j.abgelaufen = 0 AND EXISTS (SELECT 1 FROM fundort f JOIN quelle q ON q.id = f.quelle_id
			WHERE f.job_id = j.id AND q.art = ?)`, model.ArtFirma).Scan(&f.Stellen, &f.Passend)
	return f, err
}
