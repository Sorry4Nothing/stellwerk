package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const dossierSpalten = `id, job_id, version, json, docx_pfad, pdf_pfad, erstellt`

func scanDossier(s scanner) (model.Dossier, error) {
	var d model.Dossier
	var e string
	if err := s.Scan(&d.ID, &d.JobID, &d.Version, &d.JSON, &d.DocxPfad, &d.PDFPfad, &e); err != nil {
		return d, err
	}
	d.Erstellt, d.Word = zeitLesen(e), !strings.HasSuffix(d.DocxPfad, ".pdf")
	return d, nil
}

// DossierAnlegen speichert den JSON-Text als nächste Version. Frühere Versionen bleiben.
func (s *Store) DossierAnlegen(ctx context.Context, jobID int64, jsonText string) (model.Dossier, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Dossier{}, err
	}
	defer tx.Rollback()
	var existiert int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM job WHERE id = ?`, jobID).Scan(&existiert); err != nil {
		return model.Dossier{}, err
	}
	if existiert == 0 {
		return model.Dossier{}, ErrNichtGefunden
	}
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM dossier WHERE job_id = ?`, jobID).Scan(&version); err != nil {
		return model.Dossier{}, err
	}
	jetzt := s.jetzt()
	res, err := tx.ExecContext(ctx, `INSERT INTO dossier (job_id, version, json, erstellt) VALUES (?, ?, ?, ?)`,
		jobID, version, jsonText, zeitText(jetzt))
	if err != nil {
		return model.Dossier{}, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return model.Dossier{}, err
	}
	return model.Dossier{ID: id, JobID: jobID, Version: version, JSON: jsonText, Erstellt: jetzt, Word: true}, nil
}

// DossierDateien trägt die erzeugten Dateien einer Version ein. docxPfad ist das Anschreiben: Word, oder PDF bei der
// eigenen Vorlage.
func (s *Store) DossierDateien(ctx context.Context, id int64, docxPfad, pdfPfad string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE dossier SET docx_pfad = ?, pdf_pfad = ? WHERE id = ?`, docxPfad, pdfPfad, id)
	return gefunden(res, err)
}

// DossierVerwerfen entfernt eine Version, deren Dateien sich nicht ablegen liessen.
func (s *Store) DossierVerwerfen(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dossier WHERE id = ?`, id)
	return err
}

// Dossiers liefert alle Versionen einer Stelle, neueste zuerst.
func (s *Store) Dossiers(ctx context.Context, jobID int64) ([]model.Dossier, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+dossierSpalten+` FROM dossier WHERE job_id = ? ORDER BY version DESC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Dossier{}
	for rows.Next() {
		d, err := scanDossier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Dossier liest eine bestimmte Version.
func (s *Store) Dossier(ctx context.Context, jobID int64, version int) (model.Dossier, error) {
	d, err := scanDossier(s.db.QueryRowContext(ctx, `SELECT `+dossierSpalten+` FROM dossier WHERE job_id = ? AND version = ?`, jobID, version))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNichtGefunden
	}
	return d, err
}
