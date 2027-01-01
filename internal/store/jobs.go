package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const jobSpalten = `id, titel, firma, ist_vermittler, ort, pensum_min, pensum_max, text, kontakt,
	bewerbungsweg, erstmals_gesehen, zuletzt_gesehen, abgelaufen, vorfilter, vorfilter_grund,
	match, passt, fehlt, bewertet_von, bewertet_am, status, notizen, beworben_am, antwort_am, gespraech_am, gespraech_ort, text_rang, text_versuch`

func scanJob(s scanner) (model.Job, error) {
	var (
		j                            model.Job
		vermittler, abgelaufen       int
		erstmals, zuletzt            string
		match                        sql.NullInt64
		status                       string
		beworben, antwort, gespraech sql.NullString
		bewertetAm, textVersuch      sql.NullString
	)
	err := s.Scan(&j.ID, &j.Titel, &j.Firma, &vermittler, &j.Ort, &j.PensumMin, &j.PensumMax, &j.Text,
		&j.Kontakt, &j.Bewerbungsweg, &erstmals, &zuletzt, &abgelaufen, &j.Vorfilter, &j.VorfilterGrund,
		&match, &j.Passt, &j.Fehlt, &j.BewertetVon, &bewertetAm, &status, &j.Notizen, &beworben, &antwort, &gespraech, &j.GespraechOrt, &j.TextRang, &textVersuch)
	if err != nil {
		return j, err
	}
	j.IstVermittler = vermittler == 1
	j.Abgelaufen = abgelaufen == 1
	j.ErstmalsGesehen = zeitLesen(erstmals)
	j.ZuletztGesehen = zeitLesen(zuletzt)
	j.Status = model.Status(status)
	j.TextSuche = textSuche(j, textVersuch.Valid)
	if match.Valid {
		m := int(match.Int64)
		j.Match = &m
	}
	j.BewertetAm = zeitZeiger(bewertetAm)
	j.BeworbenAm = zeitZeiger(beworben)
	j.AntwortAm = zeitZeiger(antwort)
	j.GespraechAm = zeitZeiger(gespraech)
	return j, nil
}

// StelleSpeichern legt eine Stelle an oder ergänzt sie. Dieselbe Stelle aus
// einer zweiten Quelle wird kein zweiter Eintrag, sondern ein weiterer Fundort.
// Als dieselbe gilt sie bei gleichem Schlüssel, gleicher Fund-Adresse oder gleicher
// Firma mit ähnlichem Titel (siehe bekannteStelle).
// neu ist true, wenn die Stelle bisher unbekannt war.
func (s *Store) StelleSpeichern(ctx context.Context, n model.NeueStelle) (job model.Job, neu bool, err error) {
	if strings.TrimSpace(n.Titel) == "" {
		return job, false, errors.New("Titel fehlt")
	}
	// Persönliche und pro Mail wechselnde Parameter kommen nie in die Datenbank.
	n.URL = model.AdresseBereinigen(n.URL)
	key := model.DedupeKey(n.Firma, n.Titel, n.Ort)
	jetzt := zeitText(s.jetzt())

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return job, false, err
	}
	defer tx.Rollback()

	id, bekannt, err := bekannteStelle(ctx, tx, n, key)
	if err != nil {
		return job, false, err
	}
	switch {
	case !bekannt:
		neu = true
		res, err := tx.ExecContext(ctx, `INSERT INTO job (dedupe_key, firma_key, titel, firma, ist_vermittler, ort,
			pensum_min, pensum_max, text, text_rang, kontakt, bewerbungsweg, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			key, model.FirmaKey(n.Firma, n.Ort), n.Titel, n.Firma, boolInt(n.IstVermittler), n.Ort, n.PensumMin, n.PensumMax,
			n.Text, textRang(n), n.Kontakt, n.Bewerbungsweg, jetzt, jetzt)
		if err != nil {
			return job, false, err
		}
		id, _ = res.LastInsertId()
		if _, err := tx.ExecContext(ctx, `INSERT INTO status_verlauf (job_id, von, nach, zeit, notiz)
			VALUES (?, '', ?, ?, 'Stelle gefunden')`, id, model.StatusGefunden, jetzt); err != nil {
			return job, false, err
		}
	default:
		// Bekannte Stelle: zuletzt gesehen nachführen, wieder als offen markieren,
		// leere Felder aus dem neuen Fund auffüllen. Der Text folgt der Rangfolge (model.TextErsetzt).
		if err := textUebernehmen(ctx, tx, id, n.Text, n.TextRang); err != nil {
			return job, false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job SET zuletzt_gesehen = ?, abgelaufen = 0,
			kontakt = CASE WHEN kontakt = '' THEN ? ELSE kontakt END,
			bewerbungsweg = CASE WHEN bewerbungsweg = '' THEN ? ELSE bewerbungsweg END
			WHERE id = ?`, jetzt, n.Kontakt, n.Bewerbungsweg, id); err != nil {
			return job, false, err
		}
	}

	// Ein unbrauchbarer Weg von einer fremden Seite darf die Stelle nicht verhindern.
	if wegPruefen(n.Weg) == nil {
		if err := wegUebernehmen(ctx, tx, id, n.Weg); err != nil {
			return job, false, err
		}
	}

	if n.URL != "" {
		var quelle any
		if n.QuelleID != 0 {
			quelle = n.QuelleID
		}
		urlKey := model.AdresseKey(n.URL)
		// Dieselbe Adresse mit anderem Tracking-Anhang ist kein zweiter Fundort.
		var fundortID int64
		if urlKey != "" {
			err = tx.QueryRowContext(ctx, `SELECT id FROM fundort WHERE job_id = ? AND url_key = ? ORDER BY id LIMIT 1`, id, urlKey).Scan(&fundortID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return job, false, err
			}
		}
		if fundortID != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE fundort SET zuletzt_gesehen = ? WHERE id = ?`, jetzt, fundortID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO fundort (job_id, quelle_id, url, url_key, erstmals_gesehen, zuletzt_gesehen)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (job_id, url) DO UPDATE SET zuletzt_gesehen = excluded.zuletzt_gesehen`,
				id, quelle, n.URL, urlKey, jetzt, jetzt)
		}
		if err != nil {
			return job, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return job, false, err
	}
	job, err = s.Job(ctx, id)
	return job, neu, err
}

// textRang ist der Rang, mit dem der Text einer neuen Stelle gespeichert wird. Ohne Text gilt 1.
func textRang(n model.NeueStelle) int {
	if strings.TrimSpace(n.Text) == "" {
		return model.TextRangZusammenfassung
	}
	return max(n.TextRang, model.TextRangZusammenfassung)
}

// Job liest eine Stelle samt Fundorten.
func (s *Store) Job(ctx context.Context, id int64) (model.Job, error) {
	j, err := scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobSpalten+` FROM job WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNichtGefunden
	}
	if err != nil {
		return j, err
	}
	j.Fundorte, err = s.fundorte(ctx, id)
	return j, err
}

func (s *Store) fundorte(ctx context.Context, jobID int64) ([]model.Fundort, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, job_id, COALESCE(quelle_id, 0), url, erstmals_gesehen, zuletzt_gesehen
		FROM fundort WHERE job_id = ? ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Fundort
	for rows.Next() {
		var f model.Fundort
		var e, z string
		if err := rows.Scan(&f.ID, &f.JobID, &f.QuelleID, &f.URL, &e, &z); err != nil {
			return nil, err
		}
		f.ErstmalsGesehen, f.ZuletztGesehen = zeitLesen(e), zeitLesen(z)
		out = append(out, f)
	}
	return out, rows.Err()
}

// JobFilter wählt Stellen für die Liste. Leere Felder filtern nicht.
type JobFilter struct {
	Status     []model.Status
	Suche      string // Teilwort in Titel, Firma, Ort oder Text
	MinMatch   *int
	Bewertet   *bool  // true: mit Match, false: ohne
	Firma      string // genauer Name
	Vermittler *bool
	PensumAb   int       // das höchste Pensum liegt nicht darunter; unbekanntes bleibt drin
	Vorbehalt  string    // "nur" oder "ohne"
	OhneAus    bool      // ohne Aussortierte
	Seit       time.Time // erst danach gefunden
	Vorfilter  string    // "", "ok", "vorbehalt" oder "aus"
	NurOffen   bool      // nicht abgelaufen
	MitDossier bool      // mindestens ein Dossier-Text abgelegt
	Sortierung string    // "match", "neu" (Standard), "titel"
	Limit      int       // 0 = 200, höchstens 500
	Alle       bool      // ohne Obergrenze (Karte)
	Offset     int
}

// bedingung baut das WHERE; Liste und Zählung benutzen dasselbe.
func (f JobFilter) bedingung() (string, []any) {
	var (
		wo   []string
		args []any
	)
	if f.Bewertet != nil {
		if *f.Bewertet {
			wo = append(wo, "match IS NOT NULL")
		} else {
			wo = append(wo, "match IS NULL")
		}
	}
	if f.Firma != "" {
		wo = append(wo, "firma = ?")
		args = append(args, f.Firma)
	}
	if f.Vermittler != nil {
		wo = append(wo, "ist_vermittler = ?")
		args = append(args, boolInt(*f.Vermittler))
	}
	if f.PensumAb > 0 {
		wo = append(wo, "(pensum_max = 0 OR pensum_max >= ?)")
		args = append(args, f.PensumAb)
	}
	switch f.Vorbehalt {
	case "nur":
		wo = append(wo, "vorfilter = 'vorbehalt'")
	case "ohne":
		wo = append(wo, "vorfilter != 'vorbehalt'")
	}
	if f.OhneAus {
		wo = append(wo, "vorfilter != 'aus'")
	}
	if !f.Seit.IsZero() {
		wo = append(wo, "erstmals_gesehen > ?")
		args = append(args, zeitText(f.Seit))
	}
	if len(f.Status) > 0 {
		platz := make([]string, len(f.Status))
		for i, st := range f.Status {
			platz[i] = "?"
			args = append(args, string(st))
		}
		wo = append(wo, "status IN ("+strings.Join(platz, ",")+")")
	}
	if t := strings.TrimSpace(f.Suche); t != "" {
		like := "%" + likeEscape(t) + "%"
		wo = append(wo, `(titel LIKE ? ESCAPE '\' OR firma LIKE ? ESCAPE '\' OR ort LIKE ? ESCAPE '\' OR text LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	if f.MinMatch != nil {
		wo = append(wo, "match >= ?")
		args = append(args, *f.MinMatch)
	}
	if f.Vorfilter != "" {
		wo = append(wo, "vorfilter = ?")
		args = append(args, f.Vorfilter)
	}
	if f.NurOffen {
		wo = append(wo, "abgelaufen = 0")
	}
	if f.MitDossier {
		wo = append(wo, "EXISTS (SELECT 1 FROM dossier d WHERE d.job_id = job.id)")
	}
	if len(wo) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(wo, " AND "), args
}

// Jobs liefert die Liste ohne Fundorte (die Detailansicht holt sie mit Job).
func (s *Store) Jobs(ctx context.Context, f JobFilter) ([]model.Job, error) {
	wo, args := f.bedingung()
	// Die Sortierung endet immer mit der id: beim Nachladen darf keine Stelle fehlen oder doppelt kommen.
	// Sie kommt aus einer festen Liste, nie direkt vom Client.
	order := "erstmals_gesehen DESC, id DESC"
	switch f.Sortierung {
	case "match":
		order = "match IS NULL, match DESC, (vorfilter = 'vorbehalt'), erstmals_gesehen DESC, id DESC" // bei gleichem Match steht «vorbehalt» hinter «ok»
	case "titel":
		order = "titel COLLATE NOCASE ASC, id DESC"
	}
	q := `SELECT ` + jobSpalten + ` FROM job` + wo
	limit := min(f.Limit, 500)
	if limit <= 0 {
		limit = 200
	}
	if f.Alle {
		limit = -1 // SQLite: ohne Grenze
	}
	q += fmt.Sprintf(" ORDER BY %s LIMIT %d OFFSET %d", order, limit, max(f.Offset, 0))

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// StatusSetzen ändert den Status und schreibt den Verlaufseintrag, beides in
// einer Transaktion. Gleicher Status wie vorher ist kein Fehler und schreibt nichts.
func (s *Store) StatusSetzen(ctx context.Context, id int64, nach model.Status, notiz string) error {
	if !nach.Gueltig() {
		return fmt.Errorf("unbekannter Status %q", nach)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var von string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM job WHERE id = ?`, id).Scan(&von); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNichtGefunden
		}
		return err
	}
	if von == string(nach) {
		return nil
	}
	if err := statusWechseln(ctx, tx, id, nach, zeitText(s.jetzt()), notiz); err != nil {
		return err
	}
	return tx.Commit()
}

// statusWechseln setzt den Status und schreibt den Verlauf, innerhalb einer Transaktion.
func statusWechseln(ctx context.Context, tx *sql.Tx, id int64, nach model.Status, jetzt, notiz string) error {
	var von string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM job WHERE id = ?`, id).Scan(&von); err != nil {
		return err
	}
	// Beim Wechsel auf «beworben» merkt sich die Stelle das Datum, falls noch keines steht.
	if _, err := tx.ExecContext(ctx, `UPDATE job SET status = ?,
		beworben_am = CASE WHEN ? = 'beworben' AND beworben_am IS NULL THEN ? ELSE beworben_am END
		WHERE id = ?`, string(nach), string(nach), jetzt, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO status_verlauf (job_id, von, nach, zeit, notiz) VALUES (?, ?, ?, ?, ?)`,
		id, von, string(nach), jetzt, notiz); err != nil {
		return err
	}
	if nach == model.StatusBeworben {
		return bewerbungFesthalten(ctx, tx, id)
	}
	return nil
}

// JobAenderung enthält nur die Felder, die ein Mensch von Hand ändert.
// nil heisst: nicht ändern.
type JobAenderung struct {
	Notizen       *string
	Kontakt       *string
	Bewerbungsweg *string
	BeworbenAm    *time.Time
	AntwortAm     *time.Time
	GespraechAm   *time.Time
	GespraechOrt  *string
	// Text kommt von aussen (API) und gilt als Zusammenfassung, Rang 1: ein besserer vorhandener Text bleibt.
	Text *string
}

// JobAendern schreibt die gesetzten Felder.
func (s *Store) JobAendern(ctx context.Context, id int64, a JobAenderung) error {
	var (
		sets []string
		args []any
	)
	add := func(spalte string, wert any) {
		sets = append(sets, spalte+" = ?")
		args = append(args, wert)
	}
	if a.Notizen != nil {
		add("notizen", *a.Notizen)
	}
	if a.Kontakt != nil {
		add("kontakt", *a.Kontakt)
	}
	if a.Bewerbungsweg != nil {
		add("bewerbungsweg", *a.Bewerbungsweg)
	}
	if a.BeworbenAm != nil {
		add("beworben_am", zeitText(*a.BeworbenAm))
	}
	if a.AntwortAm != nil {
		add("antwort_am", zeitText(*a.AntwortAm))
	}
	if a.GespraechAm != nil {
		add("gespraech_am", zeitText(*a.GespraechAm))
	}
	if a.GespraechOrt != nil {
		add("gespraech_ort", *a.GespraechOrt)
	}
	if len(sets) == 0 && a.Text == nil {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if a.Text != nil {
		if err := textUebernehmen(ctx, tx, id, *a.Text, model.TextRangZusammenfassung); err != nil {
			return err
		}
	}
	if len(sets) > 0 {
		args = append(args, id)
		res, err := tx.ExecContext(ctx, `UPDATE job SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
		if err := gefunden(res, err); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MatchSetzen trägt die Bewertung ein, die von aussen kommt (über die API, z. B. vom MCP-Server).
// Das lokale Modell überschreibt sie nur auf Befehl (STELLWERK_LLM_ALTE_NEU=alle).
func (s *Store) MatchSetzen(ctx context.Context, id int64, match int, passt, fehlt string) error {
	if match < 0 || match > 100 {
		return errors.New("match muss zwischen 0 und 100 liegen")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET match = ?, passt = ?, fehlt = ?, bewertet_von = 'extern', bewertet_am = ?,
		bewertung_hash = NULL, bewertung_teile = NULL, neu_bewerten = 0 WHERE id = ?`,
		match, passt, fehlt, zeitText(s.jetzt()), id)
	return gefunden(res, err)
}

// GefundeneStellen liefert alle Stellen im Status «gefunden», auch abgelaufene, ohne Obergrenze.
// Für die Neuprüfung des Vorfilters; Stellen, die du schon bearbeitet hast, gehören nicht dazu.
func (s *Store) GefundeneStellen(ctx context.Context) ([]model.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobSpalten+` FROM job WHERE status = ? ORDER BY id`, string(model.StatusGefunden))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// VorfilterSetzen speichert das Ergebnis des Vorfilters samt Grund.
func (s *Store) VorfilterSetzen(ctx context.Context, id int64, ergebnis, grund string) error {
	if ergebnis != model.VorfilterOK && ergebnis != model.VorfilterVorbehalt && ergebnis != model.VorfilterAus {
		return fmt.Errorf("unbekanntes Vorfilter-Ergebnis %q", ergebnis)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET vorfilter = ?, vorfilter_grund = ? WHERE id = ?`, ergebnis, grund, id)
	return gefunden(res, err)
}

// AbgelaufenSetzen markiert ein Inserat als abgelaufen oder wieder offen.
func (s *Store) AbgelaufenSetzen(ctx context.Context, id int64, abgelaufen bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE job SET abgelaufen = ? WHERE id = ?`, boolInt(abgelaufen), id)
	return gefunden(res, err)
}

// Verlauf liefert die Statusgeschichte, älteste zuerst.
func (s *Store) Verlauf(ctx context.Context, jobID int64) ([]model.Verlauf, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, job_id, von, nach, zeit, notiz FROM status_verlauf
		WHERE job_id = ? ORDER BY zeit, id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Verlauf{}
	for rows.Next() {
		var v model.Verlauf
		var z string
		if err := rows.Scan(&v.ID, &v.JobID, &v.Von, &v.Nach, &z, &v.Notiz); err != nil {
			return nil, err
		}
		v.Zeit = zeitLesen(z)
		out = append(out, v)
	}
	return out, rows.Err()
}

// GespraechGehabt nennt die Stellen, bei denen es ein Gespräch gibt oder gab, auch wenn sie inzwischen auf «Absage» stehen.
// Massgebend ist der letzte Schritt weg von «Gespräch»: Führt er nicht zu einem Entscheid, war es ein Rückgängig.
func (s *Store) GespraechGehabt(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM job j
		WHERE j.gespraech_am IS NOT NULL OR j.status = ?
		   OR (SELECT v.nach FROM status_verlauf v WHERE v.job_id = j.id AND v.von = ? AND v.nach <> v.von
		       ORDER BY v.id DESC LIMIT 1) IN (?, ?)`,
		model.StatusGespraech, model.StatusGespraech, model.StatusZusage, model.StatusAbsage)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// gefunden macht aus «0 Zeilen geändert» den Fehler ErrNichtGefunden.
func gefunden(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNichtGefunden
	}
	return nil
}
