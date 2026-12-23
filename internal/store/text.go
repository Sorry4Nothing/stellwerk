package store

import (
	"context"
	"database/sql"
	"errors"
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

// textUebernehmen schreibt neuText in die Stelle, wenn er den vorhandenen nach model.TextErsetzt ersetzt.
// Text und Rang gehören zusammen und werden nur zusammen geändert. Ein Rang unter 1 gilt als 1.
// Ersetzt ein Text höheren Rangs den einer bewerteten Stelle, wird sie zur Neubewertung vorgemerkt (neu_bewerten):
// die alte Bewertung bleibt bis dahin stehen.
func textUebernehmen(ctx context.Context, tx *sql.Tx, id int64, neuText string, neuRang int) error {
	var alt string
	var altRang int
	if err := tx.QueryRowContext(ctx, `SELECT text, text_rang FROM job WHERE id = ?`, id).Scan(&alt, &altRang); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNichtGefunden
		}
		return err
	}
	neuRang = max(neuRang, model.TextRangZusammenfassung)
	if !model.TextErsetzt(alt, altRang, neuText, neuRang) || neuText == alt {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE job SET text = ?1, text_rang = ?2,
		neu_bewerten = CASE WHEN match IS NOT NULL AND ?2 > text_rang THEN 1 ELSE neu_bewerten END WHERE id = ?3`, neuText, neuRang, id)
	return err
}
