package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// ErrVersandLaeuft: der Versand ist schon geplant, unterwegs, verschickt oder unklar, oder sein Zustand hat sich inzwischen geändert.
var ErrVersandLaeuft = errors.New("Versand lässt sich in diesem Zustand nicht ändern")

// nichtVonHand: der Nutzer hat die Bewerbung nicht als selbst verschickt eingetragen. Sonst ginge sie ein zweites Mal raus.
const nichtVonHand = `NOT EXISTS (SELECT 1 FROM nachweis n WHERE n.job_id = versand.job_id AND n.von_hand_am IS NOT NULL)`

const versandSpalten = `id, job_id, zustand, grund, empfaenger, betreff, text, dossier_version, beilagen, datei_name, datei_pfad,
	datei_groesse, datei_hash, quelle_hash, pruefsumme, art, formular, modus, zeitpunkt, message_id, begonnen, verschickt_am, test_am`

func scanVersand(s scanner) (model.Versand, error) {
	var v model.Versand
	var beilagen string
	var zeitpunkt, begonnen, verschickt, test sql.NullString
	if err := s.Scan(&v.ID, &v.JobID, &v.Zustand, &v.Grund, &v.Empfaenger, &v.Betreff, &v.Text, &v.DossierVersion, &beilagen, &v.DateiName,
		&v.DateiPfad, &v.DateiGroesse, &v.DateiHash, &v.QuelleHash, &v.Pruefsumme, &v.Art, &v.Formular, &v.Modus, &zeitpunkt, &v.MessageID, &begonnen, &verschickt, &test); err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(beilagen), &v.Beilagen); err != nil {
		return v, err
	}
	for _, z := range []struct {
		aus  sql.NullString
		nach **time.Time
	}{{zeitpunkt, &v.Zeitpunkt}, {begonnen, &v.Begonnen}, {verschickt, &v.VerschicktAm}, {test, &v.TestAm}} {
		if z.aus.Valid {
			t := zeitLesen(z.aus.String)
			*z.nach = &t
		}
	}
	return v, nil
}

// VersandLesen liefert den Versand einer Stelle, nil ohne.
func (s *Store) VersandLesen(ctx context.Context, jobID int64) (*model.Versand, error) {
	v, err := scanVersand(s.db.QueryRowContext(ctx, `SELECT `+versandSpalten+` FROM versand WHERE job_id = ?`, jobID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &v, err
}

// VersandListe liefert alle Versände mit einem der Zustände, die ältesten zuerst; ohne Angabe alle.
func (s *Store) VersandListe(ctx context.Context, zustaende ...string) ([]model.Versand, error) {
	filter, _ := json.Marshal(zustaende)
	rows, err := s.db.QueryContext(ctx, `SELECT `+versandSpalten+` FROM versand
		WHERE ?1 = 0 OR zustand IN (SELECT value FROM json_each(?2)) ORDER BY zeitpunkt, id`, len(zustaende), string(filter))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Versand
	for rows.Next() {
		v, err := scanVersand(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// VersandGeprueft speichert, was der Nutzer geprüft hat, und bestätigt damit den Empfänger. Frühere Freigaben
// gelten nicht mehr. Ist die Bewerbung geplant, unterwegs, verschickt, unklar oder von Hand verschickt, ändert sich nichts (ErrVersandLaeuft).
func (s *Store) VersandGeprueft(ctx context.Context, v model.Versand, weg model.Bewerbungsweg) error {
	if err := wegPruefen(weg); err != nil {
		return err
	}
	beilagen, err := json.Marshal(append([]string{}, v.Beilagen...))
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO versand (job_id, zustand, empfaenger, betreff, text, dossier_version, beilagen, datei_name,
			datei_pfad, datei_groesse, datei_hash, quelle_hash, pruefsumme, geaendert, art, formular)
		SELECT ?1, 'bereit', ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15
			WHERE EXISTS (SELECT 1 FROM job WHERE id = ?1 AND status IN ('gefunden', 'dossier_bereit'))
				AND NOT EXISTS (SELECT 1 FROM nachweis WHERE job_id = ?1 AND von_hand_am IS NOT NULL)
		ON CONFLICT (job_id) DO UPDATE SET zustand = 'bereit', grund = '', empfaenger = ?2, betreff = ?3, text = ?4, dossier_version = ?5,
			beilagen = ?6, datei_name = ?7, datei_pfad = ?8, datei_groesse = ?9, datei_hash = ?10, quelle_hash = ?11, pruefsumme = ?12,
			modus = '', zeitpunkt = NULL, message_id = '', begonnen = NULL, geaendert = ?13, art = ?14, formular = ?15
			WHERE versand.zustand IN ('entwurf', 'bereit', 'von_hand', 'fehlgeschlagen', 'verpasst')`,
		v.JobID, v.Empfaenger, v.Betreff, v.Text, v.DossierVersion, string(beilagen), v.DateiName, v.DateiPfad, v.DateiGroesse,
		v.DateiHash, v.QuelleHash, v.Pruefsumme, zeitText(s.jetzt()), cmp.Or(v.Art, model.WegMail), v.Formular)
	if err := genauEine(res, err); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET weg_art = ?, weg_adresse = ?, weg_fundstelle = ?, weg_aus_inserat = ?, weg_fest = 1 WHERE id = ?`,
		weg.Art, weg.Adresse, weg.Fundstelle, boolInt(weg.AusInserat), v.JobID); err != nil {
		return err
	}
	return tx.Commit()
}

// VersandFreigeben plant die geprüfte Bewerbung. Es gilt nur, wenn pruefsumme noch die gespeicherte ist.
// Eine schon geplante bekommt so eine neue Zeit.
func (s *Store) VersandFreigeben(ctx context.Context, jobID int64, pruefsumme, modus string, zeitpunkt time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE versand SET zustand = 'geplant', grund = '', modus = ?, zeitpunkt = ?, message_id = '', begonnen = NULL, geaendert = ?
		WHERE job_id = ? AND pruefsumme = ? AND zustand IN ('bereit', 'geplant', 'fehlgeschlagen', 'verpasst') AND `+nichtVonHand+`
			AND EXISTS (SELECT 1 FROM job WHERE id = versand.job_id AND status IN ('gefunden', 'dossier_bereit'))`,
		modus, zeitText(zeitpunkt), zeitText(s.jetzt()), jobID, pruefsumme)
	return genauEine(res, err)
}

// VersandBeginnen ist die Sperre gegen doppeltes Senden: nur wer v von «geplant» auf «wird verschickt» bringt, darf
// senden, und nur solange das Dossier noch das geprüfte und freigegebene ist. Die Message-ID steht danach fest in der Datenbank, bevor die Mail rausgeht.
func (s *Store) VersandBeginnen(ctx context.Context, v model.Versand, messageID string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE versand SET zustand = 'laeuft', message_id = ?1, begonnen = ?2, geaendert = ?2
		WHERE id = ?3 AND zustand = 'geplant' AND pruefsumme = ?4 AND zeitpunkt = ?5 AND `+nichtVonHand+`
			AND EXISTS (SELECT 1 FROM job WHERE id = versand.job_id AND status IN ('gefunden', 'dossier_bereit'))
			AND EXISTS (SELECT 1 FROM dossier d WHERE d.job_id = versand.job_id AND d.version = versand.dossier_version
				AND d.version = (SELECT MAX(version) FROM dossier WHERE job_id = d.job_id) AND NOT `+dossierNichtFrei+`)`,
		messageID, zeitText(s.jetzt()), v.ID, v.Pruefsumme, zeitText(*v.Zeitpunkt))
	return genauEine(res, err)
}

// VersandZustand wechselt von einem der Zustände in von nach zustand. Ist die Zeile inzwischen woanders: ErrVersandLaeuft.
func (s *Store) VersandZustand(ctx context.Context, id int64, von []string, zustand, grund string) error {
	filter, _ := json.Marshal(von)
	res, err := s.db.ExecContext(ctx, `UPDATE versand SET zustand = ?1, grund = ?2, geaendert = ?3,
			zeitpunkt = CASE WHEN ?1 IN ('bereit', 'entwurf') THEN NULL ELSE zeitpunkt END
		WHERE id = ?4 AND zustand IN (SELECT value FROM json_each(?5))`, zustand, grund, zeitText(s.jetzt()), id, string(filter))
	return genauEine(res, err)
}

// VersandGetestet: die Mail ging nur an die eigene Adresse, die Bewerbung ist wieder bereit zur Freigabe.
func (s *Store) VersandGetestet(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE versand SET zustand = 'bereit', grund = '', zeitpunkt = NULL, test_am = ?1, geaendert = ?1
		WHERE id = ?2 AND zustand = 'laeuft' AND modus = 'test'`, zeitText(s.jetzt()), id)
	return genauEine(res, err)
}

// VersandVerschickt hält den Versand fest und stellt die Stelle im selben Schritt auf «beworben», mit der echten Sendezeit.
func (s *Store) VersandVerschickt(ctx context.Context, v model.Versand, am time.Time, notiz string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE versand SET zustand = 'verschickt', grund = '', verschickt_am = ?1, geaendert = ?2
		WHERE id = ?3 AND zustand IN ('laeuft', 'unklar') AND modus = 'ein'`, zeitText(am), zeitText(s.jetzt()), v.ID)
	if err := genauEine(res, err); err != nil {
		return err
	}
	var status model.Status
	if err := tx.QueryRowContext(ctx, `SELECT status FROM job WHERE id = ?`, v.JobID).Scan(&status); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET beworben_am = ? WHERE id = ?`, zeitText(am), v.JobID); err != nil {
		return err
	}
	// War sie während des Sendens schon weiter (Antwort, Absage), bleibt ihr Status.
	if status == model.StatusGefunden || status == model.StatusDossierBereit || status == model.StatusPasstNicht {
		if err := statusWechseln(ctx, tx, v.JobID, model.StatusBeworben, zeitText(am), notiz); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BewerbungswegFest sagt, ob der Nutzer den Weg gesetzt oder bestätigt hat.
func (s *Store) BewerbungswegFest(ctx context.Context, jobID int64) (fest bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT weg_fest FROM job WHERE id = ?`, jobID).Scan(&fest)
	return fest, err
}

// dossierNichtFrei: die Version d stammt aus der eigenen Vorlage und ihr Anschreiben ist nicht (mehr) freigegeben.
const dossierNichtFrei = `(COALESCE(d.docx_pfad, '') LIKE '%.pdf' AND NOT EXISTS (SELECT 1 FROM anschreiben a
	WHERE a.job_id = d.job_id AND a.zustand = 'freigegeben' AND a.dossier_version = d.version))`

// VersandAngabe ist, was der Stand einer noch nicht geprüften Bewerbung braucht.
type VersandAngabe struct {
	Weg     model.Bewerbungsweg
	Fest    bool
	Version int  // neueste Version des Dossiers, 0 = keines
	Erzeugt bool // zu ihr gibt es Dateien
	// NichtFrei: sie stammt aus der eigenen Vorlage und das Anschreiben ist nicht (mehr) freigegeben.
	NichtFrei bool
}

// VersandAngaben liefert Weg und Dossier-Stand der Stellen in einer Abfrage.
func (s *Store) VersandAngaben(ctx context.Context, jobIDs []int64) (map[int64]VersandAngabe, error) {
	ids, _ := json.Marshal(append([]int64{}, jobIDs...))
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.weg_art, j.weg_adresse, j.weg_fundstelle, j.weg_aus_inserat, j.weg_fest,
			COALESCE(d.version, 0), COALESCE(d.docx_pfad, '') != '',
			`+dossierNichtFrei+`
		FROM job j LEFT JOIN dossier d ON d.job_id = j.id AND d.version = (SELECT MAX(version) FROM dossier WHERE job_id = j.id)
		WHERE j.id IN (SELECT value FROM json_each(?))`, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]VersandAngabe{}
	for rows.Next() {
		var id int64
		var a VersandAngabe
		if err := rows.Scan(&id, &a.Weg.Art, &a.Weg.Adresse, &a.Weg.Fundstelle, &a.Weg.AusInserat, &a.Fest, &a.Version, &a.Erzeugt, &a.NichtFrei); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

func genauEine(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrVersandLaeuft, err)
	}
	return nil
}
