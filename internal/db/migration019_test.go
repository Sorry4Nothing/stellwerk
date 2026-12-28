package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Alte Stellen und Dossiers bleiben: nichts ist vorgemerkt, keine Beilagen sind gewählt.
func TestMigration019BehaeltDatenUndMerktNichtsVor(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "018"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen, match, status) VALUES (3, 'k', 'Entwickler', 'x', 'x', 65, 'beworben');
		INSERT INTO dossier (id, job_id, version, json, docx_pfad, erstellt) VALUES (5, 3, 1, '{}', '3/v1/a.docx', 'x')`); err != nil {
		t.Fatal(err)
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	var match int
	var status, pfad, kopie, offen string
	var beilagen sql.NullString
	if err := d.QueryRow(`SELECT j.match, j.status, j.beilagen, d.docx_pfad, d.ablage_pfad, d.ablage_offen FROM job j JOIN dossier d ON d.job_id = j.id`).
		Scan(&match, &status, &beilagen, &pfad, &kopie, &offen); err != nil {
		t.Fatal(err)
	}
	if match != 65 || status != "beworben" || beilagen.Valid || pfad != "3/v1/a.docx" || kopie != "" || offen != "" {
		t.Fatalf("match=%d status=%s beilagen=%v pfad=%s kopie=%q offen=%q", match, status, beilagen, pfad, kopie, offen)
	}
}
