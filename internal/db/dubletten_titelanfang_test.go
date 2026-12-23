package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

const stamp = "2026-01-01T10:00:00Z"

// titelanfangDB legt eine Datenbank mit erfundenen Stellen an.
func titelanfangDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	pfad := filepath.Join(t.TempDir(), "t.db")
	d, err := Oeffnen(context.Background(), pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Muster-Portal', 'portal')`); err != nil {
		t.Fatal(err)
	}
	return d, pfad
}

type teststelle struct {
	id           int
	firma, titel string
	ort          string
	status       string
	pmin, pmax   int
	match        any
}

func (s teststelle) einfuegen(t *testing.T, d *sql.DB) {
	t.Helper()
	status := s.status
	if status == "" {
		status = "gefunden"
	}
	key := fmt.Sprintf("k%d", s.id)
	if _, err := d.Exec(`INSERT INTO job (id, dedupe_key, firma_key, titel, firma, ort, status, pensum_min, pensum_max, match, erstmals_gesehen, zuletzt_gesehen)
		VALUES (?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.id, key, s.titel, s.firma, s.ort, status, s.pmin, s.pmax, s.match, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen) VALUES (?, 1, ?, ?, ?)`,
		s.id, fmt.Sprintf("https://jobs.example.com/%d", s.id), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (?, '', ?, ?)`, s.id, status, stamp); err != nil {
		t.Fatal(err)
	}
}

func titelanfangFaelle(t *testing.T, d *sql.DB) {
	const kurz = "Junior Software Engineer"
	const lang = "Junior Software Engineer 80-100% - Schwerpunkt Applikationsbetreuung …"
	for _, s := range []teststelle{
		{id: 1, firma: "Muster AG", titel: kurz, ort: "Zürich", match: 70},
		{id: 2, firma: "Muster AG", titel: lang, ort: "8000 Zürich"},
		// Stufenwiderspruch
		{id: 3, firma: "Beispiel Software GmbH", titel: "Software Engineer", ort: "Bern"},
		{id: 4, firma: "Beispiel Software GmbH", titel: "Software Engineer Senior Backend", ort: "Bern"},
		// Pensumwiderspruch
		{id: 5, firma: "Probe AG", titel: kurz, ort: "Basel", pmin: 60, pmax: 60},
		{id: 6, firma: "Probe AG", titel: "Junior Software Engineer Schwerpunkt Applikationsbetreuung Netzwerk", ort: "Basel", pmin: 100, pmax: 100},
		// beide beworben
		{id: 7, firma: "Demo AG", titel: kurz, ort: "Luzern", status: "beworben"},
		{id: 8, firma: "Demo AG", titel: lang, ort: "Luzern", status: "beworben"},
		// anderer Ort
		{id: 9, firma: "Test AG", titel: kurz, ort: "Bern"},
		{id: 10, firma: "Test AG", titel: lang, ort: "Zürich"},
		// ein Wort
		{id: 11, firma: "Muster AG", titel: "Engineer", ort: "Zürich"},
		{id: 12, firma: "Muster AG", titel: "Engineer Embedded Systems", ort: "Zürich"},
	} {
		s.einfuegen(t, d)
	}
}

func TestTitelanfangPaare(t *testing.T) {
	d, _ := titelanfangDB(t)
	titelanfangFaelle(t, d)
	zusammen, getrennt, err := TitelanfangPaare(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(zusammen) != 1 || zusammen[0].Kurz.ID != 1 || zusammen[0].Lang.ID != 2 || zusammen[0].Kurz.Match == nil || *zusammen[0].Kurz.Match != 70 {
		t.Fatalf("zusammen = %+v", zusammen)
	}
	grund := map[int64]string{}
	for _, p := range getrennt {
		grund[p.Kurz.ID] = p.Grund
	}
	if len(getrennt) != 3 || grund[3] == "" || grund[5] == "" || grund[7] != "beide beworben" {
		t.Fatalf("getrennt = %+v", getrennt)
	}
}

func TestTitelanfangNurLesenSchreibtNichts(t *testing.T) {
	d, pfad := titelanfangDB(t)
	titelanfangFaelle(t, d)
	r, err := OeffnenNurLesen(context.Background(), pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, _, err := TitelanfangPaare(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Exec(`DELETE FROM job`); err == nil {
		t.Fatal("Schreiben müsste scheitern")
	}
}

func TestTitelanfangZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	d, _ := titelanfangDB(t)
	titelanfangFaelle(t, d)
	jobs := zahl(t, d, `SELECT COUNT(*) FROM job`)

	// Alles, was nicht als Paar gilt, scheitert ohne Änderung, auch wenn ein gültiges Paar dabei ist.
	for name, paare := range map[string][][2]int64{
		"ohne Paare":           nil,
		"unbekanntes Paar":     {{1, 2}, {9, 10}},
		"Stufenwiderspruch":    {{3, 4}},
		"Pensumwiderspruch":    {{5, 6}},
		"beide beworben":       {{7, 8}},
		"ein Wort":             {{11, 12}},
		"Stelle zweimal":       {{1, 2}, {2, 1}},
		"zufälliges Paar":      {{1, 3}},
		"Paar mit sich selbst": {{1, 1}},
	} {
		if _, err := TitelanfangZusammenfuehren(ctx, d, paare); err == nil {
			t.Errorf("%s: müsste scheitern", name)
		}
		if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != jobs {
			t.Fatalf("%s: %d Stellen statt %d", name, n, jobs)
		}
	}

	// Richtiges Paar, Reihenfolge der IDs egal: Stelle 1 (mit Match) gewinnt.
	erg, err := TitelanfangZusammenfuehren(ctx, d, [][2]int64{{2, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(erg) != 1 || erg[0].Gewinner != 1 || erg[0].Verlierer != 2 {
		t.Fatalf("erg = %+v", erg)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != jobs-1 {
		t.Errorf("%d Stellen, erwartet %d", n, jobs-1)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = 2`); n != 0 {
		t.Error("Stelle 2 müsste weg sein")
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 1`); n != 2 {
		t.Errorf("Stelle 1 hat %d Fundorte, erwartet 2", n)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM status_verlauf`); n != 12 {
		t.Errorf("%d Verlaufseinträge, erwartet 12", n)
	}
	// Nach der Zusammenführung ist das Paar weg.
	if z, _, err := TitelanfangPaare(ctx, d); err != nil || len(z) != 0 {
		t.Errorf("zusammen = %+v, %v", z, err)
	}
}
