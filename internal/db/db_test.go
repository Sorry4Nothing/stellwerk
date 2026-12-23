package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOeffnenMigriertUndIstWiederholbar(t *testing.T) {
	ctx := context.Background()
	pfad := filepath.Join(t.TempDir(), "test.db")

	d, err := Oeffnen(ctx, pfad)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM job`).Scan(&n); err != nil {
		t.Fatalf("Tabelle job fehlt: %v", err)
	}
	d.Close()

	// Zweites Öffnen darf nicht an bestehenden Tabellen scheitern.
	d2, err := Oeffnen(ctx, pfad)
	if err != nil {
		t.Fatalf("zweites Öffnen: %v", err)
	}
	d2.Close()
}

func TestFremdschluesselGelten(t *testing.T) {
	d, err := Oeffnen(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	_, err = d.Exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (999, 'a', 'b', 'x')`)
	if err == nil {
		t.Fatal("Fremdschlüssel müsste verletzt sein")
	}
}

func TestOeffnenLegtOrdnerAn(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "neu", "unterordner", "test.db")
	d, err := Oeffnen(context.Background(), pfad)
	if err != nil {
		t.Fatalf("Ordner fehlt, Oeffnen sollte ihn anlegen: %v", err)
	}
	d.Close()
}

// Die Migration 006 legt «quelle» neu an. Läufe, Fundorte und Stellen dürfen dabei nicht verloren gehen.
func TestMigration006BehaeltDatenUndErlaubtNeueArten(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "005_firmen_pruefung.sql"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`INSERT INTO quelle (id, name, art, adresse) VALUES (7, 'Muster AG', 'firma', 'https://muster.example/jobs')`,
		`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (3, 'k', 'Entwickler', 'x', 'x')`,
		`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (3, 7, 'https://muster.example/jobs/1', 'x', 'x')`,
		`INSERT INTO lauf (quelle_id, start) VALUES (7, 'x')`,
	} {
		if _, err := d.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	var quellen, faelle, laeufe int
	var quelleID int64
	d.QueryRow(`SELECT COUNT(*) FROM quelle`).Scan(&quellen)
	d.QueryRow(`SELECT COUNT(*), MAX(quelle_id) FROM fundort`).Scan(&faelle, &quelleID)
	d.QueryRow(`SELECT COUNT(*) FROM lauf`).Scan(&laeufe)
	if quellen != 1 || faelle != 1 || quelleID != 7 || laeufe != 1 {
		t.Fatalf("Daten verloren: quellen=%d fundorte=%d quelle_id=%d laeufe=%d", quellen, faelle, quelleID, laeufe)
	}
	for _, art := range []string{"adzuna"} {
		if _, err := d.Exec(`INSERT INTO quelle (name, art) VALUES (?, ?)`, art, art); err != nil {
			t.Fatalf("Art %s nicht erlaubt: %v", art, err)
		}
	}
	if _, err := d.Exec(`INSERT INTO quelle (name, art) VALUES ('x', 'unbekannt')`); err == nil {
		t.Fatal("unbekannte Art müsste abgelehnt werden")
	}
	var fk int
	d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatalf("Fremdschlüssel nach der Migration nicht wieder eingeschaltet: %d", fk)
	}
	// Die Verbindung gilt weiter: Löschen einer Quelle löscht ihre Läufe (CASCADE), also sind die Fremdschlüssel intakt.
	if _, err := d.Exec(`DELETE FROM quelle WHERE id = 7`); err != nil {
		t.Fatal(err)
	}
	d.QueryRow(`SELECT COUNT(*) FROM lauf`).Scan(&laeufe)
	if laeufe != 0 {
		t.Fatalf("ON DELETE CASCADE fehlt: %d Läufe", laeufe)
	}
}

// Die Migration 014 fügt nur Spalten an: eine bestehende Bewertung bleibt und hat danach keinen Fingerabdruck.
func TestMigration014BehaeltBewertungOhneFingerabdruck(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "012_text_versuch.sql"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen, match, passt)
		VALUES (3, 'k', 'Entwickler', 'x', 'x', 65, 'passt')`); err != nil {
		t.Fatal(err)
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	var match int
	var hash, teile sql.NullString
	if err := d.QueryRow(`SELECT match, bewertung_hash, bewertung_teile FROM job WHERE id = 3`).Scan(&match, &hash, &teile); err != nil {
		t.Fatal(err)
	}
	if match != 65 || hash.Valid || teile.Valid {
		t.Fatalf("match=%d hash=%v teile=%v", match, hash, teile)
	}
}

// Eine Datenbank auf dem Stand vor 013 (ohne Marker der Dublettenzusammenführung) wird beim Öffnen
// angehoben: erst bekommen die Stellen den Rang ihres Textes, dann werden Dubletten zusammengefasst
// und die Gewinnerin übernimmt Text und Rang der Verliererin.
func TestMigration013LeitetTextRangAbUndLaeuftVorDenDubletten(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "012_text_versuch.sql"); err != nil {
		t.Fatal(err)
	}
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Portal', 'portal'), (2, 'Firma', 'firma'), (3, 'Mail', 'mail'), (4, 'Adzuna', 'adzuna'), (5, 'Weg', 'firma')`)
	job := func(id int, firma, titel, ort, text string) {
		t.Helper()
		exec(`INSERT INTO job (id, dedupe_key, titel, firma, ort, text, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, ?, ?, ?, ?, 'x', 'x')`,
			id, firma+"|"+titel+"|"+ort, titel, firma, ort, text)
	}
	fundort := func(jobID int, quelle any, url string) {
		t.Helper()
		exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, ?, 'x', 'x')`, jobID, quelle, url)
	}
	job(10, "Alpha AG", "Koch", "Bern", "Text")
	fundort(10, 2, "https://alpha.example/1")
	job(11, "Beta AG", "Maurer", "Basel", "Text")
	fundort(11, 1, "https://beta.example/1")
	job(12, "Gamma AG", "Schreiner", "Luzern", "Text")
	fundort(12, 3, "https://gamma.example/1")
	fundort(12, 4, "https://gamma.example/2")
	job(13, "Delta AG", "Gaertner", "Thun", "Text") // gemischt
	fundort(13, 1, "https://delta.example/1")
	fundort(13, 2, "https://delta.example/2")
	job(14, "Epsilon AG", "Maler", "Chur", "Text") // ohne Fundort
	job(15, "Zeta AG", "Bäcker", "Zug", "")        // ohne Text
	fundort(15, 2, "https://zeta.example/1")
	job(16, "Eta AG", "Metzger", "Sitten", "Text") // Quelle gelöscht
	fundort(16, 5, "https://eta.example/1")
	exec(`DELETE FROM quelle WHERE id = 5`)

	// Dubletten: 20 hat den Match und keinen Text, 21 den Originaltext der Firmenseite.
	job(20, "Muster AG", "Webentwickler", "Zürich", "")
	exec(`UPDATE job SET match = 70, passt = 'ok', fehlt = '' WHERE id = 20`)
	fundort(20, 3, "https://muster.example/mail/1")
	job(21, "Muster AG Schweiz", "Webentwickler (m/w/d) 100%", "8000 Zürich", "Originaltext")
	fundort(21, 2, "https://muster.example/karriere/1")

	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]int{10: 3, 11: 2, 12: 2, 13: 1, 14: 1, 15: 1, 16: 1} {
		if got := zahl(t, d, `SELECT text_rang FROM job WHERE id = ?`, id); got != want {
			t.Errorf("Stelle %d: Rang %d, erwartet %d", id, got, want)
		}
	}
	if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id IN (20, 21)`) != 1 {
		t.Fatal("Dubletten 20 und 21 müssten zu einer Stelle zusammengefasst sein")
	}
	var id, rang int
	var text string
	if err := d.QueryRow(`SELECT id, text, text_rang FROM job WHERE id IN (20, 21)`).Scan(&id, &text, &rang); err != nil {
		t.Fatal(err)
	}
	if id != 20 || text != "Originaltext" || rang != 3 {
		t.Errorf("zusammengefasst: Stelle %d, Text %q, Rang %d; erwartet Stelle 20 mit dem Originaltext, Rang 3", id, text, rang)
	}
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = '013_text_rang.sql'`) != 1 ||
		zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerDubletten) != 1 {
		t.Error("013 und der Marker der Dublettenzusammenführung müssten vermerkt sein")
	}
	// Zweites Öffnen ändert nichts.
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got := zahl(t, d, `SELECT text_rang FROM job WHERE id = 20`); got != 3 {
		t.Errorf("nach dem zweiten Öffnen Rang %d", got)
	}
}
