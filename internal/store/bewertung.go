package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// bewertungLaeufeBehalten ist die Zahl der Läufe, die in bewertung_lauf bleiben.
const bewertungLaeufeBehalten = 50

// Bewertet wird nur, was der Vorfilter durchgelassen hat und noch keinen Match hat.
const zuBewerten = `vorfilter = 'ok' AND match IS NULL AND abgelaufen = 0 AND status = 'gefunden'`

// ohneText: nur Leerraum (Leerzeichen, Tabulator, Zeilenumbruch) zählt als leer.
const ohneText = `TRIM(text, ' ' || char(9, 10, 13)) = ''`

// BewertungOffen liefert bis zu limit Stellen mit Text, die noch einen Match brauchen, neueste zuerst.
func (s *Store) BewertungOffen(ctx context.Context, limit int) ([]model.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobSpalten+` FROM job WHERE `+zuBewerten+` AND NOT `+ohneText+`
		ORDER BY erstmals_gesehen DESC, id DESC LIMIT ?`, limit)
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

// BewertungZaehlen sagt, wie viele Stellen auf eine Bewertung warten (offen) und
// wie vielen der Inserat-Text fehlt (keinText).
func (s *Store) BewertungZaehlen(ctx context.Context) (offen, keinText int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN `+ohneText+` THEN 0 ELSE 1 END), 0),
		COALESCE(SUM(CASE WHEN `+ohneText+` THEN 1 ELSE 0 END), 0)
		FROM job WHERE `+zuBewerten).Scan(&offen, &keinText)
	return offen, keinText, err
}

// TextFehltMarkieren schreibt bei Stellen ohne Inserat-Text den Hinweis ins Feld «fehlt»
// (einmal, einen Match gibt es nicht). Ist der Text inzwischen da, verschwindet der Hinweis,
// damit die Stelle normal bewertet wird. Gibt die Zahl neu markierter Stellen zurück.
func (s *Store) TextFehltMarkieren(ctx context.Context) (int, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET fehlt = '' WHERE `+zuBewerten+` AND fehlt = ? AND NOT `+ohneText,
		model.HinweisTextFehlt); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET fehlt = ? WHERE `+zuBewerten+` AND fehlt = '' AND `+ohneText,
		model.HinweisTextFehlt)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// BewertungSetzen trägt das Ergebnis des lokalen Modells ein. Eine vorhandene Bewertung
// bleibt: auch bei einem Wettlauf mit einer Bewertung von Hand schreibt nur, wer als Erster kommt.
// gesetzt ist false, wenn die Stelle schon einen Match hatte.
func (s *Store) BewertungSetzen(ctx context.Context, id int64, match int, passt, fehlt, modell string) (gesetzt bool, err error) {
	if match < 0 || match > 100 {
		return false, errors.New("match muss zwischen 0 und 100 liegen")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET match = ?, passt = ?, fehlt = ?, bewertet_von = ?, bewertet_am = ?
		WHERE id = ? AND match IS NULL`, match, passt, fehlt, modell, zeitText(s.jetzt()), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BewertungLaufSpeichern hält einen Durchlauf fest und behält nur die letzten 50.
func (s *Store) BewertungLaufSpeichern(ctx context.Context, l model.BewertungLauf) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bewertung_lauf (start, ende, modell, geprueft, bewertet, fehler)
		VALUES (?, ?, ?, ?, ?, ?)`, zeitText(l.Start), nullZeit(l.Ende), l.Modell, l.Geprueft, l.Bewertet, l.Fehler); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM bewertung_lauf
		WHERE id NOT IN (SELECT id FROM bewertung_lauf ORDER BY id DESC LIMIT %d)`, bewertungLaeufeBehalten))
	return err
}

// BewertungLetzterLauf liefert den jüngsten Durchlauf, nil wenn es noch keinen gab.
func (s *Store) BewertungLetzterLauf(ctx context.Context) (*model.BewertungLauf, error) {
	var (
		l     model.BewertungLauf
		start string
		ende  sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `SELECT start, ende, modell, geprueft, bewertet, fehler
		FROM bewertung_lauf ORDER BY id DESC LIMIT 1`).Scan(&start, &ende, &l.Modell, &l.Geprueft, &l.Bewertet, &l.Fehler)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l.Start, l.Ende = zeitLesen(start), zeitZeiger(ende)
	return &l, nil
}
