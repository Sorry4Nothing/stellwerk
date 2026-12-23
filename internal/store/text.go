package store

import (
	"context"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// JobsOhneText liefert offene Stellen im Status «gefunden» ohne Inserat-Text, bei denen
// der letzte Versuch, den Text zu holen, vor vor liegt (oder nie stattfand). Älteste zuerst.
func (s *Store) JobsOhneText(ctx context.Context, vor time.Time) ([]model.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobSpalten+` FROM job
		WHERE status = 'gefunden' AND abgelaufen = 0 AND text = ''
		  AND (text_versuch IS NULL OR text_versuch < ?) ORDER BY id`, zeitText(vor))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// TextVersuchVermerken hält fest, dass jetzt versucht wurde, den Text zu holen.
func (s *Store) TextVersuchVermerken(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE job SET text_versuch = ? WHERE id = ?`, zeitText(s.jetzt()), id)
	return gefunden(res, err)
}

// FirmaSeite ist eine Firma mit bekannter Karriereseite aus der Firmenprüfung.
type FirmaSeite struct {
	Host, Name, Ort, Karriereseite string
}

// FirmenMitKarriereseite liefert die Firmen der Prüfung, bei denen eine Karriereseite mit Stellen gefunden wurde.
func (s *Store) FirmenMitKarriereseite(ctx context.Context) ([]FirmaSeite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT host, name, ort, karriereseite FROM firma_pruefung
		WHERE ergebnis = 'gefunden' AND karriereseite != '' ORDER BY name COLLATE NOCASE, host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FirmaSeite
	for rows.Next() {
		var f FirmaSeite
		if err := rows.Scan(&f.Host, &f.Name, &f.Ort, &f.Karriereseite); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
