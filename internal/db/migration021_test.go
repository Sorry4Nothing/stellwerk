package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// Die Migration 021 hängt nur Spalten an: alle alten Werte bleiben, der Weg ist überall noch offen.
func TestMigration021BehaeltAlleDaten(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "017_vorfilter_vorbehalt.sql"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`INSERT INTO job (id, dedupe_key, titel, firma, text, text_rang, bewerbungsweg, text_versuch, erstmals_gesehen, zuletzt_gesehen, status, notizen)
			VALUES (3, 'k1', 'Entwickler', 'Muster AG', 'Text', 3, 'per Mail', 'tv', 'e1', 'z1', 'beworben', 'Notiz')`,
		`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (4, 'k2', 'Support', 'e2', 'z2')`,
		`INSERT INTO fundort (job_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (3, 'https://muster.example/1', 'e', 'z')`,
	} {
		if _, err := d.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	vorherJob, vorherFundort := tabellenInhalt(t, d, "job", "id"), tabellenInhalt(t, d, "fundort", "id")

	if err := migrierenBis(ctx, d, "021_bewerbungsweg.sql"); err != nil {
		t.Fatal(err)
	}
	if got := tabellenInhalt(t, d, "fundort", "id"); got != vorherFundort {
		t.Errorf("fundort verändert:\n%s\n%s", vorherFundort, got)
	}
	// Jede alte Zeile steht unverändert am Anfang der neuen, dahinter nur die neuen Spalten mit ihrer Vorgabe.
	vorher, nachher := strings.Split(vorherJob, "\n"), strings.Split(tabellenInhalt(t, d, "job", "id"), "\n")
	if len(vorher) != len(nachher) {
		t.Fatalf("Zeilen: %d, vorher %d", len(nachher), len(vorher))
	}
	for i := range vorher {
		if !strings.HasPrefix(nachher[i], strings.TrimSuffix(vorher[i], "]")) {
			t.Errorf("Zeile verändert:\n%s\n%s", vorher[i], nachher[i])
		}
	}
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM job WHERE weg_art = '' AND weg_adresse = '' AND weg_fundstelle = '' AND weg_aus_inserat = 0 AND weg_fest = 0`).Scan(&n); err != nil || n != 2 {
		t.Errorf("Vorgaben: %d, %v", n, err)
	}
	if _, err := d.Exec(`UPDATE job SET weg_art = 'brief' WHERE id = 4`); err == nil {
		t.Error("unbekannte Art müsste abgelehnt werden")
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
}
