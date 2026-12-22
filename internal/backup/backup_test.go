package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
)

func TestEinmalSichertUndRaeumtAuf(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "quelle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO quelle (name, art) VALUES ('Muster AG', 'firma')`); err != nil {
		t.Fatal(err)
	}
	ordner := filepath.Join(t.TempDir(), "sicherung")

	// Drei Tage nacheinander, behalten werden 2.
	for tag := 1; tag <= 3; tag++ {
		if _, err := Einmal(ctx, d, ordner, time.Date(2027, 1, tag, 3, 30, 0, 0, time.UTC), 2); err != nil {
			t.Fatal(err)
		}
	}
	eintraege, _ := os.ReadDir(ordner)
	if len(eintraege) != 2 || eintraege[0].Name() != "stellwerk-20270102.db" {
		t.Fatalf("erwartet die letzten zwei Sicherungen, bekam %v", eintraege)
	}
	// Dieselbe Sicherung am gleichen Tag nochmals darf nicht scheitern.
	p, err := Einmal(ctx, d, ordner, time.Date(2027, 1, 3, 12, 0, 0, 0, time.UTC), 2)
	if err != nil {
		t.Fatalf("zweite Sicherung am selben Tag: %v", err)
	}
	// Die Sicherung ist eine brauchbare Datenbank mit dem Inhalt.
	k, err := db.Oeffnen(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	var n int
	if err := k.QueryRow(`SELECT COUNT(*) FROM quelle`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("Inhalt der Sicherung: %d %v", n, err)
	}
}
