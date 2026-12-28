package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const anschreibenSpalten = `job_id, zustand, grund, teile, modell, angaben_version, dossier_version, automatisch, veraltet, erstellt, geaendert, freigegeben`

func scanAnschreiben(s scanner) (model.Anschreiben, error) {
	var a model.Anschreiben
	var teile, erstellt, geaendert string
	var frei sql.NullString
	if err := s.Scan(&a.JobID, &a.Zustand, &a.Grund, &teile, &a.Modell, &a.AngabenVersion, &a.DossierVersion,
		&a.Automatisch, &a.Veraltet, &erstellt, &geaendert, &frei); err != nil {
		return a, err
	}
	a.Erstellt, a.Geaendert, a.Freigegeben = zeitLesen(erstellt), zeitLesen(geaendert), zeitZeiger(frei)
	return a, json.Unmarshal([]byte(teile), &a.Teile)
}

// AnschreibenLesen liefert den Stand einer Stelle, nil ohne.
func (s *Store) AnschreibenLesen(ctx context.Context, jobID int64) (*model.Anschreiben, error) {
	a, err := scanAnschreiben(s.db.QueryRowContext(ctx, `SELECT `+anschreibenSpalten+` FROM anschreiben WHERE job_id = ?`, jobID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AnschreibenOffen liefert alle Anschreiben zu Stellen, die noch nicht beworben sind, zuletzt geänderte zuerst.
func (s *Store) AnschreibenOffen(ctx context.Context) ([]model.Anschreiben, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+anschreibenSpalten+` FROM anschreiben
		WHERE job_id IN (SELECT id FROM job WHERE status IN ('gefunden', 'dossier_bereit')) ORDER BY geaendert DESC, job_id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Anschreiben
	for rows.Next() {
		a, err := scanAnschreiben(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AnschreibenSpeichern legt den Stand an oder ersetzt ihn. Der Zeitpunkt des Anlegens bleibt.
func (s *Store) AnschreibenSpeichern(ctx context.Context, a model.Anschreiben) error {
	teile, err := json.Marshal(a.Teile)
	if err != nil {
		return err
	}
	jetzt := zeitText(s.jetzt())
	_, err = s.db.ExecContext(ctx, `INSERT INTO anschreiben (`+anschreibenSpalten+`) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?10, ?11)
		ON CONFLICT (job_id) DO UPDATE SET zustand = ?2, grund = ?3, teile = ?4, modell = ?5, angaben_version = ?6, dossier_version = ?7,
			automatisch = ?8, veraltet = ?9, geaendert = ?10, freigegeben = ?11`,
		a.JobID, a.Zustand, a.Grund, string(teile), a.Modell, a.AngabenVersion, a.DossierVersion,
		boolInt(a.Automatisch), boolInt(a.Veraltet), jetzt, nullZeit(a.Freigegeben))
	return err
}

// AnschreibenLoeschen vergisst einen Versuch, der nichts ergeben hat. Dossier-Versionen bleiben.
func (s *Store) AnschreibenLoeschen(ctx context.Context, jobID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM anschreiben WHERE job_id = ?`, jobID)
	return err
}

// AnschreibenVeralten markiert, was aus einer anderen Fassung der Angaben stammt und noch nicht verschickt ist.
func (s *Store) AnschreibenVeralten(ctx context.Context, angabenVersion int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE anschreiben SET veraltet = 1 WHERE angaben_version NOT IN (0, ?) AND zustand != 'verworfen'
		AND NOT EXISTS (SELECT 1 FROM versand v WHERE v.job_id = anschreiben.job_id AND v.zustand IN ('laeuft', 'verschickt', 'unklar'))`, angabenVersion)
	return err
}

// AnschreibenUnterbrochen räumt nach einem Neustart auf: was noch «läuft», läuft nicht mehr.
func (s *Store) AnschreibenUnterbrochen(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE anschreiben SET zustand = CASE WHEN dossier_version > 0 THEN 'entwurf' ELSE 'fehler' END,
		grund = 'Das Schreiben wurde unterbrochen. Starte es nochmals.' WHERE zustand = 'laeuft'`)
	return err
}

// AnschreibenAutomatischSeit zählt, wie viele Stellwerk seit von selbst angelegt hat.
func (s *Store) AnschreibenAutomatischSeit(ctx context.Context, von time.Time) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM anschreiben WHERE automatisch = 1 AND erstellt >= ?`, zeitText(von)).Scan(&n)
	return n, err
}

// AnschreibenKandidaten sind neue Stellen ab einem Match mit Originaltext und noch ohne Dossier, die beste zuerst.
func (s *Store) AnschreibenKandidaten(ctx context.Context, abMatch, limit int) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM job WHERE status = 'gefunden' AND abgelaufen = 0 AND vorfilter != 'aus'
		AND match >= ? AND text_rang >= ? AND TRIM(text) != ''
		AND NOT EXISTS (SELECT 1 FROM anschreiben a WHERE a.job_id = job.id) AND NOT EXISTS (SELECT 1 FROM dossier d WHERE d.job_id = job.id)
		ORDER BY match DESC, id DESC LIMIT ?`, abMatch, model.TextRangPortal, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// FreigegebeneBriefe liefert den Dossier-Text der zuletzt freigegebenen Anschreiben, ohne die Stelle selbst.
func (s *Store) FreigegebeneBriefe(ctx context.Context, ohne int64, limit int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.json FROM anschreiben a JOIN dossier d ON d.job_id = a.job_id AND d.version = a.dossier_version
		WHERE a.zustand = 'freigegeben' AND a.job_id != ? ORDER BY a.freigegeben DESC LIMIT ?`, ohne, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// InseratTextSetzen übernimmt den Originaltext, den der Nutzer eingefügt hat. Er gilt so viel wie ein Text aus einem Portal.
func (s *Store) InseratTextSetzen(ctx context.Context, jobID int64, text string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE job SET text = ?1, text_rang = ?2, fehlt = CASE WHEN fehlt = ?4 THEN '' ELSE fehlt END,
		neu_bewerten = CASE WHEN match IS NOT NULL THEN 1 ELSE neu_bewerten END WHERE id = ?3`, text, model.TextRangPortal, jobID, model.HinweisTextFehlt)
	return gefunden(res, err)
}
