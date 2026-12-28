package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

var (
	// ErrNachweisUebertragen: die Bewerbung steht schon im Job-Room, Datum und Weg bleiben.
	ErrNachweisUebertragen = errors.New("Bewerbung ist schon übertragen")
	// ErrNichtVerschickt: die Bewerbung zählt nicht als verschickt und gehört nicht in den Nachweis.
	ErrNichtVerschickt = errors.New("Bewerbung ist nicht verschickt")
)

// verschickte sind alle wirklich verschickten Bewerbungen, höchstens eine Zeile je Stelle: von Stellwerk verschickt
// (kein Test, nicht «unklar») oder vom Nutzer mit Datum und Weg nachgetragen. am ist der echte Zeitpunkt.
const verschickte = `(SELECT j.id AS job_id, COALESCE(v.verschickt_am, n.von_hand_am) AS am, v.id IS NULL AS von_hand,
		v.art AS art, v.empfaenger AS empfaenger, COALESCE(n.zustand, 'offen') AS zustand
	FROM job j LEFT JOIN versand v ON v.job_id = j.id AND v.zustand = 'verschickt' AND v.modus = 'ein'
		LEFT JOIN nachweis n ON n.job_id = j.id
	WHERE COALESCE(v.verschickt_am, n.von_hand_am) IS NOT NULL)`

// VersandZaehlen zählt die wirklich verschickten Bewerbungen von (einschliesslich) bis (ausschliesslich) und wie viele davon im Job-Room stehen.
func (s *Store) VersandZaehlen(ctx context.Context, von, bis time.Time) (verschickt, uebertragen int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE zustand = 'uebertragen') FROM `+verschickte+` WHERE am >= ? AND am < ?`,
		zeitText(von), zeitText(bis)).Scan(&verschickt, &uebertragen)
	return verschickt, uebertragen, err
}

// NachweisListe liefert die wirklich verschickten Bewerbungen des Zeitraums, die ältesten zuerst.
func (s *Store) NachweisListe(ctx context.Context, von, bis time.Time) ([]model.NachweisZeile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.titel, j.firma, j.ort, j.kontakt, j.status, j.pensum_min, j.pensum_max, x.am, x.von_hand,
			COALESCE(n.weg, ''), COALESCE(x.art, ''), COALESCE(x.empfaenger, ''), x.zustand, COALESCE(n.grund, ''), n.uebertragen_am,
			n.strasse, n.plz_ort, n.kontaktperson, n.email, n.link, n.telefon, n.zuweisung_rav, n.pensum, n.absagegrund
		FROM `+verschickte+` x JOIN job j ON j.id = x.job_id LEFT JOIN nachweis n ON n.job_id = j.id
		WHERE x.am >= ? AND x.am < ? ORDER BY x.am, j.id`, zeitText(von), zeitText(bis))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.NachweisZeile
	for rows.Next() {
		var z model.NachweisZeile
		var am string
		var uebertragen sql.NullString
		a := &z.Angaben
		if err := rows.Scan(&z.JobID, &z.Titel, &z.Firma, &z.Ort, &z.Kontakt, &z.Status, &z.PensumMin, &z.PensumMax, &am, &z.VonHand,
			&z.Form, &z.Weg.Art, &z.Weg.Adresse, &z.Zustand, &z.Grund, &uebertragen,
			&a.Strasse, &a.PlzOrt, &a.Kontaktperson, &a.Email, &a.Link, &a.Telefon, &a.ZuweisungRAV, &a.Pensum, &a.Absagegrund); err != nil {
			return nil, err
		}
		z.Am = zeitLesen(am)
		z.UebertragenAm = zeitZeiger(uebertragen)
		out = append(out, z)
	}
	return out, rows.Err()
}

// NachweisUngezaehlte sind Stellen, die im Zeitraum auf «beworben» kamen, aber nicht belegt verschickt sind.
func (s *Store) NachweisUngezaehlte(ctx context.Context, von, bis time.Time) ([]model.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, titel, firma, beworben_am FROM job
		WHERE beworben_am >= ? AND beworben_am < ? AND status IN ('beworben', 'antwort', 'gespraech', 'zusage', 'absage')
			AND id NOT IN (SELECT job_id FROM `+verschickte+`)
		ORDER BY beworben_am, id`, zeitText(von), zeitText(bis))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Job
	for rows.Next() {
		var j model.Job
		var am string
		if err := rows.Scan(&j.ID, &j.Titel, &j.Firma, &am); err != nil {
			return nil, err
		}
		t := zeitLesen(am)
		j.BeworbenAm = &t
		out = append(out, j)
	}
	return out, rows.Err()
}

// VonHandVerschickt sagt, ob der Nutzer die Bewerbung als selbst verschickt eingetragen hat.
func (s *Store) VonHandVerschickt(ctx context.Context, jobID int64) (ja bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM nachweis WHERE job_id = ? AND von_hand_am IS NOT NULL)`, jobID).Scan(&ja)
	return ja, err
}

func jobDa(ctx context.Context, tx *sql.Tx, id int64) (status model.Status, err error) {
	err = tx.QueryRowContext(ctx, `SELECT status FROM job WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNichtGefunden
	}
	return status, err
}

// NachweisVonHand hält fest, dass der Nutzer die Bewerbung selbst verschickt hat, und stellt die Stelle auf «beworben».
// am nil nimmt die Angabe zurück; der Status der Stelle bleibt. Verschickt Stellwerk sie gerade oder schon: ErrVersandLaeuft.
func (s *Store) NachweisVonHand(ctx context.Context, jobID int64, am *time.Time, form, notiz string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	status, err := jobDa(ctx, tx, jobID)
	if err != nil {
		return err
	}
	var laeuft int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM versand WHERE job_id = ? AND zustand IN ('geplant', 'laeuft', 'verschickt', 'unklar')`, jobID).Scan(&laeuft); err != nil {
		return err
	}
	if laeuft > 0 && am != nil {
		return ErrVersandLaeuft
	}
	if am == nil { // zurückgenommen: das eingetragene Datum ist nicht mehr belegt, es gilt wieder der Statuswechsel
		if _, err := tx.ExecContext(ctx, `UPDATE job SET beworben_am = (SELECT MAX(zeit) FROM status_verlauf WHERE job_id = ?1 AND nach = ?2)
			WHERE id = ?1 AND EXISTS (SELECT 1 FROM nachweis WHERE job_id = ?1 AND von_hand_am IS NOT NULL)
				AND EXISTS (SELECT 1 FROM status_verlauf WHERE job_id = ?1 AND nach = ?2)`, jobID, model.StatusBeworben); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO nachweis (job_id, von_hand_am, weg, geaendert) VALUES (?1, ?2, ?3, ?4)
		ON CONFLICT (job_id) DO UPDATE SET von_hand_am = ?2, weg = ?3, geaendert = ?4,
			zustand = CASE WHEN ?2 IS NULL THEN 'offen' ELSE nachweis.zustand END, grund = CASE WHEN ?2 IS NULL THEN '' ELSE nachweis.grund END
			WHERE nachweis.zustand != 'uebertragen'`,
		jobID, nullZeit(am), form, zeitText(s.jetzt()))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrNachweisUebertragen, err)
	}
	if am != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE job SET beworben_am = ? WHERE id = ?`, zeitText(*am), jobID); err != nil {
			return err
		}
		if status == model.StatusGefunden || status == model.StatusDossierBereit || status == model.StatusPasstNicht {
			if err := statusWechseln(ctx, tx, jobID, model.StatusBeworben, zeitText(s.jetzt()), notiz); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// NachweisErgaenzen speichert die Angaben, die nur der Nutzer kennt. nil lässt eine Angabe, wie sie ist.
func (s *Store) NachweisErgaenzen(ctx context.Context, jobID int64, a model.NachweisAngaben) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := jobDa(ctx, tx, jobID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO nachweis (job_id, strasse, plz_ort, kontaktperson, email, link, telefon, zuweisung_rav, pensum, absagegrund, geaendert)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11)
		ON CONFLICT (job_id) DO UPDATE SET strasse = COALESCE(?2, strasse), plz_ort = COALESCE(?3, plz_ort), kontaktperson = COALESCE(?4, kontaktperson),
			email = COALESCE(?5, email), link = COALESCE(?6, link), telefon = COALESCE(?7, telefon), zuweisung_rav = COALESCE(?8, zuweisung_rav),
			pensum = COALESCE(?9, pensum), absagegrund = COALESCE(?10, absagegrund), geaendert = ?11`,
		jobID, a.Strasse, a.PlzOrt, a.Kontaktperson, a.Email, a.Link, a.Telefon, a.ZuweisungRAV, a.Pensum, a.Absagegrund, zeitText(s.jetzt())); err != nil {
		return err
	}
	return tx.Commit()
}

// NachweisZustand hält fest, ob die Bewerbung im Job-Room steht. Wer sie zweimal abhakt, ändert den ersten Zeitpunkt nicht.
func (s *Store) NachweisZustand(ctx context.Context, jobID int64, zustand, grund string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := jobDa(ctx, tx, jobID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO nachweis (job_id, zustand, grund, uebertragen_am, geaendert)
		SELECT ?1, ?2, ?3, CASE WHEN ?2 = 'uebertragen' THEN ?4 END, ?4 WHERE EXISTS (SELECT 1 FROM `+verschickte+` WHERE job_id = ?1)
		ON CONFLICT (job_id) DO UPDATE SET zustand = ?2, grund = ?3, geaendert = ?4,
			uebertragen_am = CASE WHEN ?2 = 'uebertragen' THEN COALESCE(nachweis.uebertragen_am, ?4) END`,
		jobID, zustand, grund, zeitText(s.jetzt()))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrNichtVerschickt, err)
	}
	return tx.Commit()
}
