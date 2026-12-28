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
	// Prioritaet: 1 für IT-Firmen (kommen zuerst dran), sonst 0.
	Prioritaet int
}

// Pruefergebnisse einer Firma.
const (
	PruefOffen    = "offen"
	PruefGefunden = "gefunden"
	PruefKeine    = "keine"
	PruefVerboten = "verboten" // robots.txt erlaubt es nicht
	PruefGesperrt = "gesperrt" // 403, 429 oder Captcha
)

// Fristen, nach denen eine Firma erneut geprüft wird. «gefunden» nie: die Quelle
// läuft dann im normalen Lauf. Sperren und Verbote kommen erst nach der langen
// Frist wieder dran, nie früher.
const (
	FristKeine  = 14 * 24 * time.Hour
	FristSperre = 30 * 24 * time.Hour
)

// FirmenErsetzen nimmt eine neu gelesene Firmenliste auf. Bekannte Firmen behalten
// ihr Ergebnis und ihren Zeitpunkt (Name, Ort, Webseite und Priorität werden
// aufgefrischt), neue sind «offen». Firmen, die nicht mehr in der Liste stehen
// (anderer Umkreis, aus OpenStreetMap entfernt), fallen weg, ausser «gefunden».
// Eine leere Liste löscht nichts.
func (s *Store) FirmenErsetzen(ctx context.Context, liste []Kandidat) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(liste) > 0 {
		neu := make(map[string]bool, len(liste))
		for _, k := range liste {
			neu[k.Host] = true
		}
		rows, err := tx.QueryContext(ctx, `SELECT host FROM firma_pruefung WHERE ergebnis != 'gefunden'`)
		if err != nil {
			return err
		}
		var weg []string
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return err
			}
			if !neu[h] {
				weg = append(weg, h)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, h := range weg {
			if _, err := tx.ExecContext(ctx, `DELETE FROM firma_pruefung WHERE host = ?`, h); err != nil {
				return err
			}
		}
	}
	for _, k := range liste {
		if _, err := tx.ExecContext(ctx, `INSERT INTO firma_pruefung (host, name, ort, website, prioritaet) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (host) DO UPDATE SET name = excluded.name, ort = excluded.ort,
				website = excluded.website, prioritaet = excluded.prioritaet`,
			k.Host, k.Name, k.Ort, k.Website, k.Prioritaet); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FirmenOffen liefert höchstens limit Firmen, die jetzt geprüft werden müssen:
// «offen», «keine» nach FristKeine, «verboten» und «gesperrt» nach FristSperre.
// Neue vor erneut zu prüfenden, IT vor dem Rest, dann nach Name (beständig).
func (s *Store) FirmenOffen(ctx context.Context, limit int) ([]Kandidat, error) {
	jetzt := s.jetzt()
	rows, err := s.db.QueryContext(ctx, `SELECT host, name, ort, website, prioritaet FROM firma_pruefung
		WHERE ergebnis = 'offen'
		   OR (ergebnis = 'keine' AND (geprueft IS NULL OR geprueft < ?))
		   OR (ergebnis IN ('verboten', 'gesperrt') AND (geprueft IS NULL OR geprueft < ?))
		ORDER BY (ergebnis = 'offen') DESC, prioritaet DESC, name COLLATE NOCASE, host LIMIT ?`,
		zeitText(jetzt.Add(-FristKeine)), zeitText(jetzt.Add(-FristSperre)), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Kandidat
	for rows.Next() {
		var k Kandidat
		if err := rows.Scan(&k.Host, &k.Name, &k.Ort, &k.Website, &k.Prioritaet); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// FirmenZahlen: Stand der Firmenprüfung für das Dashboard.
type FirmenZahlen struct {
	Gesamt     int `json:"gesamt"`
	Offen      int `json:"offen"`
	Geprueft   int `json:"geprueft"` // nicht offen
	Gefunden   int `json:"gefunden"`
	Keine      int `json:"keine"`
	Verboten   int `json:"verboten"`
	Gesperrt   int `json:"gesperrt"`
	ITGesamt   int `json:"it_gesamt"`
	ITGeprueft int `json:"it_geprueft"`
}

// FirmenZaehlen zählt die Firmen nach Ergebnis.
func (s *Store) FirmenZaehlen(ctx context.Context) (FirmenZahlen, error) {
	var z FirmenZahlen
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(ergebnis = 'offen'), 0), COALESCE(SUM(ergebnis != 'offen'), 0),
		COALESCE(SUM(ergebnis = 'gefunden'), 0), COALESCE(SUM(ergebnis = 'keine'), 0),
		COALESCE(SUM(ergebnis = 'verboten'), 0), COALESCE(SUM(ergebnis = 'gesperrt'), 0),
		COALESCE(SUM(prioritaet > 0), 0), COALESCE(SUM(prioritaet > 0 AND ergebnis != 'offen'), 0)
		FROM firma_pruefung`).Scan(&z.Gesamt, &z.Offen, &z.Geprueft, &z.Gefunden, &z.Keine,
		&z.Verboten, &z.Gesperrt, &z.ITGesamt, &z.ITGeprueft)
	return z, err
}

// FirmaErgebnis hält das Ergebnis der Prüfung fest.
func (s *Store) FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE firma_pruefung SET ergebnis = ?, karriereseite = ?, geprueft = ? WHERE host = ?`,
		ergebnis, karriereseite, zeitText(s.jetzt()), host)
	return err
}

// FirmaSeite ist eine Firma der Firmenprüfung mit ihrer Webseite. Karriereseite ist nur bei «gefunden» gesetzt.
type FirmaSeite struct {
	Host, Name, Ort, Website, Karriereseite string
	Gesperrt                                bool // Sperre oder Verbot: erst nach einer neuen Prüfung wieder abrufen
}

// FirmenBekannt liefert alle Firmen der Prüfung, auch die noch offenen und die gesperrten.
func (s *Store) FirmenBekannt(ctx context.Context) ([]FirmaSeite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT host, name, ort, website, CASE WHEN ergebnis = 'gefunden' THEN karriereseite ELSE '' END,
		ergebnis IN ('verboten', 'gesperrt') FROM firma_pruefung ORDER BY name COLLATE NOCASE, host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FirmaSeite
	for rows.Next() {
		var f FirmaSeite
		if err := rows.Scan(&f.Host, &f.Name, &f.Ort, &f.Website, &f.Karriereseite, &f.Gesperrt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
