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
