package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const quelleSpalten = `id, name, art, adresse, aktiv, zustand, zustand_grund, letzter_lauf, letzte_anzahl`

func scanQuelle(s scanner) (model.Quelle, error) {
	var q model.Quelle
	var aktiv int
	var lauf sql.NullString
	if err := s.Scan(&q.ID, &q.Name, &q.Art, &q.Adresse, &aktiv, &q.Zustand, &q.ZustandGrund, &lauf, &q.LetzteAnzahl); err != nil {
		return q, err
	}
	q.Aktiv = aktiv == 1
	q.LetzterLauf = zeitZeiger(lauf)
	return q, nil
}

// QuelleAnlegen legt eine Quelle an. Gibt es den Namen schon, kommt die bestehende zurück.
func (s *Store) QuelleAnlegen(ctx context.Context, name, art, adresse string) (model.Quelle, error) {
	if name == "" {
		return model.Quelle{}, errors.New("Name fehlt")
	}
	switch art {
	case model.ArtPortal, model.ArtFirma, model.ArtMail, model.ArtAdzuna, model.ArtWebsuche:
	default:
		return model.Quelle{}, fmt.Errorf("unbekannte Art %q", art)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO quelle (name, art, adresse) VALUES (?, ?, ?)
		ON CONFLICT (name) DO NOTHING`, name, art, adresse); err != nil {
		return model.Quelle{}, err
	}
	return scanQuelle(s.db.QueryRowContext(ctx, `SELECT `+quelleSpalten+` FROM quelle WHERE name = ?`, name))
}

// Quelle liest eine Quelle.
func (s *Store) Quelle(ctx context.Context, id int64) (model.Quelle, error) {
	q, err := scanQuelle(s.db.QueryRowContext(ctx, `SELECT `+quelleSpalten+` FROM quelle WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return q, ErrNichtGefunden
	}
	return q, err
}

// Quellen liefert alle Quellen nach Name.
func (s *Store) Quellen(ctx context.Context) ([]model.Quelle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+quelleSpalten+` FROM quelle ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Quelle{}
	for rows.Next() {
		q, err := scanQuelle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// QuelleAktivSetzen schaltet eine Quelle an oder aus.
func (s *Store) QuelleAktivSetzen(ctx context.Context, id int64, aktiv bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE quelle SET aktiv = ? WHERE id = ?`, boolInt(aktiv), id)
	return gefunden(res, err)
}

// QuelleZustandSetzen hält eine Quelle an (z. B. nach 403) oder setzt sie auf «ok» zurück.
func (s *Store) QuelleZustandSetzen(ctx context.Context, id int64, zustand, grund string) error {
	switch zustand {
	case model.ZustandOK, model.ZustandAngehalten, model.ZustandFehler:
	default:
		return fmt.Errorf("unbekannter Zustand %q", zustand)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE quelle SET zustand = ?, zustand_grund = ? WHERE id = ?`, zustand, grund, id)
	return gefunden(res, err)
}

// LaufStarten beginnt einen Durchgang für eine Quelle.
func (s *Store) LaufStarten(ctx context.Context, quelleID int64) (model.Lauf, error) {
	start := s.jetzt()
	res, err := s.db.ExecContext(ctx, `INSERT INTO lauf (quelle_id, start) VALUES (?, ?)`, quelleID, zeitText(start))
	if err != nil {
		return model.Lauf{}, err
	}
	id, _ := res.LastInsertId()
	return model.Lauf{ID: id, QuelleID: quelleID, Start: start}, nil
}

// LaufBeenden schliesst den Durchgang ab und führt die Quelle nach.
// fehler leer heisst: gelungen.
func (s *Store) LaufBeenden(ctx context.Context, id int64, gefunden, neu int, fehler string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ende := zeitText(s.jetzt())
	var quelleID int64
	if err := tx.QueryRowContext(ctx, `SELECT quelle_id FROM lauf WHERE id = ?`, id).Scan(&quelleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNichtGefunden
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE lauf SET ende = ?, gefunden = ?, neu = ?, fehler = ? WHERE id = ?`,
		ende, gefunden, neu, fehler, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE quelle SET letzter_lauf = ?, letzte_anzahl = ? WHERE id = ?`,
		ende, gefunden, quelleID); err != nil {
		return err
	}
	return tx.Commit()
}

// Laeufe liefert die letzten Durchgänge einer Quelle, neueste zuerst.
func (s *Store) Laeufe(ctx context.Context, quelleID int64, limit int) ([]model.Lauf, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, quelle_id, start, ende, gefunden, neu, fehler FROM lauf
		WHERE quelle_id = ? ORDER BY start DESC, id DESC LIMIT ?`, quelleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Lauf{}
	for rows.Next() {
		var l model.Lauf
		var start string
		var ende sql.NullString
		if err := rows.Scan(&l.ID, &l.QuelleID, &start, &ende, &l.Gefunden, &l.Neu, &l.Fehler); err != nil {
			return nil, err
		}
		l.Start = zeitLesen(start)
		l.Ende = zeitZeiger(ende)
		out = append(out, l)
	}
	return out, rows.Err()
}
