package store

import (
	"context"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// JobsZaehlen zählt die Stellen, die der Filter trifft, ohne Obergrenze.
func (s *Store) JobsZaehlen(ctx context.Context, f JobFilter) (n int, err error) {
	wo, args := f.bedingung()
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job`+wo, args...).Scan(&n)
	return n, err
}

// JobZahlen sind die Zahlen über der Stellenliste.
type JobZahlen struct {
	Bewertet    int      `json:"bewertet"`
	Wartet      int      `json:"wartet"`    // ohne Match, mit Text
	OhneText    int      `json:"ohne_text"` // ohne Match, Inserat-Text fehlt
	Gespeichert int      `json:"gespeichert"`
	Initiativ   int      `json:"initiativ"`
	Firmen      []string `json:"firmen"`
}

// Zahlen zählt im Filter, wie viele Stellen bewertet sind und wie viele warten, dazu die Gesamtzahlen ohne Filter.
func (s *Store) Zahlen(ctx context.Context, f JobFilter) (z JobZahlen, err error) {
	wo, args := f.bedingung()
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(match),
		COALESCE(SUM(match IS NULL AND NOT (`+ohneText+`)), 0), COALESCE(SUM(match IS NULL AND `+ohneText+`), 0) FROM job`+wo, args...).
		Scan(&z.Bewertet, &z.Wartet, &z.OhneText); err != nil {
		return z, err
	}
	if err = s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM job), (SELECT COUNT(*) FROM initiativ)`).Scan(&z.Gespeichert, &z.Initiativ); err != nil {
		return z, err
	}
	z.Firmen = []string{}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT firma FROM job WHERE firma != '' ORDER BY firma COLLATE NOCASE, firma`)
	if err != nil {
		return z, err
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return z, err
		}
		z.Firmen = append(z.Firmen, n)
	}
	return z, rows.Err()
}

// BekannteMitText liefert die Stellen, die unter dieser Adresse schon mit Inserat-Text gespeichert sind,
// so wie sie heissen (Titel, Firma, Ort). Der Firmen-Adapter spart sich damit das erneute Lesen.
func (s *Store) BekannteMitText(ctx context.Context, adresse string) ([]model.NeueStelle, error) {
	key := model.AdresseKey(model.AdresseBereinigen(adresse))
	if key == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT j.titel, j.firma, j.ort FROM fundort f JOIN job j ON j.id = f.job_id
		WHERE f.url_key = ? AND j.text != '' ORDER BY j.id`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.NeueStelle
	for rows.Next() {
		n := model.NeueStelle{URL: adresse}
		if err := rows.Scan(&n.Titel, &n.Firma, &n.Ort); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Jetzt ist die Uhrzeit des Speichers; der Stand einer Liste vergleicht sich damit.
func (s *Store) Jetzt() time.Time { return s.jetzt() }
