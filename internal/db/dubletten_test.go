package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func zahl(t *testing.T, d *sql.DB, abfrage string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRow(abfrage, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Eine Datenbank auf dem Stand vor 008, mit erfundenen Dubletten, wird beim Öffnen zusammengefasst.
func TestDublettenZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "006_quellen_mit_schluessel.sql"); err != nil {
		t.Fatal(err)
	}
	job := func(id int, key, titel, firma, ort, status, erstmals string, extra string) {
		t.Helper()
		s := `INSERT INTO job (id, dedupe_key, titel, firma, ort, status, erstmals_gesehen, zuletzt_gesehen` + extra + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?`
		args := []any{id, key, titel, firma, ort, status, erstmals, erstmals}
		if extra != "" {
			// extra hat die Form ", spalte1, spalte2|wert1|wert2"
			spalten, werte, _ := strings.Cut(extra, "|")
			s = `INSERT INTO job (id, dedupe_key, titel, firma, ort, status, erstmals_gesehen, zuletzt_gesehen` + spalten + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?`
			for _, w := range strings.Split(werte, "|") {
				s += ", ?"
				args = append(args, w)
			}
		}
		if _, err := d.Exec(s+`)`, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Muster-Portal', 'portal'), (2, 'Muster-Firma', 'firma')`)

	// 1: beworben, weiter als 2 und 3, aber jünger: gewinnt trotzdem.
	job(1, "muster ag|webentwickler|zürich", "Webentwickler", "Muster AG", "Zürich", "beworben", "2026-02-01T10:00:00Z",
		`, notizen, beworben_am, match_bei_bewerbung, quelle_art_bei_bewerbung|Telefon vereinbart|2026-02-02T10:00:00Z|80|portal`)
	exec(`UPDATE job SET match = 80, passt = 'passt', fehlt = '' WHERE id = 1`)
	// 2: gefunden, älter, anderer Schlüssel (Firma mit Zusatz, Ort mit Postleitzahl), mit Text, Notiz, eigenem Dossier.
	job(2, "muster ag schweiz|webentwickler|8000 zürich", "Webentwickler (m/w/d) 100%", "Muster AG Schweiz", "8000 Zürich", "gefunden", "2026-01-01T10:00:00Z",
		`, text, notizen, match_bei_bewerbung, quelle_art_bei_bewerbung|Du baust Webanwendungen.|eigene Notiz|55|firma`)
	// 3: gefunden, ohne Ort.
	job(3, "muster ag|webentwickler|", "Webentwickler", "Muster AG", "", "gefunden", "2026-03-01T10:00:00Z", `, kontakt|jobs@muster.example`)
	// 4 und 5: echte, ähnliche Stellen derselben Firma.
	job(4, "beispiel ag|software engineer backend|zürich", "Software Engineer Backend", "Beispiel AG", "Zürich", "gefunden", "2026-01-01T10:00:00Z", "")
	job(5, "beispiel ag|software engineer frontend|zürich", "Software Engineer Frontend", "Beispiel AG", "Zürich", "gefunden", "2026-01-02T10:00:00Z", "")
	// 6 und 7: ähnlich, beide schon beworben: bleiben getrennt.
	job(6, "alpha ag|koch|bern", "Koch", "Alpha AG", "Bern", "beworben", "2026-01-01T10:00:00Z", "")
	job(7, "alpha ag schweiz|koch|3000 bern", "Koch (m/w/d)", "Alpha AG Schweiz", "3000 Bern", "antwort", "2026-01-02T10:00:00Z", "")
	// 8 und 9: beide nur gefunden, die ältere (8) gewinnt. 9 trägt Gespräch-Daten nicht, nur Fundort.
	job(8, "gamma ag|schreiner|luzern", "Schreiner", "Gamma AG", "Luzern", "gefunden", "2026-01-01T10:00:00Z", "")
	job(9, "gamma ag schweiz|schreiner|luzern", "Schreiner 80-100%", "Gamma AG Schweiz", "Luzern", "gefunden", "2026-01-05T10:00:00Z", "")
	// 10 und 11: leere Firma, ähnlicher Titel, andere Adressen: bleiben getrennt.
	job(10, "|sachbearbeiter buchhaltung|zürich", "Sachbearbeiter Buchhaltung", "", "Zürich", "gefunden", "2026-01-01T10:00:00Z", "")
	job(11, "|buchhaltung sachbearbeiter|zürich", "Buchhaltung Sachbearbeiter 80%", "", "Zürich", "gefunden", "2026-01-02T10:00:00Z", "")

	for _, f := range [][]any{
		{1, 1, "https://muster.example/jobs/web", "2026-02-01T10:00:00Z", "2026-02-10T10:00:00Z"},
		{2, 1, "https://muster.example/jobs/web/?utm_source=x", "2026-01-01T10:00:00Z", "2026-01-05T10:00:00Z"}, // gleiche Adresse nach Bereinigung, aber andere Schreibweise
		{2, 2, "https://adzuna.example/ad/1", "2026-01-01T10:00:00Z", "2026-01-02T10:00:00Z"},
		{3, 2, "https://adzuna.example/ad/1", "2026-03-01T10:00:00Z", "2026-03-02T10:00:00Z"}, // gleiche Adresse bei Stelle 3
		{3, 2, "https://muster.example/jobs/web", "2026-03-01T10:00:00Z", "2026-03-12T10:00:00Z"},
		{4, 1, "https://beispiel.example/jobs/1", "2026-01-01T10:00:00Z", "2026-01-01T10:00:00Z"},
		{5, 1, "https://beispiel.example/jobs/2", "2026-01-02T10:00:00Z", "2026-01-02T10:00:00Z"},
		{8, 1, "https://gamma.example/a", "2026-01-01T10:00:00Z", "2026-01-01T10:00:00Z"},
		{9, 2, "https://gamma.example/b", "2026-01-05T10:00:00Z", "2026-01-05T10:00:00Z"},
	} {
		exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, ?, ?, ?)`, f...)
	}
	for i := 1; i <= 11; i++ {
		exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit, notiz) VALUES (?, '', 'gefunden', '2026-01-01T10:00:00Z', 'Stelle gefunden')`, i)
	}
	exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (1, 'gefunden', 'beworben', '2026-02-02T10:00:00Z')`)
	exec(`INSERT INTO dossier (job_id, version, json, erstellt) VALUES (1, 1, '{"a":1}', 'x'), (1, 2, '{"a":2}', 'x'), (2, 1, '{"b":1}', 'x'), (2, 2, '{"b":2}', 'x')`)

	vorher := zahl(t, d, `SELECT COUNT(*) FROM status_verlauf`) // 12
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}

	// 1 schluckt 2 und 3; 9 geht in 8: zwölf Stellen minus drei.
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 8 {
		t.Fatalf("%d Stellen, erwartet 8", n)
	}
	for _, id := range []int{2, 3, 9} {
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = ?`, id) != 0 {
			t.Errorf("Stelle %d müsste weg sein", id)
		}
	}
	for _, id := range []int{1, 4, 5, 6, 7, 8, 10, 11} {
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = ?`, id) != 1 {
			t.Errorf("Stelle %d müsste bleiben", id)
		}
	}
	// Nichts verloren: Verlauf vollständig, Dossiers vollständig mit neuen, lückenlosen Versionen.
	if n := zahl(t, d, `SELECT COUNT(*) FROM status_verlauf`); n != vorher {
		t.Errorf("Verlauf: %d statt %d", n, vorher)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM status_verlauf WHERE job_id = 1`); n != 4 {
		t.Errorf("Verlauf von Stelle 1: %d, erwartet 4", n)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM dossier WHERE job_id = 1`); n != 4 {
		t.Errorf("Dossiers von Stelle 1: %d, erwartet 4", n)
	}
	if n := zahl(t, d, `SELECT COUNT(DISTINCT version) FROM dossier WHERE job_id = 1 AND version BETWEEN 1 AND 4`); n != 4 {
		t.Errorf("Versionen nicht 1 bis 4")
	}
	var json string
	d.QueryRow(`SELECT json FROM dossier WHERE job_id = 1 AND version = 3`).Scan(&json)
	if json != `{"b":1}` {
		t.Errorf("Version 3 ist %q, erwartet das erste Dossier des Verlierers", json)
	}
	// Fundorte: 1 hat die eigene Adresse, die mit Tracking (anderer Text, bleibt), Adzuna (zwei Stellen, einmal) und
	// die doppelte Adresse von Stelle 3 (gleicher Text wie bei 1) und die zweite von Adzuna fallen weg: 3. Stelle 8 bekommt den von 9.
	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 1`); n != 3 {
		t.Errorf("Fundorte von Stelle 1: %d, erwartet 3", n)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 8`); n != 2 {
		t.Errorf("Fundorte von Stelle 8: %d, erwartet 2", n)
	}
	var zuletzt string
	d.QueryRow(`SELECT zuletzt_gesehen FROM fundort WHERE job_id = 1 AND url = 'https://adzuna.example/ad/1'`).Scan(&zuletzt)
	if zuletzt != "2026-03-02T10:00:00Z" {
		t.Errorf("Zeitraum der gemeinsamen Adresse nicht erweitert: %s", zuletzt)
	}
	// Der Gewinner behält Stand und Statistik; Leeres füllt sich auf.
	var status, notizen, text, kontakt, ort, art, erstmals string
	var matchBei, match int
	if err := d.QueryRow(`SELECT status, notizen, text, kontakt, ort, quelle_art_bei_bewerbung, erstmals_gesehen, match_bei_bewerbung, match
		FROM job WHERE id = 1`).Scan(&status, &notizen, &text, &kontakt, &ort, &art, &erstmals, &matchBei, &match); err != nil {
		t.Fatal(err)
	}
	if status != "beworben" || art != "portal" || matchBei != 80 || match != 80 {
		t.Errorf("Stand überschrieben: %s %s %d %d", status, art, matchBei, match)
	}
	if !strings.Contains(notizen, "Telefon vereinbart") || !strings.Contains(notizen, "eigene Notiz") {
		t.Errorf("Notizen: %q", notizen)
	}
	if text != "Du baust Webanwendungen." || kontakt != "jobs@muster.example" || ort != "Zürich" || erstmals != "2026-01-01T10:00:00Z" {
		t.Errorf("Auffüllen: %q %q %q %q", text, kontakt, ort, erstmals)
	}
	var beworbenAm sql.NullString
	d.QueryRow(`SELECT beworben_am FROM job WHERE id = 1`).Scan(&beworbenAm)
	if beworbenAm.String != "2026-02-02T10:00:00Z" {
		t.Errorf("beworben_am: %v", beworbenAm)
	}
	// Hilfsschlüssel sind gefüllt, Fremdschlüssel in Ordnung, Marker gesetzt.
	if k := zahl(t, d, `SELECT COUNT(*) FROM job WHERE firma_key = 'muster' AND id = 1`); k != 1 {
		t.Error("firma_key fehlt")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE url_key = 'muster.example/jobs/web'`) != 2 {
		t.Error("url_key fehlt")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM pragma_foreign_key_check`) != 0 {
		t.Error("Fremdschlüssel verletzt")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerDubletten) != 1 {
		t.Error("Marker fehlt")
	}
	// Ein zweiter Lauf ändert nichts mehr.
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 8 {
		t.Fatalf("zweiter Lauf: %d Stellen", n)
	}
}

// Ein frisch angelegtes Oeffnen auf leerer Datenbank setzt den Marker und scheitert nicht.
func TestDublettenLeereDatenbank(t *testing.T) {
	ctx := context.Background()
	d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "neu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerDubletten) != 1 {
		t.Error("Marker fehlt")
	}
}

// Eine Datenbank, die die erste Fassung der Zusammenführung schon hinter sich hat und noch Zürich/Zuerich
// als zwei Stellen führt, wird beim nächsten Öffnen zusammengefasst, genau einmal.
func TestUmlauteZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	pfad := filepath.Join(t.TempDir(), "alt.db")
	d, err := Oeffnen(ctx, pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Muster-Portal', 'portal'), (2, 'Muster-Firma', 'firma')`)
	job := func(id int, key, firmaKey, titel, firma, ort, status string, match any) {
		t.Helper()
		exec(`INSERT INTO job (id, dedupe_key, firma_key, titel, firma, ort, status, match, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, id, key, firmaKey, titel, firma, ort, status, match)
	}
	// 1 und 2: ohne und mit Match, beide gefunden: 2 gewinnt trotz grösserer id.
	job(1, "mueller software|entwickler|zürich", "müller software", "Entwickler", "Müller Software AG", "Zürich", "gefunden", nil)
	job(2, "mueller software|entwickler|zuerich", "mueller software", "Entwickler", "Mueller Software AG", "Zuerich", "gefunden", 77)
	exec(`UPDATE job SET passt = 'Go', fehlt = 'Swift', notizen = 'Notiz zwei' WHERE id = 2`)
	exec(`UPDATE job SET notizen = 'Notiz eins' WHERE id = 1`)
	// 3 und 4: kein Match, 4 ist beworben: 4 gewinnt, 3 geht auf.
	job(3, "beispiel gmbh|koch|zürich", "beispiel", "Koch", "Beispiel GmbH", "Zürich", "gefunden", 90)
	job(4, "beispiel gmbh|koch|zuerich", "beispiel", "Koch", "Beispiel GmbH", "Zuerich", "beworben", nil)
	// 5 und 6: beide beworben, bleiben getrennt, behalten verschiedene (alte) dedupe_key.
	job(5, "gamma ag|schreiner|zürich", "gamma", "Schreiner", "Gamma AG", "Zürich", "beworben", nil)
	job(6, "gamma ag|schreiner|zuerich", "gamma", "Schreiner", "Gamma AG", "Zuerich", "antwort", nil)
	// 7 und 8: ähnliche Stellen, aber verschiedene Orte: bleiben getrennt.
	job(7, "delta ag|maler|bern", "delta", "Maler", "Delta AG", "Bern", "gefunden", nil)
	job(8, "delta ag|maler|basel", "delta", "Maler", "Delta AG", "Basel", "gefunden", nil)
	for _, f := range [][]any{
		{1, 1, "https://mueller.example/jobs/1"}, {2, 2, "https://mueller.example/jobs/1b"},
		{3, 1, "https://beispiel.example/a"}, {4, 2, "https://beispiel.example/b"},
		{5, 1, "https://gamma.example/a"}, {6, 2, "https://gamma.example/b"},
		{7, 1, "https://delta.example/a"}, {8, 1, "https://delta.example/b"},
	} {
		exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, f...)
	}
	for i := 1; i <= 8; i++ {
		exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (?, '', 'gefunden', '2026-01-01T10:00:00Z')`, i)
	}
	exec(`INSERT INTO dossier (job_id, version, json, erstellt) VALUES (1, 1, '{"a":1}', 'x'), (2, 1, '{"b":1}', 'x')`)
	exec(`DELETE FROM schema_migration WHERE name = ?`, markerDubletten)

	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}

	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 6 {
		t.Fatalf("%d Stellen, erwartet 6", n)
	}
	for _, id := range []int{1, 3} {
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = ?`, id) != 0 {
			t.Errorf("Stelle %d müsste weg sein", id)
		}
	}
	// Stelle 2 behält Match und Text der Auffüllung, bekommt Fundort, Verlauf, Dossier und Notiz von 1.
	var match int
	var passt, fehlt, notizen string
	if err := d.QueryRow(`SELECT match, passt, fehlt, notizen FROM job WHERE id = 2`).Scan(&match, &passt, &fehlt, &notizen); err != nil {
		t.Fatal(err)
	}
	if match != 77 || passt != "Go" || fehlt != "Swift" || !strings.Contains(notizen, "Notiz eins") || !strings.Contains(notizen, "Notiz zwei") {
		t.Errorf("Stelle 2: %d %q %q %q", match, passt, fehlt, notizen)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 2`); n != 2 {
		t.Errorf("%d Fundorte bei Stelle 2, erwartet 2", n)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM status_verlauf WHERE job_id = 2`); n != 2 {
		t.Errorf("%d Verlaufseinträge bei Stelle 2, erwartet 2", n)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM dossier WHERE job_id = 2`); n != 2 {
		t.Errorf("%d Dossiers bei Stelle 2, erwartet 2", n)
	}
	// Der Mensch hat gehandelt: «beworben» gewinnt gegen einen Match, der Match wandert mit.
	var status string
	if err := d.QueryRow(`SELECT status, match FROM job WHERE id = 4`).Scan(&status, &match); err != nil || status != "beworben" || match != 90 {
		t.Errorf("Stelle 4: %v %q %d", err, status, match)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 4`); n != 2 {
		t.Errorf("%d Fundorte bei Stelle 4, erwartet 2", n)
	}
	// Beide beworben und verschiedene Orte bleiben.
	for _, id := range []int{5, 6, 7, 8} {
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = ?`, id) != 1 {
			t.Errorf("Stelle %d müsste bleiben", id)
		}
	}
	// Schlüssel in der neuen Schreibweise; 5 würde mit dem von 6 kollidieren und behält den alten.
	var key, fk string
	d.QueryRow(`SELECT dedupe_key, firma_key FROM job WHERE id = 2`).Scan(&key, &fk)
	if key != "mueller software ag|entwickler|zuerich" || fk != "mueller software" {
		t.Errorf("Schlüssel von Stelle 2: %q %q", key, fk)
	}
	d.QueryRow(`SELECT dedupe_key FROM job WHERE id = 5`).Scan(&key)
	if key != "gamma ag|schreiner|zürich" {
		t.Errorf("Schlüssel von Stelle 5: %q", key)
	}
	if zahl(t, d, `SELECT COUNT(DISTINCT dedupe_key) FROM job`) != 6 {
		t.Error("dedupe_key nicht eindeutig")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM pragma_foreign_key_check`) != 0 {
		t.Error("Fremdschlüssel verletzt")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerDubletten) != 1 {
		t.Error("Marker fehlt")
	}
	// Zweiter Lauf: nichts mehr zu tun.
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 6 {
		t.Fatalf("zweiter Lauf: %d Stellen", n)
	}
}

func TestGewinntRegel(t *testing.T) {
	j := func(id int64, rang int, match bool) *dublettenJob {
		return &dublettenJob{id: id, rang: rang, match: match}
	}
	for _, c := range []struct {
		name string
		a, b *dublettenJob
		want bool
	}{
		{"Match vor ohne", j(2, 0, true), j(1, 0, false), true},
		{"weiterer Status vor Match nur ab passt_nicht", j(2, 3, false), j(1, 0, true), true},
		{"gefunden mit Match vor dossier_bereit ohne", j(2, 0, true), j(1, 1, false), true},
		{"Status bei gleichem Match", j(2, 1, true), j(1, 0, true), true},
		{"ältere id bei Gleichstand", j(1, 0, false), j(2, 0, false), true},
		{"jüngere id verliert", j(2, 0, false), j(1, 0, false), false},
	} {
		if got := gewinnt(c.a, c.b); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
