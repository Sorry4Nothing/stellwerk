package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Alte Dossiers bleiben, wie sie sind. Die neue Tabelle ist leer.
func TestMigration024(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "023_formular.sql"); err != nil {
		t.Fatal(err)
	}
	ausfuehren(t, d, `INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (3, 'k', 'Entwickler', 'e', 'z')`,
		`INSERT INTO dossier (job_id, version, json, docx_pfad, erstellt) VALUES (3, 1, '{}', '3/v1/a.docx', 'e')`)
	if err := migrierenBis(ctx, d, "024_anschreiben.sql"); err != nil {
		t.Fatal(err)
	}
	if zahl(t, d, `SELECT COUNT(*) FROM anschreiben`) != 0 || zahl(t, d, `SELECT COUNT(*) FROM dossier WHERE docx_pfad = '3/v1/a.docx'`) != 1 {
		t.Error("alte Daten verändert")
	}
}

func TestAnschreibenBeimZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	for _, f := range []struct {
		name          string
		w, l          bool // hat ein freigegebenes Anschreiben zu Version 1
		version       int
		zustand, text string
	}{
		{"nur die andere", false, true, 3, "freigegeben", "l"}, // Version 1 der anderen kommt hinter 1 und 2
		{"nur die eigene", true, false, 1, "entwurf", "w"},
		{"beide", true, true, 1, "entwurf", "w"},
	} {
		d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		for id, k := range map[int]string{1: "w", 2: "l"} {
			if _, err := d.Exec(`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (?, ?, 'A', 'e', 'z')`, id, k); err != nil {
				t.Fatal(err)
			}
			for v := 1; v <= 2; v++ {
				if _, err := d.Exec(`INSERT INTO dossier (job_id, version, json, erstellt) VALUES (?, ?, '{}', 'e')`, id, v); err != nil {
					t.Fatal(err)
				}
			}
			if id == 1 && f.w || id == 2 && f.l {
				if _, err := d.Exec(`INSERT INTO anschreiben (job_id, zustand, teile, dossier_version, erstellt, geaendert, freigegeben) VALUES (?, 'freigegeben', ?, 1, 'e', 'g', 'f')`, id, k); err != nil {
					t.Fatal(err)
				}
			}
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stellenZusammenfuehren(ctx, tx, 1, 2); err != nil {
			t.Fatal(f.name, err)
		}
		var n, version int
		var zustand, text string
		err = tx.QueryRow(`SELECT COUNT(*), dossier_version, zustand, teile FROM anschreiben`).Scan(&n, &version, &zustand, &text)
		if err != nil || n != 1 || version != f.version || zustand != f.zustand || text != f.text {
			t.Errorf("%s: %d %d %q %q %v", f.name, n, version, zustand, text, err)
		}
		tx.Rollback()
		d.Close()
	}
}

// Ein weggelegtes oder gescheitertes Anschreiben verdrängt kein freigegebenes, und ein laufendes bleibt nicht hängen.
func TestAnschreibenBeimZusammenfuehrenNachRang(t *testing.T) {
	ctx := context.Background()
	for _, f := range []struct{ w, l, zustand, text string }{
		{"verworfen", "freigegeben", "freigegeben", "l"},
		{"fehler", "entwurf", "entwurf", "l"},
		{"entwurf", "freigegeben", "freigegeben", "l"},
		{"freigegeben", "entwurf", "freigegeben", "w"},
		{"verworfen", "laeuft", "fehler", "l"},
	} {
		d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		ausfuehren(t, d, `INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (1, 'w', 'A', 'e', 'z'), (2, 'l', 'A', 'e', 'z')`,
			`INSERT INTO anschreiben (job_id, zustand, teile, erstellt, geaendert) VALUES (1, '`+f.w+`', 'w', 'e', 'g'), (2, '`+f.l+`', 'l', 'e', 'g')`)
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stellenZusammenfuehren(ctx, tx, 1, 2); err != nil {
			t.Fatal(err)
		}
		var n int
		var zustand, text string
		if err := tx.QueryRow(`SELECT COUNT(*), zustand, teile FROM anschreiben WHERE job_id = 1`).Scan(&n, &zustand, &text); err != nil || n != 1 || zustand != f.zustand || text != f.text {
			t.Errorf("%s und %s: %d %q %q %v", f.w, f.l, n, zustand, text, err)
		}
		tx.Rollback()
		d.Close()
	}
}
