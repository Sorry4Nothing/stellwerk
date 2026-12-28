package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Eine Datenbank mit alten Daten bekommt die Tabelle versand, sonst ändert sich nichts.
func TestMigration020BehaeltAlleDaten(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "019_ablage.sql"); err != nil {
		t.Fatal(err)
	}
	ausfuehren(t, d,
		`INSERT INTO job (id, dedupe_key, titel, firma, erstmals_gesehen, zuletzt_gesehen, status, beworben_am) VALUES (3, 'k1', 'Entwickler', 'Muster AG', 'e1', 'z1', 'beworben', 'b1')`,
		`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (3, 'gefunden', 'beworben', 'b1')`,
		`INSERT INTO dossier (job_id, version, json, erstellt) VALUES (3, 1, '{}', 'd1')`)
	vorher := map[string]string{}
	for _, tab := range []string{"job", "status_verlauf", "dossier"} {
		vorher[tab] = tabellenInhalt(t, d, tab, "id")
	}
	if err := migrierenBis(ctx, d, "020_versand.sql"); err != nil {
		t.Fatal(err)
	}
	for tab, soll := range vorher {
		if got := tabellenInhalt(t, d, tab, "id"); got != soll {
			t.Errorf("%s verändert:\n%s\n%s", tab, soll, got)
		}
	}
	const neu = `INSERT INTO versand (job_id, zustand, empfaenger, betreff, text, dossier_version, datei_name, datei_pfad, datei_groesse, datei_hash, quelle_hash, pruefsumme, geaendert)
		VALUES (3, 'bereit', 'a', 'b', 'c', 1, 'n', 'p', 1, 'h', 'q', 's', 'g')`
	ausfuehren(t, d, neu)
	if _, err := d.Exec(neu); err == nil {
		t.Error("zweiter Versand für dieselbe Stelle möglich")
	}
	if _, err := d.Exec(`DELETE FROM job WHERE id = 3`); err == nil {
		t.Error("Stelle mit Versand liess sich löschen")
	}
}

func TestVersandUndWegBeimZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	for _, f := range []struct{ w, l, soll string }{
		{"", "", ""}, {"", "geplant", "geplant"}, {"verschickt", "", "verschickt"}, {"bereit", "verschickt", "verschickt"},
		{"geplant", "entwurf", "geplant"}, {"verschickt", "unklar", "fehler"},
	} {
		d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		ausfuehren(t, d, `INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (1, 'k1', 'A', 'e', 'z')`,
			`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen, weg_art, weg_adresse, weg_fest) VALUES (2, 'k2', 'A', 'e', 'z', 'mail', 'jobs@muster.example', 1)`)
		for id, zustand := range map[int]string{1: f.w, 2: f.l} {
			if zustand == "" {
				continue
			}
			if _, err := d.Exec(`INSERT INTO versand (job_id, zustand, empfaenger, betreff, text, dossier_version, datei_name, datei_pfad, datei_groesse, datei_hash, quelle_hash, pruefsumme, geaendert)
				VALUES (?, ?, 'a', 'b', 'c', 1, 'n', 'p', 1, 'h', 'q', 's', 'g')`, id, zustand); err != nil {
				t.Fatal(err)
			}
		}
		// Das Formular der Stelle, deren Versand bleibt, bleibt mit.
		ausfuehren(t, d, `INSERT INTO formular (job_id, zustand, auftrag, begonnen) VALUES (1, 'bereit', 'w', 'b'), (2, 'bereit', 'l', 'b')`)
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = stellenZusammenfuehren(ctx, tx, 1, 2)
		var n int
		var zustand, adresse string
		tx.QueryRow(`SELECT COUNT(*), COALESCE(MAX(zustand), '') FROM versand WHERE job_id = 1`).Scan(&n, &zustand)
		tx.QueryRow(`SELECT weg_adresse FROM job WHERE id = 1`).Scan(&adresse)
		var formular string
		var formulare int
		tx.QueryRow(`SELECT COUNT(*), MAX(auftrag) FROM formular WHERE job_id = 1`).Scan(&formulare, &formular)
		tx.Rollback()
		d.Close()
		if f.soll == "fehler" {
			if err == nil {
				t.Errorf("%+v: zusammengefasst, obwohl beide einen Versand haben", f)
			}
			continue
		}
		if err != nil || zustand != f.soll || n > 1 || adresse != "jobs@muster.example" {
			t.Errorf("%+v: %d %q %q %v", f, n, zustand, adresse, err)
		}
		if soll := map[bool]string{true: "l", false: "w"}[f.l == f.soll && f.l != ""]; formulare != 1 || formular != soll {
			t.Errorf("%+v: Formular %q statt %q (%d)", f, formular, soll, formulare)
		}
	}
}

func ausfuehren(t *testing.T, d *sql.DB, befehle ...string) {
	t.Helper()
	for _, s := range befehle {
		if _, err := d.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
}
