package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// FormularLesen liefert den letzten Durchgang einer Stelle, nil ohne.
func (s *Store) FormularLesen(ctx context.Context, jobID int64) (*model.Formular, error) {
	var f model.Formular
	var auftrag, felder string
	var geprueft sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, job_id, zustand, grund, auftrag, felder, fingerabdruck, bilder, belege, geprueft_am
		FROM formular WHERE job_id = ?`, jobID).
		Scan(&f.ID, &f.JobID, &f.Zustand, &f.Grund, &auftrag, &felder, &f.Fingerabdruck, &f.Bilder, &f.Belege, &geprueft)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if geprueft.Valid {
		t := zeitLesen(geprueft.String)
		f.GeprueftAm = &t
	}
	return &f, errors.Join(json.Unmarshal([]byte(auftrag), &f.Auftrag), json.Unmarshal([]byte(felder), &f.Felder))
}

// FormularStaende liefert Zustand und Grund aller Durchgänge, je Stelle.
func (s *Store) FormularStaende(ctx context.Context) (map[int64]model.Formular, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT job_id, zustand, grund FROM formular`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]model.Formular{}
	for rows.Next() {
		var f model.Formular
		if err := rows.Scan(&f.JobID, &f.Zustand, &f.Grund); err != nil {
			return nil, err
		}
		out[f.JobID] = f
	}
	return out, rows.Err()
}

// FormularBeginnen startet einen Durchgang und gibt seine Nummer zurück. Eine frühere Prüfung der Bewerbung gilt damit
// nicht mehr. Läuft schon einer oder ist die Bewerbung geplant, unterwegs, verschickt oder unklar: ErrVersandLaeuft.
func (s *Store) FormularBeginnen(ctx context.Context, jobID int64, a model.FormularAuftrag, adresseBestaetigt bool) (id int64, err error) {
	auftrag, err := json.Marshal(a)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `INSERT INTO formular (job_id, zustand, auftrag, begonnen)
		SELECT ?1, 'laeuft', ?2, ?3
			WHERE EXISTS (SELECT 1 FROM job WHERE id = ?1 AND status IN ('gefunden', 'dossier_bereit'))
			AND NOT EXISTS (SELECT 1 FROM versand WHERE job_id = ?1 AND zustand IN ('geplant', 'laeuft', 'verschickt', 'unklar'))
		ON CONFLICT (job_id) DO UPDATE SET zustand = 'laeuft', grund = '', auftrag = ?2, fingerabdruck = '', bilder = 0, belege = 0,
			begonnen = ?3, geprueft_am = NULL
			WHERE formular.zustand != 'laeuft'
		RETURNING id`, jobID, string(auftrag), zeitText(s.jetzt())).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrVersandLaeuft
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE versand SET zustand = 'entwurf', grund = '', zeitpunkt = NULL, geaendert = ? WHERE job_id = ?`,
		zeitText(s.jetzt()), jobID); err != nil {
		return 0, err
	}
	if adresseBestaetigt {
		if _, err := tx.ExecContext(ctx, `UPDATE job SET weg_fest = 1 WHERE id = ? AND weg_art = 'formular' AND weg_adresse = ?`, jobID, a.URL); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// FormularErgebnis hält das Ende eines laufenden Durchgangs fest.
func (s *Store) FormularErgebnis(ctx context.Context, f model.Formular) error {
	auftrag, err := json.Marshal(f.Auftrag)
	if err != nil {
		return err
	}
	felder, err := json.Marshal(append([]model.FormularFeld{}, f.Felder...))
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE formular SET zustand = ?, grund = ?, auftrag = ?, felder = ?, fingerabdruck = ?, bilder = ?, geprueft_am = ?
		WHERE id = ? AND zustand = 'laeuft'`, f.Zustand, f.Grund, string(auftrag), string(felder), f.Fingerabdruck, f.Bilder, zeitText(s.jetzt()), f.ID)
	return genauEine(res, err)
}

// FormularUngueltig lässt das Ergebnis eines Durchgangs verfallen, zum Beispiel weil die Firma das Formular geändert hat.
func (s *Store) FormularUngueltig(ctx context.Context, jobID int64, grund string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE formular SET zustand = 'fehler', grund = ? WHERE job_id = ? AND zustand != 'laeuft'`, grund, jobID)
	return err
}

// FormularBelege merkt sich, wie viele Bilder nach dem Absenden abgelegt sind.
func (s *Store) FormularBelege(ctx context.Context, jobID int64, n int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE formular SET belege = ? WHERE job_id = ?`, n, jobID)
	return err
}

// FormulareAbgebrochen beendet Durchgänge, die ein früherer Programmlauf offen liess. Sie haben nichts abgesendet.
func (s *Store) FormulareAbgebrochen(ctx context.Context, vor time.Time, grund string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE formular SET zustand = 'fehler', grund = ? WHERE zustand = 'laeuft' AND begonnen < ?`, grund, zeitText(vor))
	return err
}

// FormularAntworten liefert die gemerkten Antworten nach Schlüssel.
func (s *Store) FormularAntworten(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT schluessel, wert FROM formular_antwort`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, w string
		if err := rows.Scan(&k, &w); err != nil {
			return nil, err
		}
		out[k] = w
	}
	return out, rows.Err()
}

// FormularAntwortMerken speichert eine Antwort für spätere Formulare; mit leerem Wert vergisst es sie.
func (s *Store) FormularAntwortMerken(ctx context.Context, schluessel, wert string) error {
	if wert == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM formular_antwort WHERE schluessel = ?`, schluessel)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO formular_antwort (schluessel, wert, geaendert) VALUES (?1, ?2, ?3)
		ON CONFLICT (schluessel) DO UPDATE SET wert = ?2, geaendert = ?3`, schluessel, wert, zeitText(s.jetzt()))
	return err
}
