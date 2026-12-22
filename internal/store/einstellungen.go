package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// EinstellungenLesen gibt alle gespeicherten Schlüssel mit ihrem Wert (JSON-Text) zurück.
func (s *Store) EinstellungenLesen(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT schluessel, wert FROM einstellung`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// EinstellungenSchreiben speichert alle Paare in einer Transaktion: ganz oder gar nicht.
func (s *Store) EinstellungenSchreiben(ctx context.Context, werte map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range werte {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO einstellung (schluessel, wert) VALUES (?, ?)
			 ON CONFLICT (schluessel) DO UPDATE SET wert = excluded.wert`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GeoLesen sucht einen Ort im Zwischenspeicher. bekannt = false: noch nie gefragt.
// bekannt = true mit p = nil: der Dienst kannte den Ort nicht.
func (s *Store) GeoLesen(ctx context.Context, anfrage string) (p *model.Punkt, bekannt bool, err error) {
	var gefunden int
	var pt model.Punkt
	err = s.db.QueryRowContext(ctx, `SELECT gefunden, lat, lon, name FROM geocache WHERE anfrage = ?`, anfrage).
		Scan(&gefunden, &pt.Lat, &pt.Lon, &pt.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if gefunden == 0 {
		return nil, true, nil
	}
	return &pt, true, nil
}

// GeoSchreiben merkt sich das Ergebnis; p = nil heisst «nicht gefunden».
func (s *Store) GeoSchreiben(ctx context.Context, anfrage string, p *model.Punkt) error {
	pt := model.Punkt{}
	if p != nil {
		pt = *p
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO geocache (anfrage, gefunden, lat, lon, name, zeit) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (anfrage) DO UPDATE SET gefunden = excluded.gefunden, lat = excluded.lat,
		   lon = excluded.lon, name = excluded.name, zeit = excluded.zeit`,
		anfrage, boolInt(p != nil), pt.Lat, pt.Lon, pt.Name, zeitText(s.jetzt()))
	return err
}
