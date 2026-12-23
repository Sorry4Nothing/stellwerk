package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// markerTitel: einmalig Titel, Firma und Ort von U+0096 (Windows-Gedankenstrich, als Latin-1 gelesen)
// befreien und das Pensum neu aus dem Titel lesen.
const markerTitel = "018_titel_gedankenstrich"

// titelKorrigieren ersetzt U+0096 in job.titel, job.firma und job.ort durch «–» und liest das Pensum
// neu aus dem korrigierten Titel, aber nur, wenn der Titel eine eindeutige Angabe liefert. Der
// dedupe_key wird neu berechnet; trägt ihn schon eine andere Stelle, bleibt der alte. Es wird nichts
// zusammengeführt und nichts gelöscht. Alles in einer Transaktion, einmalig.
func titelKorrigieren(ctx context.Context, d *sql.DB) error {
	var schon int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerTitel).Scan(&schon); err != nil {
		return err
	}
	if schon > 0 {
		return nil
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	vorher, err := zaehlen(ctx, tx)
	if err != nil {
		return err
	}
	type zeile struct {
		id                   int64
		firma, titel, ort    string
		pensumMin, pensumMax int
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, firma, titel, ort, pensum_min, pensum_max FROM job
		WHERE instr(titel, char(150)) > 0 OR instr(firma, char(150)) > 0 OR instr(ort, char(150)) > 0 ORDER BY id`)
	if err != nil {
		return fmt.Errorf("titel: %w", err)
	}
	var zeilen []zeile
	for rows.Next() {
		var z zeile
		if err := rows.Scan(&z.id, &z.firma, &z.titel, &z.ort, &z.pensumMin, &z.pensumMax); err != nil {
			rows.Close()
			return err
		}
		zeilen = append(zeilen, z)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sort.Slice(zeilen, func(a, b int) bool { return zeilen[a].id < zeilen[b].id })
	for _, z := range zeilen {
		firma, titel, ort := model.GedankenstrichRepariert(z.firma), model.GedankenstrichRepariert(z.titel), model.GedankenstrichRepariert(z.ort)
		min, max := z.pensumMin, z.pensumMax
		if a, b := model.PensumImTitel(titel); a != 0 {
			min, max = a, b
		}
		key := model.DedupeKey(firma, titel, ort)
		if _, err := tx.ExecContext(ctx, `UPDATE job SET firma = ?1, titel = ?2, ort = ?3, pensum_min = ?4, pensum_max = ?5,
			firma_key = ?6,
			dedupe_key = CASE WHEN EXISTS (SELECT 1 FROM job WHERE dedupe_key = ?7 AND id != ?8) THEN dedupe_key ELSE ?7 END
			WHERE id = ?8`, firma, titel, ort, min, max, model.NeueMerkmale(firma, titel, ort).Firma, key, z.id); err != nil {
			return fmt.Errorf("titel: Stelle %d: %w", z.id, err)
		}
	}
	nachher, err := zaehlen(ctx, tx)
	if err != nil {
		return err
	}
	if nachher != vorher {
		return fmt.Errorf("titel: Zählung stimmt nicht (vorher %+v, nachher %+v); nichts übernommen", vorher, nachher)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (name) VALUES (?)`, markerTitel); err != nil {
		return err
	}
	return tx.Commit()
}
