package db

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// Eine Datenbank, die die Zusammenführung schon kennt, aber noch Adressen mit persönlichen Parametern
// aus einem Job-Alert führt (erfundene Werte), wird einmal bereinigt.
func TestAdressenBereinigen(t *testing.T) {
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
	exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Muster-Portal', 'portal')`)
	job := func(id int, key, titel, firma, ort string) {
		t.Helper()
		exec(`INSERT INTO job (id, dedupe_key, firma_key, titel, firma, ort, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, '', ?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, id, key, titel, firma, ort)
	}
	fundort := func(job int, url, erstmals, zuletzt string) {
		t.Helper()
		exec(`INSERT INTO fundort (job_id, quelle_id, url, url_key, erstmals_gesehen, zuletzt_gesehen) VALUES (?, 1, ?, 'alt', ?, ?)`,
			job, url, erstmals, zuletzt)
	}
	const pfad = "https://jobs.example.com/de/stellenangebote/detail/a0000001-0000-4000-8000-000000000001"
	// 1: dieselbe Stelle aus zwei Mails: zwei Adressen, die sich nur in persönlichen Parametern unterscheiden.
	job(1, "k1", "Backend Entwickler", "Beispiel Technik AG", "Bülach")
	fundort(1, pfad+"?hash=aa&uid=1&mid=1&profile-id=p&reference-date=2026-12-23&utm_source=m", "2026-12-23T06:00:00Z", "2026-12-23T06:00:00Z")
	fundort(1, pfad+"?hash=bb&uid=1&mid=2&profile-id=p&reference-date=2026-12-24&utm_source=m", "2026-12-22T06:00:00Z", "2026-12-24T06:00:00Z")
	// 2: eine Adresse mit einem Parameter, der bleibt, und einer ohne Tracking.
	job(2, "k2", "Entwickler Support", "Probe AG", "Wallisellen")
	fundort(2, "https://jobs.example.com/job/42?lang=de&uid=7", "2026-12-23T06:00:00Z", "2026-12-23T06:00:00Z")
	fundort(2, "https://probe.example/karriere/42", "2026-12-23T06:00:00Z", "2026-12-23T06:00:00Z")
	// 3 und 4: dieselbe Stelle, Ort einmal «Zurich», einmal «Stadt Zürich»: werden zusammengefasst.
	job(3, "muster software gmbh|software engineer|zurich", "Software Engineer", "Muster Software GmbH", "Zurich")
	fundort(3, "https://muster.example/jobs/1", "2026-12-20T06:00:00Z", "2026-12-20T06:00:00Z")
	job(4, "muster software gmbh|software engineer|stadt zuerich", "Software Engineer", "Muster Software GmbH", "Stadt Zürich")
	fundort(4, "https://muster.example/jobs/1b", "2026-12-21T06:00:00Z", "2026-12-21T06:00:00Z")
	exec(`DELETE FROM schema_migration WHERE name = ?`, markerAdressen)

	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}

	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 1`); n != 1 {
		t.Fatalf("%d Fundorte bei Stelle 1, erwartet 1", n)
	}
	var url, key, erstmals, zuletzt string
	if err := d.QueryRow(`SELECT url, url_key, erstmals_gesehen, zuletzt_gesehen FROM fundort WHERE job_id = 1`).Scan(&url, &key, &erstmals, &zuletzt); err != nil {
		t.Fatal(err)
	}
	if url != pfad || key != "jobs.example.com/de/stellenangebote/detail/a0000001-0000-4000-8000-000000000001" ||
		erstmals != "2026-12-22T06:00:00Z" || zuletzt != "2026-12-24T06:00:00Z" {
		t.Errorf("Stelle 1: %q %q %q %q", url, key, erstmals, zuletzt)
	}
	var alle string
	d.QueryRow(`SELECT group_concat(url || ' ' || url_key, ' ') FROM fundort`).Scan(&alle)
	for _, verboten := range []string{"hash=", "uid=", "mid=", "profile-id", "reference-date", "utm_"} {
		if strings.Contains(alle, verboten) {
			t.Errorf("%q steht noch in den Fundorten: %s", verboten, alle)
		}
	}
	if err := d.QueryRow(`SELECT url, url_key FROM fundort WHERE url LIKE '%job/42%'`).Scan(&url, &key); err != nil || url != "https://jobs.example.com/job/42?lang=de" || key != "jobs.example.com/job/42?lang=de" {
		t.Errorf("Stelle 2: %v %q %q", err, url, key)
	}
	if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id IN (3, 4)`) != 1 || zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id IN (3, 4)`) != 2 {
		t.Errorf("Zurich und Stadt Zürich müssten eine Stelle mit zwei Fundorten sein")
	}
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerAdressen) != 1 {
		t.Error("Marker fehlt")
	}
	// Zweiter Start ändert nichts mehr.
	vorher := zahl(t, d, `SELECT COUNT(*) FROM fundort`)
	if err := migrieren(ctx, d); err != nil || zahl(t, d, `SELECT COUNT(*) FROM fundort`) != vorher {
		t.Errorf("zweiter Start: %v", err)
	}
}
