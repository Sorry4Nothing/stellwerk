package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// tabellenInhalt gibt alle Zeilen einer Tabelle als Text zurück (Spaltennamen und Werte, nach id sortiert).
func tabellenInhalt(t *testing.T, d *sql.DB, tabelle, ordnung string) string {
	t.Helper()
	rows, err := d.Query(`SELECT * FROM ` + tabelle + ` ORDER BY ` + ordnung)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	spalten, _ := rows.Columns()
	var b strings.Builder
	b.WriteString(strings.Join(spalten, ",") + "\n")
	for rows.Next() {
		werte := make([]any, len(spalten))
		zeiger := make([]any, len(spalten))
		for i := range werte {
			zeiger[i] = &werte[i]
		}
		if err := rows.Scan(zeiger...); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%v\n", werte)
	}
	return b.String()
}

func indizes(t *testing.T, d *sql.DB) string {
	t.Helper()
	rows, err := d.Query(`SELECT tbl_name, name, sql FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var tbl, name, s string
		if err := rows.Scan(&tbl, &name, &s); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s|%s|%s\n", tbl, name, s)
	}
	return b.String()
}

// Die Migration 017 baut «job» um (neues Vorfilter-Ergebnis «vorbehalt»). Alle Zeilen, alle Spalten
// in gleicher Reihenfolge, die Indizes und die abhängigen Tabellen müssen erhalten bleiben.
func TestMigration017BehaeltAlleDatenUndErlaubtVorbehalt(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "015_neu_bewerten.sql"); err != nil {
		t.Fatal(err)
	}
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Alle Spalten von job gefüllt, damit eine vergessene Spalte auffällt (erfundene Werte).
	exec(`INSERT INTO quelle (id, name, art, adresse) VALUES (1, 'Muster AG', 'firma', 'https://muster.example/jobs')`)
	exec(`INSERT INTO job (id, dedupe_key, titel, firma, ist_vermittler, ort, pensum_min, pensum_max, text, kontakt,
		bewerbungsweg, erstmals_gesehen, zuletzt_gesehen, abgelaufen, vorfilter, vorfilter_grund, match, passt, fehlt,
		status, notizen, beworben_am, antwort_am, gespraech_am, gespraech_ort, match_bei_bewerbung,
		quelle_art_bei_bewerbung, quelle_name_bei_bewerbung, firma_key, bewertet_von, bewertet_am, text_versuch,
		text_rang, bewertung_hash, bewertung_teile, neu_bewerten)
		VALUES (3, 'k1', 'Entwickler', 'Muster AG', 1, 'Musterstadt', 60, 80, 'Text', 'kontakt@muster.example',
		'mail', 'e1', 'z1', 1, 'aus', 'Titel enthält «x»', 70, 'passt', 'fehlt',
		'beworben', 'Notiz', 'b1', 'a1', 'g1', 'Musterstadt', 65,
		'firma', 'Muster AG', 'muster', 'modell', 'bw1', 'tv1',
		3, 'hash', '{"a":1}', 1)`)
	exec(`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (4, 'k2', 'Support', 'e2', 'z2')`)
	exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen, url_key) VALUES (3, 1, 'https://muster.example/jobs/1', 'e', 'z', 'uk')`)
	exec(`INSERT INTO lauf (quelle_id, start) VALUES (1, 'x')`)
	exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit, notiz) VALUES (3, 'gefunden', 'beworben', 'z', 'n')`)
	exec(`INSERT INTO dossier (job_id, version, json, erstellt) VALUES (3, 1, '{}', 'z')`)
	exec(`INSERT INTO mail_verarbeitet (quelle_id, uid_validity, uid, message_id, verarbeitet) VALUES (1, 1, 1, 'm', 'z')`)
	exec(`INSERT INTO bewertung_lauf (start) VALUES ('x')`)
	exec(`INSERT INTO firma_pruefung (host, name, website) VALUES ('muster.example', 'Muster AG', 'https://muster.example')`)

	tabellen := map[string]string{"job": "id", "fundort": "id", "lauf": "id", "status_verlauf": "id", "dossier": "id",
		"quelle": "id", "mail_verarbeitet": "id", "bewertung_lauf": "id", "firma_pruefung": "host"}
	vorher := map[string]string{}
	for tb, o := range tabellen {
		vorher[tb] = tabellenInhalt(t, d, tb, o)
	}
	indizesVorher := indizes(t, d)

	if err := migrierenBis(ctx, d, "017_vorfilter_vorbehalt.sql"); err != nil {
		t.Fatal(err)
	}
	for tb, o := range tabellen {
		if nachher := tabellenInhalt(t, d, tb, o); nachher != vorher[tb] {
			t.Fatalf("Tabelle %s verändert:\nvorher:\n%s\nnachher:\n%s", tb, vorher[tb], nachher)
		}
	}
	if nachher := indizes(t, d); nachher != indizesVorher {
		t.Fatalf("Indizes verändert:\n%s\nvs\n%s", indizesVorher, nachher)
	}
	var s string
	if err := d.QueryRow(`PRAGMA integrity_check`).Scan(&s); err != nil || s != "ok" {
		t.Fatalf("integrity_check: %q %v", s, err)
	}
	var tab, rowid, ziel, nr any
	if err := d.QueryRow(`PRAGMA foreign_key_check`).Scan(&tab, &rowid, &ziel, &nr); err != sql.ErrNoRows {
		t.Fatalf("Fremdschlüssel verletzt: %v %v", tab, err)
	}
	var fk int
	d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatalf("Fremdschlüssel nicht wieder eingeschaltet: %d", fk)
	}

	// Neu: «vorbehalt» ist erlaubt, Unbekanntes nicht.
	exec(`UPDATE job SET vorfilter = 'vorbehalt' WHERE id = 4`)
	if _, err := d.Exec(`UPDATE job SET vorfilter = 'vielleicht' WHERE id = 4`); err == nil {
		t.Fatal("unbekanntes Ergebnis müsste abgelehnt werden")
	}
	// Die Verweise gelten weiter: Fremdschlüssel verhindern Verwaistes, Löschen reicht durch (CASCADE).
	if _, err := d.Exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (999, 'a', 'b', 'x')`); err == nil {
		t.Fatal("Fremdschlüssel müsste verletzt sein")
	}
	exec(`DELETE FROM job WHERE id = 3`)
	var n int
	d.QueryRow(`SELECT (SELECT COUNT(*) FROM fundort) + (SELECT COUNT(*) FROM status_verlauf) + (SELECT COUNT(*) FROM dossier)`).Scan(&n)
	if n != 0 {
		t.Fatalf("ON DELETE CASCADE fehlt: %d Zeilen übrig", n)
	}
	// Und der Rest läuft durch (Dubletten-Schritte auf dem neuen Schema).
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
}
