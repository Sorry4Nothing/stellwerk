package db

import (
	"context"
	"path/filepath"
	"testing"
)

// Eine Datenbank im alten Zustand: Titel mit U+0096 und ein falsches Pensum 100–100 aus dem Job-Alert.
func TestTitelKorrigieren(t *testing.T) {
	ctx := context.Background()
	d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "alt.db"))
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
	job := func(id int, key, titel, firma, ort string, min, max int) {
		t.Helper()
		exec(`INSERT INTO job (id, dedupe_key, firma_key, titel, firma, ort, pensum_min, pensum_max, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, '', ?, ?, ?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, id, key, titel, firma, ort, min, max)
	}
	job(1, "k1", "Senior Mobile Entwickler (a) (80\u0096100 %)", "Beispiel Technik AG", "Bülach", 100, 100)
	job(2, "k2", "Backend Entwickler 60 %", "Probe AG", "Wallisellen", 60, 60)
	job(3, "k3", "Entwickler (m/w) \u0096 Applikationen", "Muster\u0096Software GmbH", "Zürich", 70, 90)
	// Der neue Schlüssel von Stelle 4 gehört schon Stelle 5: Stelle 4 behält ihren alten.
	job(4, "k4", "Tester (80\u0096100%)", "Demo AG", "Uster", 100, 100)
	job(5, "demo ag|tester|uster", "Tester", "Demo AG", "Uster", 0, 0)
	exec(`DELETE FROM schema_migration WHERE name = ?`, markerTitel)

	pruefen := func() {
		t.Helper()
		type erg struct {
			titel, firma string
			min, max     int
			key          string
		}
		lies := func(id int) (e erg) {
			if err := d.QueryRow(`SELECT titel, firma, pensum_min, pensum_max, dedupe_key FROM job WHERE id = ?`, id).Scan(&e.titel, &e.firma, &e.min, &e.max, &e.key); err != nil {
				t.Fatal(err)
			}
			return e
		}
		if e := lies(1); e.titel != "Senior Mobile Entwickler (a) (80–100 %)" || e.min != 80 || e.max != 100 || e.key == "k1" {
			t.Errorf("Stelle 1: %+v", e)
		}
		if e := lies(2); e.titel != "Backend Entwickler 60 %" || e.min != 60 || e.max != 60 || e.key != "k2" {
			t.Errorf("Stelle 2 unverändert erwartet: %+v", e)
		}
		if e := lies(3); e.titel != "Entwickler (m/w) – Applikationen" || e.firma != "Muster–Software GmbH" || e.min != 70 || e.max != 90 {
			t.Errorf("Stelle 3 behält ihr Pensum: %+v", e)
		}
		if e := lies(4); e.titel != "Tester (80–100%)" || e.min != 80 || e.max != 100 || e.key != "k4" {
			t.Errorf("Stelle 4 behält den alten Schlüssel: %+v", e)
		}
		if zahl(t, d, `SELECT COUNT(*) FROM job`) != 5 {
			t.Errorf("Zahl der Stellen verändert")
		}
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE instr(titel || firma || ort, char(150)) > 0`) != 0 {
			t.Errorf("U+0096 steht noch")
		}
		if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerTitel) != 1 {
			t.Errorf("Marker fehlt")
		}
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	pruefen()
	// Zweiter Start ändert nichts.
	exec(`UPDATE job SET titel = titel || ? WHERE id = 2`, " \u0096")
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	var titel string
	d.QueryRow(`SELECT titel FROM job WHERE id = 2`).Scan(&titel)
	if titel != "Backend Entwickler 60 % \u0096" {
		t.Errorf("zweiter Lauf hat angefasst: %q", titel)
	}
}
