package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// bewertungLaeufeBehalten ist die Zahl der Läufe, die in bewertung_lauf bleiben.
const bewertungLaeufeBehalten = 50

// Bewertet wird, was der Vorfilter durchgelassen hat («ok» und «vorbehalt») und noch keinen Match hat.
// «aus» nie. Die Reihenfolge («ok» zuerst) steckt in okZuerst.
const zuBewerten = `vorfilter IN ('ok', 'vorbehalt') AND match IS NULL AND abgelaufen = 0 AND status = 'gefunden'`

// okZuerst sortiert Stellen mit Vorfilter «ok» vor «vorbehalt»; innerhalb der Gruppe gilt die weitere Ordnung.
const okZuerst = `(vorfilter = 'ok') DESC`

// extern sind Bewertungen, die nicht vom lokalen Modell stammen (API, MCP, Import). Leer heisst: aus der Zeit, bevor
// Stellwerk die Herkunft festhielt; damals gab es das Modell noch nicht. Diese überschreibt es nur auf Befehl.
const extern = `(bewertung_hash IS NULL AND bewertet_von IN ('', 'extern'))`

// ohneText: nur Leerraum (Leerzeichen, Tabulator, Zeilenumbruch) zählt als leer.
const ohneText = `TRIM(text, ' ' || char(9, 10, 13)) = ''`

// BewertungOffen liefert bis zu limit Stellen mit Text, die noch einen Match brauchen: zuerst alle mit
// Vorfilter «ok», danach «vorbehalt», je neueste zuerst. limit < 0: alle.
func (s *Store) BewertungOffen(ctx context.Context, limit int) ([]model.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobSpalten+` FROM job WHERE `+zuBewerten+` AND NOT `+ohneText+`
		ORDER BY `+okZuerst+`, erstmals_gesehen DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// BewertungZaehlen sagt, wie viele Stellen auf eine Bewertung warten (offen) und
// wie vielen der Inserat-Text fehlt (keinText).
func (s *Store) BewertungZaehlen(ctx context.Context) (offen, keinText int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN `+ohneText+` THEN 0 ELSE 1 END), 0),
		COALESCE(SUM(CASE WHEN `+ohneText+` THEN 1 ELSE 0 END), 0)
		FROM job WHERE `+zuBewerten).Scan(&offen, &keinText)
	return offen, keinText, err
}

// TextFehltMarkieren schreibt bei Stellen ohne Inserat-Text den Hinweis ins Feld «fehlt»
// (einmal, einen Match gibt es nicht). Ist der Text inzwischen da, verschwindet der Hinweis,
// damit die Stelle normal bewertet wird. Gibt die Zahl neu markierter Stellen zurück.
func (s *Store) TextFehltMarkieren(ctx context.Context) (int, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET fehlt = '' WHERE `+zuBewerten+` AND fehlt = ? AND NOT `+ohneText,
		model.HinweisTextFehlt); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET fehlt = ? WHERE `+zuBewerten+` AND fehlt = '' AND `+ohneText,
		model.HinweisTextFehlt)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Fingerabdruck hält fest, woraus eine Bewertung entstand: je ein Hash für Suchprofil, Fähigkeiten,
// Bewertungs-Prompt, Inserat und Pensum-Prüfung, dazu der Hash über alle fünf. Leer (Gesamt == "") heisst: ohne
// Fingerabdruck bewertet. Berechnet wird er im Paket bewertung, der Store legt ihn nur ab.
type Fingerabdruck struct {
	Gesamt       string `json:"-"`
	Profil       string `json:"profil"`
	Faehigkeiten string `json:"faehigkeiten"`
	Prompt       string `json:"prompt"`
	Inserat      string `json:"inserat"`
	Pensum       string `json:"pensum"`
}

// spalten gibt den Fingerabdruck für die Datenbank zurück: Gesamt-Hash und Teile als JSON, beides NULL ohne Fingerabdruck.
func (f Fingerabdruck) spalten() (hash, teile any) {
	if f.Gesamt == "" {
		return nil, nil
	}
	b, _ := json.Marshal(f)
	return f.Gesamt, string(b)
}

// BewertungErgebnis ist eine gültige Antwort des lokalen Modells samt Fingerabdruck.
type BewertungErgebnis struct {
	Match         int
	Passt, Fehlt  string
	Modell        string
	Fingerabdruck Fingerabdruck
}

func (e BewertungErgebnis) pruefen() error {
	if e.Match < 0 || e.Match > 100 {
		return errors.New("match muss zwischen 0 und 100 liegen")
	}
	return nil
}

// NeuKandidat ist eine Stelle, die schon einen Match hat und neu bewertet werden könnte.
type NeuKandidat struct {
	Job        model.Job
	Alt        Fingerabdruck // leer, wenn die Bewertung keinen hat
	Vorgemerkt bool          // neu_bewerten: ein besserer Text hat den bewerteten ersetzt
}

// zeileMitFingerabdruck hängt die zwei Spalten des Fingerabdrucks an das Lesen einer Stelle an.
type zeileMitFingerabdruck struct {
	s           scanner
	hash, teile sql.NullString
	vorgemerkt  int
}

func (z *zeileMitFingerabdruck) Scan(dest ...any) error {
	return z.s.Scan(append(dest, &z.hash, &z.teile, &z.vorgemerkt)...)
}

// BewertungNeuKandidaten liefert Stellen mit Match, die neu bewertet werden dürfen: Status «gefunden» oder
// «dossier_bereit», Vorfilter «ok» oder «vorbehalt», nicht abgelaufen, mit Text. Ab «beworben» bleibt der Match stehen.
// Bewertungen des Modells ohne Fingerabdruck kommen nur mit alteNeu, vorgemerkte (neu_bewerten) immer. Von aussen
// gesetzte kommen nur mit externNeu, auch wenn sie vorgemerkt sind. «ok» vor «vorbehalt», dann älteste Bewertung zuerst. Ob sich die Eingaben
// geändert haben, entscheidet brauchtNeu; behalten werden höchstens limit Stellen (limit < 0: alle).
func (s *Store) BewertungNeuKandidaten(ctx context.Context, alteNeu, externNeu bool, limit int, brauchtNeu func(NeuKandidat) bool) ([]NeuKandidat, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobSpalten+`, bewertung_hash, bewertung_teile, neu_bewerten FROM job
		WHERE vorfilter IN ('ok', 'vorbehalt') AND abgelaufen = 0 AND status IN ('gefunden', 'dossier_bereit')
		AND match IS NOT NULL AND NOT `+ohneText+` AND CASE WHEN `+extern+` THEN ? ELSE bewertung_hash IS NOT NULL OR neu_bewerten = 1 OR ? END
		ORDER BY `+okZuerst+`, neu_bewerten DESC, COALESCE(bewertet_am, ''), id`, boolInt(externNeu), boolInt(alteNeu))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NeuKandidat
	for (limit < 0 || len(out) < limit) && rows.Next() {
		z := &zeileMitFingerabdruck{s: rows}
		j, err := scanJob(z)
		if err != nil {
			return nil, err
		}
		k := NeuKandidat{Job: j, Vorgemerkt: z.vorgemerkt == 1}
		if z.hash.Valid {
			k.Alt = Fingerabdruck{Gesamt: z.hash.String}
			// Ein unlesbares JSON lässt die Teile leer: die Stelle gilt als geändert, der Grund fällt allgemein aus.
			_ = json.Unmarshal([]byte(z.teile.String), &k.Alt)
		}
		if brauchtNeu(k) {
			out = append(out, k)
		}
	}
	return out, rows.Err()
}

// BewertungSetzen trägt das Ergebnis des lokalen Modells für eine Stelle ohne Match ein. Auch bei einem
// Wettlauf mit einer Bewertung von Hand schreibt nur, wer als Erster kommt.
// gesetzt ist false, wenn die Stelle schon einen Match hatte.
func (s *Store) BewertungSetzen(ctx context.Context, id int64, e BewertungErgebnis) (gesetzt bool, err error) {
	if err := e.pruefen(); err != nil {
		return false, err
	}
	hash, teile := e.Fingerabdruck.spalten()
	res, err := s.db.ExecContext(ctx, `UPDATE job SET match = ?, passt = ?, fehlt = ?, bewertet_von = ?, bewertet_am = ?,
		bewertung_hash = ?, bewertung_teile = ?, neu_bewerten = 0 WHERE id = ? AND match IS NULL`,
		e.Match, e.Passt, e.Fehlt, e.Modell, zeitText(s.jetzt()), hash, teile, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BewertungErsetzen ersetzt eine vorhandene Bewertung durch eine neue gültige: alle Felder und der
// Verlaufseintrag «Match 65 → 78, Grund» in einer Transaktion. Hat sich seit dem Auswählen etwas
// geändert (Status ab «beworben», Hash, Zeitpunkt oder Match, etwa durch eine Bewertung von Hand),
// schreibt nichts und gesetzt ist false. match_bei_bewerbung bleibt unberührt.
func (s *Store) BewertungErsetzen(ctx context.Context, alt NeuKandidat, e BewertungErgebnis, grund string) (gesetzt bool, err error) {
	if err := e.pruefen(); err != nil {
		return false, err
	}
	if alt.Job.Match == nil {
		return false, errors.New("Stelle hat keinen Match, BewertungSetzen nehmen")
	}
	altHash, _ := alt.Alt.spalten()
	hash, teile := e.Fingerabdruck.spalten()
	jetzt := zeitText(s.jetzt())

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE job SET match = ?, passt = ?, fehlt = ?, bewertet_von = ?, bewertet_am = ?,
		bewertung_hash = ?, bewertung_teile = ?, neu_bewerten = 0
		WHERE id = ? AND status IN ('gefunden', 'dossier_bereit') AND match IS ? AND bewertung_hash IS ? AND bewertet_am IS ?`,
		e.Match, e.Passt, e.Fehlt, e.Modell, jetzt, hash, teile,
		alt.Job.ID, *alt.Job.Match, altHash, nullZeit(alt.Job.BewertetAm))
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	// Kein Statuswechsel: von und nach sind gleich. Die Statistik zählt nur Einträge mit Ziel «beworben»
	// und später, die Neubewertung betrifft nur Stellen davor.
	notiz := fmt.Sprintf("Match %d → %d, %s", *alt.Job.Match, e.Match, grund)
	if _, err := tx.ExecContext(ctx, `INSERT INTO status_verlauf (job_id, von, nach, zeit, notiz)
		SELECT id, status, status, ?, ? FROM job WHERE id = ?`, jetzt, notiz, alt.Job.ID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// BewertungLaufSpeichern hält einen Durchlauf fest und behält nur die letzten 50.
func (s *Store) BewertungLaufSpeichern(ctx context.Context, l model.BewertungLauf) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bewertung_lauf (start, ende, modell, geprueft, bewertet, fehler)
		VALUES (?, ?, ?, ?, ?, ?)`, zeitText(l.Start), nullZeit(l.Ende), l.Modell, l.Geprueft, l.Bewertet, l.Fehler); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM bewertung_lauf
		WHERE id NOT IN (SELECT id FROM bewertung_lauf ORDER BY id DESC LIMIT %d)`, bewertungLaeufeBehalten))
	return err
}

// BewertungLetzterLauf liefert den jüngsten Durchlauf, nil wenn es noch keinen gab.
func (s *Store) BewertungLetzterLauf(ctx context.Context) (*model.BewertungLauf, error) {
	var (
		l     model.BewertungLauf
		start string
		ende  sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `SELECT start, ende, modell, geprueft, bewertet, fehler
		FROM bewertung_lauf ORDER BY id DESC LIMIT 1`).Scan(&start, &ende, &l.Modell, &l.Geprueft, &l.Bewertet, &l.Fehler)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l.Start, l.Ende = zeitLesen(start), zeitZeiger(ende)
	return &l, nil
}
