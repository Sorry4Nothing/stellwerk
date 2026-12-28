package db

import (
	"context"
	"fmt"
	"testing"
)

// Bestehende Stellen mit den Schlüsseln von früher: das Update führt nur die Schlüssel und Adressen nach
// und fasst keine Stellen zusammen. Die Paare zeigt der Befehl.
func TestSchluesselErneuern(t *testing.T) {
	ctx := context.Background()
	d, _ := titelanfangDB(t)
	for _, s := range []teststelle{
		{id: 1, firma: "Muster AG", titel: "Softwareentwickler", ort: "Zürich"},
		{id: 2, firma: "Muster AG", titel: "Software-Entwickler Web", ort: "Winterthur"},
		{id: 3, firma: "Stadt Musterwil – Amt Beispiel", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 4, firma: "Stadt Musterwil, Amt Beispiel (ABC)", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 5, firma: "Stadt Musterwil – Amt Probe", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 6, firma: "Probe AG", titel: "Koch", ort: "Bern", status: "beworben"},
		{id: 7, firma: "Probe AG", titel: "Koch Bistro", ort: "Bern", status: "beworben"},
	} {
		s.einfuegen(t, d)
	}
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	fundort := func(job int, url string) {
		t.Helper()
		exec(`INSERT INTO fundort (job_id, quelle_id, url, url_key, erstmals_gesehen, zuletzt_gesehen) VALUES (?, 1, ?, 'alt', ?, ?)`, job, url, stamp, stamp)
	}
	const detail = "https://www.jobs.ch/de/stellenangebote/detail/"
	fundort(1, detail+"12345/?pid=1")
	fundort(1, detail+"12345/")
	fundort(2, detail+"12345/?pid=1")
	fundort(3, "https://muster.example/stelle?pid=9")
	fundort(6, detail+"777/?pid=1")
	fundort(7, detail+"777/")
	exec(`UPDATE job SET firma_key = 'stadt musterwil amt beispiel abc' WHERE id = 4`)
	exec(`DELETE FROM schema_migration WHERE name = ?`, markerSchluessel)

	for i := 0; i < 2; i++ { // der zweite Start ändert nichts mehr
		if err := migrieren(ctx, d); err != nil {
			t.Fatal(err)
		}
		if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 7 {
			t.Fatalf("%d Stellen statt 7: das Update darf nichts zusammenführen", n)
		}
		if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE url = ? AND url_key = 'jobs.ch#12345'`, detail+"12345/"); n != 2 {
			t.Errorf("%d Fundorte mit der Nummer, erwartet 2 (einer je Stelle)", n)
		}
		if n := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE url = 'https://muster.example/stelle?pid=9'`); n != 1 {
			t.Error("«pid» bei anderen Hosts muss bleiben")
		}
		if n := zahl(t, d, `SELECT COUNT(*) FROM job WHERE firma_key = 'stadt musterwil amt beispiel'`); n != 2 {
			t.Errorf("%d Stellen mit dem neuen Schlüssel, erwartet 2", n)
		}
	}

	zusammen, getrennt, err := TitelanfangPaare(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(zusammen) != 2 || zusammen[0].Kurz.ID != 1 || zusammen[0].Lang.ID != 2 || zusammen[1].Kurz.ID != 3 || zusammen[1].Lang.ID != 4 {
		t.Errorf("zusammen = %+v", zusammen)
	}
	if len(getrennt) != 1 || getrennt[0].Kurz.ID != 6 || getrennt[0].Grund != "beide beworben" {
		t.Errorf("getrennt = %+v", getrennt)
	}
	if _, err := TitelanfangZusammenfuehren(ctx, d, [][2]int64{{6, 7}}); err == nil {
		t.Error("zwei beworbene Stellen müssen getrennt bleiben")
	}
	if _, err := TitelanfangZusammenfuehren(ctx, d, [][2]int64{{1, 2}, {3, 4}}); err != nil {
		t.Fatal(err)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 5 {
		t.Errorf("%d Stellen statt 5", n)
	}
}

// Der Befehl zeigt auch Paare, die das Speichern vorsichtshalber trennt, und merkt sich das Kürzel. Ohne
// Befehl (alte Datenbank, Marker 011 und 016) trennen Kürzel und Standort.
func TestFirmenzusatzNurAufBefehl(t *testing.T) {
	ctx := context.Background()
	d, _ := titelanfangDB(t)
	for _, s := range []teststelle{
		{id: 1, firma: "Stadt Muster", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 2, firma: "Stadt Muster (ABC)", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 3, firma: "Stadt Muster (DEF)", titel: "ICT Supporter", ort: "Musterwil"},
		{id: 4, firma: "Muster AG (Zürich)", titel: "Koch"},
		{id: 5, firma: "Muster AG (Bern)", titel: "Koch"},
		{id: 6, firma: "Spital Muster (KSM)", titel: "Koch"},
		{id: 7, firma: "Spital Muster KSM", titel: "Koch", status: "beworben"},
		{id: 8, firma: "Spital Muster KSM", titel: "Koch", ort: "Bern", status: "beworben"},
		{id: 9, firma: "Stadt Probe – Amt Y", titel: "Koch", ort: "Musterwil"},
		{id: 10, firma: "Stadt Probe, Amt Y (ABC)", titel: "Koch", ort: "Musterwil"},
	} {
		s.einfuegen(t, d)
	}
	paare := func() (p [][2]int64) {
		t.Helper()
		zusammen, _, err := TitelanfangPaare(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		for _, z := range zusammen {
			p = append(p, [2]int64{z.Kurz.ID, z.Lang.ID})
		}
		return p
	}
	if p := paare(); fmt.Sprint(p) != "[[1 2] [1 3] [6 7] [6 8] [9 10]]" {
		t.Errorf("Paare %v", p)
	}
	if _, err := TitelanfangZusammenfuehren(ctx, d, [][2]int64{{1, 2}}); err != nil {
		t.Fatal(err)
	}
	if p := paare(); fmt.Sprint(p) != "[[6 7] [6 8] [9 10]]" {
		t.Errorf("nach (ABC) darf (DEF) nicht mehr dazu: %v", p)
	}

	if _, err := d.Exec(`DELETE FROM schema_migration WHERE name IN (?, ?, ?)`, markerDubletten, markerAdressen, markerSchluessel); err != nil {
		t.Fatal(err)
	}
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM job`); n != 8 { // nur 6 geht in 7 oder 8, wie vor #140
		t.Errorf("%d Stellen statt 8", n)
	}
}
