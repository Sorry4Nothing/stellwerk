package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// bekannteStelle sucht die Stelle, zu der n gehört: zuerst derselbe Schlüssel aus Firma, Titel
// und Ort, dann dieselbe bereinigte Fund-Adresse (bei jobs.ch die Inserat-Nummer), dann gleiche bereinigte Firma mit ähnlichem
// Titel oder mit einem Titel, der der Anfang des anderen ist (Regeln und Schwellen: model/dedupe.go,
// model/titelanfang.go). ok ist false, wenn die Stelle neu ist.
// Die unscharfe Suche liest nur Stellen, deren firma_key mit demselben Wort beginnt (Index), nie die ganze
// Tabelle: so findet sie Firmen mit gleichem FirmaKey und mit gleichem FirmaKeyVoll.
func bekannteStelle(ctx context.Context, tx *sql.Tx, n model.NeueStelle, key string) (id int64, ok bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM job WHERE dedupe_key = ?`, key).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	m := model.NeueMerkmale(n.Firma, n.Titel, n.Ort)
	neu := model.NeueTitelanfangStelle(n.Firma, n.Titel, n.Ort, n.PensumMin, n.PensumMax)
	if adr := model.AdresseKey(n.URL); adr != "" {
		kand, err := kandidaten(ctx, tx, `SELECT DISTINCT j.id, j.firma, j.titel, j.ort, j.pensum_min, j.pensum_max, j.firma_kuerzel FROM fundort f
			JOIN job j ON j.id = f.job_id WHERE f.url_key = ? ORDER BY j.id`, adr)
		if err != nil {
			return 0, false, err
		}
		for _, k := range kand {
			if m.GleicheStelleBeiAdresse(k.m, adr) {
				return k.id, true, kuerzelMerken(ctx, tx, k, m)
			}
		}
	}
	if wort, _, _ := strings.Cut(m.Firma, " "); wort != "" {
		kand, err := kandidaten(ctx, tx, `SELECT id, firma, titel, ort, pensum_min, pensum_max, firma_kuerzel FROM job
			WHERE firma_key >= ?1 AND firma_key < ?1 || '!' ORDER BY id`, wort) // «!» folgt auf das Leerzeichen
		if err != nil {
			return 0, false, err
		}
		for _, k := range kand {
			if m.GleicheStelle(k.m) || neu.Titelanfang(k.stelle).Paar() {
				return k.id, true, kuerzelMerken(ctx, tx, k, m)
			}
		}
	}
	return 0, false, nil
}

// kuerzelMerken hält das Kürzel fest, wenn die Stelle bisher keines nennt. Sonst nähme «Stadt X, Amt Y»
// nach (ABC) auch noch (DEF) auf.
func kuerzelMerken(ctx context.Context, tx *sql.Tx, k kandidat, neu model.Merkmale) error {
	if neu.Kuerzel == "" || k.m.Kuerzel != "" || k.m.Firma != neu.Firma {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE job SET firma_kuerzel = ? WHERE id = ?`, neu.Kuerzel, k.id)
	return err
}

type kandidat struct {
	id     int64
	m      model.Merkmale
	stelle model.TitelanfangStelle
}

func kandidaten(ctx context.Context, tx *sql.Tx, abfrage, arg string) ([]kandidat, error) {
	rows, err := tx.QueryContext(ctx, abfrage, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []kandidat
	for rows.Next() {
		var k kandidat
		var firma, titel, ort, kuerzel string
		var pmin, pmax int
		if err := rows.Scan(&k.id, &firma, &titel, &ort, &pmin, &pmax, &kuerzel); err != nil {
			return nil, err
		}
		k.stelle = model.NeueTitelanfangStelle(firma, titel, ort, pmin, pmax)
		if k.stelle.M.Kuerzel == "" {
			k.stelle.M.Kuerzel = kuerzel
		}
		k.m = k.stelle.M
		out = append(out, k)
	}
	return out, rows.Err()
}
