package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Ein Versand per Mail von vor der Migration bleibt gleich und gilt als «mail».
func TestMigration023(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "022_initiativ.sql"); err != nil {
		t.Fatal(err)
	}
	ausfuehren(t, d, `INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (3, 'k', 'Entwickler', 'e', 'z')`,
		`INSERT INTO versand (job_id, zustand, empfaenger, betreff, text, dossier_version, datei_name, datei_pfad, datei_groesse, datei_hash, quelle_hash, pruefsumme, geaendert)
		VALUES (3, 'geplant', 'a', 'b', 'c', 1, 'n', 'p', 1, 'h', 'q', 'summe', 'g')`)
	if err := migrierenBis(ctx, d, "023_formular.sql"); err != nil {
		t.Fatal(err)
	}
	var zustand, summe, art, formular string
	if err := d.QueryRow(`SELECT zustand, pruefsumme, art, formular FROM versand WHERE job_id = 3`).Scan(&zustand, &summe, &art, &formular); err != nil ||
		zustand != "geplant" || summe != "summe" || art != "mail" || formular != "" {
		t.Errorf("%q %q %q %q %v", zustand, summe, art, formular, err)
	}
}
