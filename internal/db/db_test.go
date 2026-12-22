package db

import (
	"context"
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
