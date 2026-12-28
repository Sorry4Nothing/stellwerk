package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// AblageAuftrag ist eine Dossier-Version, die noch in die Ablage kopiert werden muss.
type AblageAuftrag struct {
	DossierID, JobID int64
	Version          int
	Marke            string // aus ablage_offen: nur wer dieselbe Marke hat, darf den Auftrag abhaken
	DocxPfad         string // relativ zum Datenordner
	Erstellt         time.Time
	Firma, Titel     string
	Pfad             string // Kopie einer früheren Version derselben Stelle, leer = noch keine
}

// AblageVormerken merkt die Kopie einer Version vor. Eine neue Erzeugung derselben Version setzt eine neue Marke.
func (s *Store) AblageVormerken(ctx context.Context, dossierID int64) error {
	marke := strconv.FormatInt(time.Now().UnixNano(), 36)
	return gefunden(s.db.ExecContext(ctx, `UPDATE dossier SET ablage_offen = ? WHERE id = ?`, marke, dossierID))
}

// AblageOffen liefert alle ausstehenden Kopien, älteste zuerst.
func (s *Store) AblageOffen(ctx context.Context) ([]AblageAuftrag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.job_id, d.version, d.ablage_offen, d.docx_pfad, d.erstellt, j.firma, j.titel,
		COALESCE((SELECT f.ablage_pfad FROM dossier f WHERE f.job_id = d.job_id AND f.ablage_pfad <> '' ORDER BY f.version LIMIT 1), '')
		FROM dossier d JOIN job j ON j.id = d.job_id WHERE d.ablage_offen <> '' ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AblageAuftrag
	for rows.Next() {
		var a AblageAuftrag
		var erstellt string
		if err := rows.Scan(&a.DossierID, &a.JobID, &a.Version, &a.Marke, &a.DocxPfad, &erstellt, &a.Firma, &a.Titel, &a.Pfad); err != nil {
			return nil, err
		}
		a.Erstellt = zeitLesen(erstellt)
		out = append(out, a)
	}
	return out, rows.Err()
}

// AblageErledigt trägt den Ordner der Kopie ein und hakt den Auftrag ab, ausser das Dossier
// wurde inzwischen neu erzeugt (andere Marke): dann bleibt er offen.
func (s *Store) AblageErledigt(ctx context.Context, dossierID int64, marke, pfad string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE dossier SET ablage_pfad = ?1,
		ablage_offen = CASE WHEN ablage_offen = ?2 THEN '' ELSE ablage_offen END WHERE id = ?3`, pfad, marke, dossierID)
	return err
}

// AblageOrdnerFremd sagt, ob schon eine andere Stelle unter diesem Ordner (mit «/» am Ende) liegt.
func (s *Store) AblageOrdnerFremd(ctx context.Context, ordner string, jobID int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM dossier WHERE job_id <> ? AND substr(ablage_pfad, 1, length(?)) = ?`,
		jobID, ordner, ordner).Scan(&n)
	return n > 0, err
}

// BeilagenLesen gibt die Wahl einer Stelle zurück; nil = nichts gewählt.
func (s *Store) BeilagenLesen(ctx context.Context, jobID int64) ([]string, error) {
	var roh sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT beilagen FROM job WHERE id = ?`, jobID).Scan(&roh)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNichtGefunden
	}
	if err != nil || !roh.Valid {
		return nil, err
	}
	namen := []string{}
	return namen, json.Unmarshal([]byte(roh.String), &namen)
}

// BeilagenSetzen speichert die Wahl; nil = zurück zum Standard.
func (s *Store) BeilagenSetzen(ctx context.Context, jobID int64, namen []string) error {
	var wert any
	if namen != nil {
		b, err := json.Marshal(namen)
		if err != nil {
			return err
		}
		wert = string(b)
	}
	return gefunden(s.db.ExecContext(ctx, `UPDATE job SET beilagen = ? WHERE id = ?`, wert, jobID))
}
