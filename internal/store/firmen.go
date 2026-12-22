package store

import (
	"context"
	"time"
)

// Kandidat ist eine Firma, deren Webseite auf eine Karriereseite geprüft wird (oder wurde).
type Kandidat struct {
	Host    string
	Name    string
	Ort     string
	Website string
}

// Pruefergebnisse einer Firma.
const (
	PruefOffen    = "offen"
	PruefGefunden = "gefunden"
	PruefKeine    = "keine"
	PruefVerboten = "verboten" // robots.txt erlaubt es nicht
	PruefGesperrt = "gesperrt" // 403, 429 oder Captcha
)

// FirmenErsetzen nimmt eine neu gelesene Firmenliste auf. Wartende Einträge und
// Ergebnisse, die älter sind als neuPruefenNach, werden verworfen; was jünger ist
// oder «gefunden» heisst, bleibt, damit nichts doppelt geprüft wird.
func (s *Store) FirmenErsetzen(ctx context.Context, liste []Kandidat, neuPruefenNach time.Duration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	grenze := zeitText(s.jetzt().Add(-neuPruefenNach))
	if _, err := tx.ExecContext(ctx, `DELETE FROM firma_pruefung WHERE ergebnis = 'offen'
		OR (ergebnis != 'gefunden' AND (geprueft IS NULL OR geprueft < ?))`, grenze); err != nil {
		return err
	}
	for _, k := range liste {
		if _, err := tx.ExecContext(ctx, `INSERT INTO firma_pruefung (host, name, ort, website) VALUES (?, ?, ?, ?)
			ON CONFLICT (host) DO NOTHING`, k.Host, k.Name, k.Ort, k.Website); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FirmenOffen liefert höchstens limit Firmen, die noch geprüft werden müssen.
func (s *Store) FirmenOffen(ctx context.Context, limit int) ([]Kandidat, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT host, name, ort, website FROM firma_pruefung
		WHERE ergebnis = 'offen' ORDER BY host LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Kandidat
	for rows.Next() {
		var k Kandidat
		if err := rows.Scan(&k.Host, &k.Name, &k.Ort, &k.Website); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// FirmaErgebnis hält das Ergebnis der Prüfung fest.
func (s *Store) FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE firma_pruefung SET ergebnis = ?, karriereseite = ?, geprueft = ? WHERE host = ?`,
		ergebnis, karriereseite, zeitText(s.jetzt()), host)
	return err
}
