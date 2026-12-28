package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// markerDubletten steht in schema_migration, wenn die einmalige Zusammenführung gelaufen ist.
// Sie ist Go statt SQL, weil die Regeln (Rechtsformen, Wortmengen, Adressen bereinigen) in
// model.Merkmale stehen und in SQL ein zweites Mal gepflegt werden müssten.
// Der Marker 008_dubletten_zusammenfuehren gehörte zur ersten Fassung. Seit die Schlüssel Umlaute
// vereinheitlichen (#92) läuft die Zusammenführung unter diesem Marker noch einmal, auch auf
// Datenbanken, die den alten schon tragen.
const markerDubletten = "011_umlaute_zusammenfuehren"

// markerAdressen: einmalig die gespeicherten Fund-Adressen von persönlichen und pro Mail wechselnden
// Parametern befreien (hash, profile-id, uid, mid, reference-date, utm_*), danach die Zusammenführung
// noch einmal, weil gleiche Adressen jetzt gleich sind und der Ort «Zurich»/«Stadt Zürich» als Zürich gilt.
const markerAdressen = "016_adressen_bereinigen"

// rangStatus sagt, wie weit eine Stelle ist. Ab rangBeworben hat der Mensch bewusst gehandelt.
var rangStatus = map[string]int{
	"gefunden": 0, "dossier_bereit": 1, "passt_nicht": 2,
	"beworben": 3, "antwort": 4, "gespraech": 5, "absage": 6, "zusage": 7,
}

const rangBeworben = 3

type dublettenJob struct {
	id     int64
	rang   int
	match  bool
	m      model.Merkmale
	urlKey []string
}

// dublettenZusammenfuehren füllt die Hilfsschlüssel (firma_key, url_key) nach und fasst Stellen
// zusammen, die nach den Regeln aus model.Merkmale dieselbe Stelle sind. Alles in einer
// Transaktion, einmalig. Je Gruppe gewinnt die Stelle nach gewinnt(); die anderen werden auf sie
// umgehängt und gelöscht. Danach stimmen auch die dedupe_key mit der neuen Schreibweise. Es wird nur gegen den
// Gewinner verglichen (keine Ketten), und zwei Stellen, die beide schon beworben sind, bleiben getrennt.
func dublettenZusammenfuehren(ctx context.Context, d *sql.DB) error {
	if err := dublettenSchritt(ctx, d, markerDubletten, false); err != nil {
		return err
	}
	if err := dublettenSchritt(ctx, d, markerAdressen, true); err != nil {
		return err
	}
	return schluesselErneuern(ctx, d)
}

// markerSchluessel: einmalig «pid» aus den gespeicherten Adressen von jobs.ch entfernen und firma_key und
// url_key nach den Regeln von #140 neu berechnen (Inserat-Nummer, Zusätze im Firmennamen). Ohne das gälte
// ein bestehender Eintrag beim nächsten Fund als neu.
const markerSchluessel = "026_schluessel_erneuern"

// schluesselErneuern führt keine Stellen zusammen; das macht nur der Befehl dubletten-zusammenfuehren.
// Dieselbe Adresse zweimal an einer Stelle wird ein Fundort (siehe adressenBereinigen).
func schluesselErneuern(ctx context.Context, d *sql.DB) error {
	var schon int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerSchluessel).Scan(&schon); err != nil {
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
	if err := adressenBereinigen(ctx, tx); err != nil {
		return fmt.Errorf("adressen: %w", err)
	}
	if _, err := dublettenJobsLaden(ctx, tx); err != nil { // schreibt firma_key
		return fmt.Errorf("firmen: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (name) VALUES (?)`, markerSchluessel); err != nil {
		return err
	}
	return tx.Commit()
}

// dublettenSchritt ist ein Durchgang unter einem Marker. Mit adressen werden vorher die
// gespeicherten Adressen bereinigt (siehe markerAdressen).
func dublettenSchritt(ctx context.Context, d *sql.DB, marker string, adressen bool) error {
	var schon int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, marker).Scan(&schon); err != nil {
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

	if adressen {
		if err := adressenBereinigen(ctx, tx); err != nil {
			return fmt.Errorf("adressen: %w", err)
		}
	}
	if err := urlKeysFuellen(ctx, tx); err != nil {
		return fmt.Errorf("dubletten: %w", err)
	}
	vorher, err := zaehlen(ctx, tx)
	if err != nil {
		return err
	}
	jobs, err := dublettenJobsLaden(ctx, tx)
	if err != nil {
		return fmt.Errorf("dubletten: %w", err)
	}
	paare := dublettenPaare(jobs)
	verworfen := 0
	for _, p := range paare {
		n, err := stellenZusammenfuehren(ctx, tx, p[0], p[1])
		if err != nil {
			return fmt.Errorf("dubletten: Stelle %d in %d: %w", p[1], p[0], err)
		}
		verworfen += n
	}
	if err := dedupeKeysNeu(ctx, tx); err != nil {
		return fmt.Errorf("dubletten: %w", err)
	}
	// Nichts darf verloren gehen: Verlauf und Dossiers bleiben vollzählig, Fundorte nur um echte Doppelungen weniger.
	nachher, err := zaehlen(ctx, tx)
	if err != nil {
		return err
	}
	if nachher.job != vorher.job-len(paare) || nachher.verlauf != vorher.verlauf ||
		nachher.dossier != vorher.dossier || nachher.fundort != vorher.fundort-verworfen {
		return fmt.Errorf("dubletten: Zählung stimmt nicht (vorher %+v, nachher %+v, verworfen %d); nichts übernommen", vorher, nachher, verworfen)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (name) VALUES (?)`, marker); err != nil {
		return err
	}
	return tx.Commit()
}

type zaehlung struct{ job, fundort, verlauf, dossier int }

// adressenBereinigen entfernt aus jeder gespeicherten Fund-Adresse die persönlichen und wechselnden
// Parameter und führt url_key nach. Wird dadurch dieselbe Adresse an einer Stelle doppelt, bleibt der
// älteste Fundort (erstmals_gesehen vom ältesten, zuletzt_gesehen vom neuesten).
func adressenBereinigen(ctx context.Context, tx *sql.Tx) error {
	type fundort struct {
		id, job           int64
		url, key          string
		erstmals, zuletzt string
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, job_id, url, url_key, erstmals_gesehen, zuletzt_gesehen FROM fundort ORDER BY id`)
	if err != nil {
		return err
	}
	var alle []fundort
	for rows.Next() {
		var f fundort
		if err := rows.Scan(&f.id, &f.job, &f.url, &f.key, &f.erstmals, &f.zuletzt); err != nil {
			rows.Close()
			return err
		}
		alle = append(alle, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Erst die doppelten weg, dann die übrigen umschreiben: (job_id, url) ist eindeutig.
	behalten := map[[2]any]*fundort{}
	var umschreiben []*fundort
	for i := range alle {
		f := &alle[i]
		neu := model.AdresseBereinigen(f.url)
		k := [2]any{f.job, neu}
		if erster, doppelt := behalten[k]; doppelt {
			if f.erstmals < erster.erstmals {
				erster.erstmals = f.erstmals
			}
			if f.zuletzt > erster.zuletzt {
				erster.zuletzt = f.zuletzt
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM fundort WHERE id = ?`, f.id); err != nil {
				return err
			}
			continue
		}
		f.url = neu
		behalten[k] = f
		umschreiben = append(umschreiben, f)
	}
	for _, f := range umschreiben {
		if _, err := tx.ExecContext(ctx, `UPDATE fundort SET url = ?, url_key = ?, erstmals_gesehen = ?, zuletzt_gesehen = ? WHERE id = ?`,
			f.url, model.AdresseKey(f.url), f.erstmals, f.zuletzt, f.id); err != nil {
			return err
		}
	}
	return nil
}

func zaehlen(ctx context.Context, tx *sql.Tx) (z zaehlung, err error) {
	err = tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM job), (SELECT COUNT(*) FROM fundort),
		(SELECT COUNT(*) FROM status_verlauf), (SELECT COUNT(*) FROM dossier)`).Scan(&z.job, &z.fundort, &z.verlauf, &z.dossier)
	return z, err
}

func urlKeysFuellen(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, url FROM fundort WHERE url_key = ''`)
	if err != nil {
		return err
	}
	keys := map[int64]string{}
	for rows.Next() {
		var id int64
		var u string
		if err := rows.Scan(&id, &u); err != nil {
			rows.Close()
			return err
		}
		if k := model.AdresseKey(u); k != "" {
			keys[id] = k
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for id, k := range keys {
		if _, err := tx.ExecContext(ctx, `UPDATE fundort SET url_key = ? WHERE id = ?`, k, id); err != nil {
			return err
		}
	}
	return nil
}

// rangPasstNicht: ab hier hat der Mensch entschieden. Eine solche Stelle gewinnt immer, auch gegen
// eine mit Match, sonst ginge ihr Status verloren.
const rangPasstNicht = 2

// gewinnt sagt, ob a vor b behalten wird: erst der weitere Status ab «passt_nicht», dann die Stelle
// mit Match, dann der weitere Status, dann die ältere (kleinere id).
func gewinnt(a, b *dublettenJob) bool {
	schutz := func(j *dublettenJob) int {
		if j.rang >= rangPasstNicht {
			return j.rang
		}
		return 0
	}
	switch {
	case schutz(a) != schutz(b):
		return schutz(a) > schutz(b)
	case a.match != b.match:
		return a.match
	case a.rang != b.rang:
		return a.rang > b.rang
	}
	return a.id < b.id
}

// dublettenJobsLaden liest alle Stellen, schreibt firma_key und liefert sie sortiert (gewinnt zuerst).
func dublettenJobsLaden(ctx context.Context, tx *sql.Tx) ([]*dublettenJob, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, firma, titel, ort, status, firma_key, match IS NOT NULL FROM job
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	var jobs []*dublettenJob
	alteKeys := map[int64]string{}
	for rows.Next() {
		var firma, titel, ort, status, key string
		j := &dublettenJob{}
		if err := rows.Scan(&j.id, &firma, &titel, &ort, &status, &key, &j.match); err != nil {
			rows.Close()
			return nil, err
		}
		j.rang = rangStatus[status]
		j.m = model.NeueMerkmale(firma, titel, ort)
		alteKeys[j.id] = key
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, j := range jobs {
		if alteKeys[j.id] != j.m.Firma {
			if _, err := tx.ExecContext(ctx, `UPDATE job SET firma_key = ? WHERE id = ?`, j.m.Firma, j.id); err != nil {
				return nil, err
			}
		}
	}
	byID := map[int64]*dublettenJob{}
	for _, j := range jobs {
		byID[j.id] = j
	}
	urls, err := tx.QueryContext(ctx, `SELECT DISTINCT job_id, url_key FROM fundort WHERE url_key != ''`)
	if err != nil {
		return nil, err
	}
	defer urls.Close()
	for urls.Next() {
		var id int64
		var k string
		if err := urls.Scan(&id, &k); err != nil {
			return nil, err
		}
		if j := byID[id]; j != nil {
			j.urlKey = append(j.urlKey, k)
		}
	}
	if err := urls.Err(); err != nil {
		return nil, err
	}
	sort.Slice(jobs, func(a, b int) bool { return gewinnt(jobs[a], jobs[b]) })
	return jobs, nil
}

// dedupeKeysNeu berechnet job.dedupe_key mit der aktuellen Schreibweise. Trägt schon eine andere Stelle
// den neuen Schlüssel (zwei beworbene Dubletten bleiben getrennt), behält diese ihren alten.
func dedupeKeysNeu(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, firma, titel, ort, dedupe_key FROM job ORDER BY id`)
	if err != nil {
		return err
	}
	neu := map[int64]string{}
	for rows.Next() {
		var id int64
		var firma, titel, ort, alt string
		if err := rows.Scan(&id, &firma, &titel, &ort, &alt); err != nil {
			rows.Close()
			return err
		}
		if k := model.DedupeKey(firma, titel, ort); k != alt {
			neu[id] = k
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ids := make([]int64, 0, len(neu))
	for id := range neu {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE job SET dedupe_key = ?1 WHERE id = ?2
			AND NOT EXISTS (SELECT 1 FROM job WHERE dedupe_key = ?1 AND id != ?2)`, neu[id], id); err != nil {
			return err
		}
	}
	return nil
}

// dublettenPaare liefert (Gewinner, Verlierer) als Stellen-IDs. Es läuft ohne Zutun des Menschen und vergleicht
// darum die Firma nur mit dem vollen Namen, wie vor #140: Kürzel und Standort trennen.
func dublettenPaare(jobs []*dublettenJob) [][2]int64 {
	byFirma := map[string][]*dublettenJob{}
	byURL := map[string][]*dublettenJob{}
	for _, j := range jobs {
		j.m = j.m.MitFirmaVon(model.Merkmale{Firma: j.m.FirmaVoll, FirmaVoll: j.m.FirmaVoll})
		if j.m.Firma != "" {
			byFirma[j.m.Firma] = append(byFirma[j.m.Firma], j)
		}
		for _, k := range j.urlKey {
			byURL[k] = append(byURL[k], j)
		}
	}
	weg := map[int64]bool{}
	var paare [][2]int64
	for _, h := range jobs {
		if weg[h.id] {
			continue
		}
		nimm := func(c *dublettenJob, gleich bool) {
			if !gleich || c == h || weg[c.id] || (h.rang >= rangBeworben && c.rang >= rangBeworben) {
				return
			}
			weg[c.id] = true
			paare = append(paare, [2]int64{h.id, c.id})
		}
		if h.m.Firma != "" {
			for _, c := range byFirma[h.m.Firma] {
				nimm(c, h.m.GleicheStelle(c.m))
			}
		}
		for _, k := range h.urlKey {
			for _, c := range byURL[k] {
				nimm(c, h.m.GleicheStelleAnGleicherAdresse(c.m))
			}
		}
	}
	return paare
}

// textStand ist, was für die Wahl von Text und Bewertung einer Stelle zählt.
type textStand struct {
	text, erstmals string
	rang           int
	match          sql.NullInt64
	bewertetAm     sql.NullString
	extern         bool // Bewertung von aussen, nicht vom Modell (gleiche Regel wie im Store)
}

// wert ist der Rang, mit dem der Text zählt: ohne Text 0, tiefer als jeder echte Text.
func (t textStand) wert() int {
	if strings.TrimSpace(t.text) == "" {
		return 0
	}
	return t.rang
}

func textStandLaden(ctx context.Context, tx *sql.Tx, id int64) (t textStand, err error) {
	err = tx.QueryRowContext(ctx, `SELECT text, text_rang, match, bewertet_am, erstmals_gesehen,
		match IS NOT NULL AND bewertung_hash IS NULL AND bewertet_von IN ('', 'extern')
		FROM job WHERE id = ?`, id).Scan(&t.text, &t.rang, &t.match, &t.bewertetAm, &t.erstmals, &t.extern)
	return t, err
}

// textUndBewertung wählt, von welcher Stelle Text (samt Rang) und Bewertung (match, passt, fehlt,
// bewertet_von, bewertet_am, Fingerabdruck) kommen. Der Text mit dem höheren Rang gilt, auch wenn
// sein Match tiefer ist. Gleicher Rang: die Stelle mit Bewertung, dann die mit der neueren
// Bewertung, dann das spätere erstmals_gesehen; sonst bleibt der Text von w. Die Bewertung gehört
// zum Text. Hat nur die andere Stelle eine, bleibt diese vorläufig; vorlaeufig ist true, wenn der
// Text dann ein anderer ist und die Stelle neu bewertet werden soll (neu_bewerten).
// Eine Bewertung von aussen weicht nie einer des Modells: hat nur eine Stelle eine solche, gilt sie.
func textUndBewertung(ctx context.Context, tx *sql.Tx, w, l int64) (textVonL, bewertungVonL, vorlaeufig bool, err error) {
	sw, err := textStandLaden(ctx, tx, w)
	if err != nil {
		return false, false, false, err
	}
	sl, err := textStandLaden(ctx, tx, l)
	if err != nil {
		return false, false, false, err
	}
	switch {
	case sw.wert() != sl.wert():
		textVonL = sl.wert() > sw.wert()
	case sw.wert() == 0: // beide ohne Text: w bleibt
	case sw.match.Valid != sl.match.Valid:
		textVonL = sl.match.Valid
	case !sw.match.Valid: // keine Bewertung: Text von w
	case sw.bewertetAm.Valid != sl.bewertetAm.Valid:
		textVonL = sl.bewertetAm.Valid
	case sw.bewertetAm.String != sl.bewertetAm.String:
		textVonL = sl.bewertetAm.String > sw.bewertetAm.String
	default:
		textVonL = sl.erstmals > sw.erstmals
	}
	geber, andere := sw, sl
	if textVonL {
		geber, andere = sl, sw
	}
	bewertungVonL = textVonL
	if !geber.match.Valid && andere.match.Valid {
		bewertungVonL = !textVonL
		vorlaeufig = geber.text != andere.text
	} else if geber.match.Valid && andere.extern && !geber.extern {
		bewertungVonL = !textVonL
	}
	return textVonL, bewertungVonL, vorlaeufig, nil
}

// wegVonL: der Bewerbungsweg kommt als Ganzes von der Stelle mit der stärkeren Angabe (vom Nutzer gesetzt, aus dem
// Inserat, allgemeine Adresse, «keiner», leer); bei Gleichstand behält job die eigene.
const wegVonL = `(CASE WHEN l.weg_fest = 1 THEN 4 WHEN l.weg_art IN ('mail', 'formular') THEN 2 + l.weg_aus_inserat WHEN l.weg_art = 'keiner' THEN 1 ELSE 0 END
	> CASE WHEN job.weg_fest = 1 THEN 4 WHEN job.weg_art IN ('mail', 'formular') THEN 2 + job.weg_aus_inserat WHEN job.weg_art = 'keiner' THEN 1 ELSE 0 END)`

// stellenZusammenfuehren hängt Fundorte, Verlauf und Dossiers von l an w, füllt leere Felder
// von w aus l auf und löscht l. Gibt die Zahl der verworfenen Fundorte zurück (gleiche Adresse
// schon bei w). Statistik-Spalten behält w; nur leere füllt l auf. Text und Bewertung kommen als
// Ganzes von der Stelle mit dem höheren Text-Rang (textUndBewertung). match_bei_bewerbung ändert sich nie
// (nur eine leere füllt l auf, wie die anderen Spalten der Bewerbung).
func stellenZusammenfuehren(ctx context.Context, tx *sql.Tx, w, l int64) (verworfen int, err error) {
	textVonL, bewertungVonL, vorlaeufig, err := textUndBewertung(ctx, tx, w, l)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET
		firma = CASE WHEN job.firma = '' THEN l.firma ELSE job.firma END,
		ort = CASE WHEN job.ort = '' THEN l.ort ELSE job.ort END,
		ist_vermittler = MAX(job.ist_vermittler, l.ist_vermittler),
		pensum_min = CASE WHEN job.pensum_min = 0 AND job.pensum_max = 0 THEN l.pensum_min ELSE job.pensum_min END,
		pensum_max = CASE WHEN job.pensum_min = 0 AND job.pensum_max = 0 THEN l.pensum_max ELSE job.pensum_max END,
		text = CASE WHEN ?3 THEN l.text ELSE job.text END,
		text_rang = CASE WHEN ?3 THEN l.text_rang ELSE job.text_rang END,
		kontakt = CASE WHEN job.kontakt = '' THEN l.kontakt ELSE job.kontakt END,
		bewerbungsweg = CASE WHEN job.bewerbungsweg = '' THEN l.bewerbungsweg ELSE job.bewerbungsweg END,
		weg_art = CASE WHEN `+wegVonL+` THEN l.weg_art ELSE job.weg_art END,
		weg_adresse = CASE WHEN `+wegVonL+` THEN l.weg_adresse ELSE job.weg_adresse END,
		weg_fundstelle = CASE WHEN `+wegVonL+` THEN l.weg_fundstelle ELSE job.weg_fundstelle END,
		weg_aus_inserat = CASE WHEN `+wegVonL+` THEN l.weg_aus_inserat ELSE job.weg_aus_inserat END,
		weg_fest = CASE WHEN `+wegVonL+` THEN l.weg_fest ELSE job.weg_fest END,
		erstmals_gesehen = MIN(job.erstmals_gesehen, l.erstmals_gesehen),
		zuletzt_gesehen = MAX(job.zuletzt_gesehen, l.zuletzt_gesehen),
		abgelaufen = MIN(job.abgelaufen, l.abgelaufen),
		vorfilter = CASE WHEN job.vorfilter = '' THEN l.vorfilter ELSE job.vorfilter END,
		vorfilter_grund = CASE WHEN job.vorfilter = '' THEN l.vorfilter_grund ELSE job.vorfilter_grund END,
		passt = CASE WHEN ?4 THEN l.passt ELSE job.passt END,
		fehlt = CASE WHEN ?4 THEN l.fehlt ELSE job.fehlt END,
		match = CASE WHEN ?4 THEN l.match ELSE job.match END,
		bewertet_von = CASE WHEN ?4 THEN l.bewertet_von ELSE job.bewertet_von END,
		bewertet_am = CASE WHEN ?4 THEN l.bewertet_am ELSE job.bewertet_am END,
		bewertung_hash = CASE WHEN ?4 THEN l.bewertung_hash ELSE job.bewertung_hash END,
		bewertung_teile = CASE WHEN ?4 THEN l.bewertung_teile ELSE job.bewertung_teile END,
		neu_bewerten = MAX(CASE WHEN ?4 THEN l.neu_bewerten ELSE job.neu_bewerten END, ?5),
		notizen = CASE WHEN l.notizen = '' OR job.notizen = l.notizen THEN job.notizen
			WHEN job.notizen = '' THEN l.notizen ELSE job.notizen || char(10) || char(10) || l.notizen END,
		beworben_am = COALESCE(job.beworben_am, l.beworben_am),
		antwort_am = COALESCE(job.antwort_am, l.antwort_am),
		gespraech_am = COALESCE(job.gespraech_am, l.gespraech_am),
		gespraech_ort = CASE WHEN job.gespraech_ort = '' THEN l.gespraech_ort ELSE job.gespraech_ort END,
		match_bei_bewerbung = COALESCE(job.match_bei_bewerbung, l.match_bei_bewerbung),
		quelle_art_bei_bewerbung = COALESCE(job.quelle_art_bei_bewerbung, l.quelle_art_bei_bewerbung),
		quelle_name_bei_bewerbung = COALESCE(job.quelle_name_bei_bewerbung, l.quelle_name_bei_bewerbung),
		beilagen = COALESCE(job.beilagen, l.beilagen)
		FROM job AS l WHERE job.id = ?1 AND l.id = ?2`, w, l, textVonL, bewertungVonL, vorlaeufig); err != nil {
		return 0, err
	}
	// Fundorte: dieselbe Adresse bei beiden bleibt einmal (mit dem weiteren Zeitraum), der Rest zieht um.
	if _, err := tx.ExecContext(ctx, `UPDATE fundort SET
		erstmals_gesehen = MIN(fundort.erstmals_gesehen, x.e), zuletzt_gesehen = MAX(fundort.zuletzt_gesehen, x.z)
		FROM (SELECT url, erstmals_gesehen AS e, zuletzt_gesehen AS z FROM fundort WHERE job_id = ?) AS x
		WHERE fundort.job_id = ? AND fundort.url = x.url`, l, w); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM fundort WHERE job_id = ? AND url IN (SELECT url FROM fundort WHERE job_id = ?)`, l, w)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	verworfen = int(n)
	if _, err := tx.ExecContext(ctx, `UPDATE fundort SET job_id = ? WHERE job_id = ?`, w, l); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE status_verlauf SET job_id = ? WHERE job_id = ?`, w, l); err != nil {
		return 0, err
	}
	// Dossiers: die Versionen von l werden hinter die von w gehängt (UNIQUE (job_id, version)).
	rows, err := tx.QueryContext(ctx, `SELECT id FROM dossier WHERE job_id = ? ORDER BY version`, l)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM dossier WHERE job_id = ?`, w).Scan(&version); err != nil {
		return 0, err
	}
	if err := anschreibenUmziehen(ctx, tx, w, l, version, ids); err != nil {
		return 0, err
	}
	for _, id := range ids {
		version++
		if _, err := tx.ExecContext(ctx, `UPDATE dossier SET job_id = ?, version = ? WHERE id = ?`, w, version, id); err != nil {
			return 0, err
		}
	}
	if err := nachweisUmziehen(ctx, tx, w, l); err != nil { // vor dem Versand: er sagt, welche Stelle zählt
		return 0, err
	}
	if err := versandUmziehen(ctx, tx, w, l); err != nil {
		return 0, err
	}
	if err := kuerzelUmziehen(ctx, tx, w, l); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE id = ?`, l); err != nil {
		return 0, err
	}
	return verworfen, nil
}

// anschreibenUmziehen läuft vor dem Umnummerieren: dossiers sind die von l, basis ist die höchste Version von w.
// Haben beide ein Anschreiben, bleibt das weiter gediehene, bei Gleichstand das von w. Eines, das gerade geschrieben
// wird, gilt danach als unterbrochen: das Ergebnis fände seine Stelle nicht mehr. Kommen neue Versionen dahinter, ist seine Fassung nicht mehr die neueste
// und die Freigabe verfällt.
func anschreibenUmziehen(ctx context.Context, tx *sql.Tx, w, l int64, basis int, dossiers []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM anschreiben WHERE job_id IN (?1, ?2) AND job_id != (SELECT job_id FROM anschreiben WHERE job_id IN (?1, ?2)
		ORDER BY CASE zustand WHEN 'freigegeben' THEN 0 WHEN 'entwurf' THEN 1 WHEN 'verworfen' THEN 3 ELSE 2 END, job_id != ?1 LIMIT 1)`, w, l); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE anschreiben SET zustand = CASE WHEN dossier_version > 0 THEN 'entwurf' ELSE 'fehler' END,
		grund = 'Das Schreiben wurde unterbrochen. Starte es nochmals.' WHERE job_id = ? AND zustand = 'laeuft'`, l); err != nil {
		return err
	}
	if len(dossiers) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE anschreiben SET zustand = 'entwurf', freigegeben = NULL WHERE job_id = ? AND zustand = 'freigegeben'`, w); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE anschreiben SET job_id = ?1, dossier_version = CASE WHEN dossier_version = 0 THEN 0 ELSE
		?3 + (SELECT COUNT(*) FROM dossier d WHERE d.job_id = ?2 AND d.version <= anschreiben.dossier_version) END WHERE job_id = ?2`, w, l, basis)
	return err
}

// kuerzelUmziehen merkt sich bei w das Kürzel der Firma von l, wenn w keines nennt (wie store.kuerzelMerken).
func kuerzelUmziehen(ctx context.Context, tx *sql.Tx, w, l int64) error {
	var mw, ml model.Merkmale
	for id, m := range map[int64]*model.Merkmale{w: &mw, l: &ml} {
		var firma, ort, kuerzel string
		if err := tx.QueryRowContext(ctx, `SELECT firma, ort, firma_kuerzel FROM job WHERE id = ?`, id).Scan(&firma, &ort, &kuerzel); err != nil {
			return err
		}
		*m = model.NeueMerkmale(firma, "", ort)
		if m.Kuerzel == "" {
			m.Kuerzel = kuerzel
		}
	}
	if mw.Kuerzel != "" || ml.Kuerzel == "" || mw.Firma != ml.Firma {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE job SET firma_kuerzel = ? WHERE id = ?`, ml.Kuerzel, w)
	return err
}

// versandFest: ein Versand, der nicht verloren gehen darf.
const versandFest = `zustand IN ('geplant', 'laeuft', 'verschickt', 'unklar')`

// versandUmziehen hängt den Versand von l an w. Ein geplanter, laufender, verschickter oder unklarer geht vor einem
// Entwurf. Haben beide Stellen so einen, wird nicht zusammengefasst: keiner davon darf verloren gehen.
func versandUmziehen(ctx context.Context, tx *sql.Tx, w, l int64) error {
	var von, zu, festVon, festZu int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FILTER (WHERE job_id = ?1), COUNT(*) FILTER (WHERE job_id = ?2),
		COUNT(*) FILTER (WHERE job_id = ?1 AND `+versandFest+`), COUNT(*) FILTER (WHERE job_id = ?2 AND `+versandFest+`)
		FROM versand WHERE job_id IN (?1, ?2)`, l, w).Scan(&von, &zu, &festVon, &festZu); err != nil {
		return err
	}
	if festVon > 0 && festZu > 0 {
		return errors.New("beide Stellen haben schon einen Versand")
	}
	// Das ausgefüllte Formular gehört zum Versand: es bleibt das der Stelle, deren Versand bleibt.
	weicht := l
	if festVon > 0 || von > 0 && zu == 0 {
		weicht = w
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM formular WHERE job_id = ?1 AND EXISTS (SELECT 1 FROM formular WHERE job_id = ?2)`, weicht, w+l-weicht); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE formular SET job_id = ? WHERE job_id = ?`, w, l); err != nil {
		return err
	}
	if von == 0 {
		return nil
	}
	if zu > 0 {
		weg := l // der Entwurf der Stelle ohne festen Versand
		if festVon > 0 {
			weg = w
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM versand WHERE job_id = ?`, weg); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE versand SET job_id = ? WHERE job_id = ?`, w, l)
	return err
}

// nachweisUmziehen hängt den Nachweis von l an w. Datum, Weg und Stand kommen von der Stelle mit dem festen Versand
// (siehe versandUmziehen) oder der von Hand verschickten Bewerbung, leere Angaben füllt die andere auf. Haben beide so
// etwas, wird nicht zusammengefasst: eine ginge verloren oder ein zweites Mal raus.
func nachweisUmziehen(ctx context.Context, tx *sql.Tx, w, l int64) error {
	const zaehlt = `(EXISTS (SELECT 1 FROM versand WHERE job_id = ? AND ` + versandFest + `) OR EXISTS (SELECT 1 FROM nachweis WHERE job_id = ? AND von_hand_am IS NOT NULL))`
	var wZaehlt, lZaehlt bool
	if err := tx.QueryRowContext(ctx, `SELECT `+zaehlt+`, `+zaehlt, w, w, l, l).Scan(&wZaehlt, &lZaehlt); err != nil {
		return err
	}
	if wZaehlt && lZaehlt {
		return errors.New("beide Stellen haben schon eine geplante oder verschickte Bewerbung")
	}
	bleibt, weicht := w, l
	if lZaehlt {
		bleibt, weicht = l, w
	}
	if _, err := tx.ExecContext(ctx, `UPDATE nachweis SET strasse = COALESCE(NULLIF(nachweis.strasse, ''), x.strasse, nachweis.strasse),
		plz_ort = COALESCE(NULLIF(nachweis.plz_ort, ''), x.plz_ort, nachweis.plz_ort),
		kontaktperson = COALESCE(NULLIF(nachweis.kontaktperson, ''), x.kontaktperson, nachweis.kontaktperson),
		email = COALESCE(NULLIF(nachweis.email, ''), x.email, nachweis.email), link = COALESCE(NULLIF(nachweis.link, ''), x.link, nachweis.link),
		telefon = COALESCE(NULLIF(nachweis.telefon, ''), x.telefon, nachweis.telefon), zuweisung_rav = COALESCE(nachweis.zuweisung_rav, x.zuweisung_rav),
		pensum = COALESCE(nachweis.pensum, x.pensum), absagegrund = COALESCE(NULLIF(nachweis.absagegrund, ''), x.absagegrund, nachweis.absagegrund)
		FROM nachweis AS x WHERE nachweis.job_id = ?1 AND x.job_id = ?2`, bleibt, weicht); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM nachweis WHERE job_id = ?1 AND EXISTS (SELECT 1 FROM nachweis WHERE job_id = ?2)`, weicht, bleibt); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE nachweis SET job_id = ? WHERE job_id = ?`, w, l)
	return err
}
