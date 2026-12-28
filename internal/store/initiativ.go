package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// InitiativSpeichern legt den Eintrag an oder führt ihn nach (gleiche bereinigte Adresse).
// Ein bekannter Ort oder Kontakt geht nicht verloren, wenn der neue Fund keinen nennt.
func (s *Store) InitiativSpeichern(ctx context.Context, i model.Initiativ) error {
	i.URL = model.AdresseBereinigen(i.URL)
	key := model.AdresseKey(i.URL)
	if i.Firma == "" || key == "" {
		return errors.New("Firma oder Adresse fehlt")
	}
	jetzt := zeitText(s.jetzt())
	_, err := s.db.ExecContext(ctx, `INSERT INTO initiativ (firma, ort, url, url_key, kontakt, erstmals_gesehen, zuletzt_gesehen)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (url_key) DO UPDATE SET firma = excluded.firma, url = excluded.url, zuletzt_gesehen = excluded.zuletzt_gesehen,
			ort = CASE WHEN excluded.ort = '' THEN ort ELSE excluded.ort END,
			kontakt = CASE WHEN excluded.kontakt = '' THEN kontakt ELSE excluded.kontakt END`,
		i.Firma, i.Ort, i.URL, key, i.Kontakt, jetzt, jetzt)
	return err
}

// InitiativListe liefert alle Einträge nach Firma.
func (s *Store) InitiativListe(ctx context.Context) ([]model.Initiativ, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, firma, ort, url, kontakt, zuletzt_gesehen FROM initiativ ORDER BY firma COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Initiativ{}
	for rows.Next() {
		var i model.Initiativ
		var z string
		if err := rows.Scan(&i.ID, &i.Firma, &i.Ort, &i.URL, &i.Kontakt, &z); err != nil {
			return nil, err
		}
		i.ZuletztGesehen = zeitLesen(z)
		out = append(out, i)
	}
	return out, rows.Err()
}

// FirmaZuHost liefert aus der Firmenprüfung den Ort und ob es eine IT-Firma ist. Unbekannt: leer und false.
func (s *Store) FirmaZuHost(ctx context.Context, host string) (ort string, it bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT ort, prioritaet > 0 FROM firma_pruefung WHERE host = ?`, host).Scan(&ort, &it)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return ort, it, err
}
