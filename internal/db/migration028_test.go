package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

const alterVersand = `INSERT INTO versand (job_id, zustand, modus, verschickt_am, empfaenger, betreff, text, dossier_version, datei_name, datei_pfad, datei_groesse, datei_hash, quelle_hash, pruefsumme, geaendert)
	VALUES (?, ?, 'ein', '2026-12-03T10:00:00Z', 'a', 'b', 'c', 1, 'n', 'p', 1, 'h', 'q', 's', 'g')`

// Eine Datenbank mit alten Daten bekommt nur die leere Tabelle nachweis, sonst ändert sich nichts.
func TestMigration028BehaeltAlleDaten(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "026_firma_kuerzel.sql"); err != nil {
		t.Fatal(err)
	}
	ausfuehren(t, d,
		`INSERT INTO job (id, dedupe_key, titel, firma, erstmals_gesehen, zuletzt_gesehen, status, beworben_am) VALUES (3, 'k1', 'Entwickler', 'Muster AG', 'e1', 'z1', 'beworben', '2026-12-03T10:00:00Z')`,
		`INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (4, 'k2', 'Technikerin', 'e1', 'z1')`,
		`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (3, 'gefunden', 'beworben', 'b1')`,
		`INSERT INTO einstellung (schluessel, wert) VALUES ('monatsziel', '10')`)
	if _, err := d.Exec(alterVersand, 3, "verschickt"); err != nil {
		t.Fatal(err)
	}
	schluessel := map[string]string{"job": "id", "status_verlauf": "id", "versand": "id", "einstellung": "schluessel"}
	vorher := map[string]string{}
	for tab, s := range schluessel {
		vorher[tab] = tabellenInhalt(t, d, tab, s)
	}
	if err := migrierenBis(ctx, d, "028_nachweis.sql"); err != nil {
		t.Fatal(err)
	}
	for tab, soll := range vorher {
		if got := tabellenInhalt(t, d, tab, schluessel[tab]); got != soll {
			t.Errorf("%s verändert:\n%s\n%s", tab, soll, got)
		}
	}
	if n := zahl(t, d, `SELECT COUNT(*) FROM nachweis`); n != 0 {
		t.Errorf("%d Nachweise ohne Zutun", n)
	}
	ausfuehren(t, d, `INSERT INTO nachweis (job_id, geaendert) VALUES (3, 'g')`)
	for _, s := range []string{
		`INSERT INTO nachweis (job_id, geaendert) VALUES (3, 'g')`,                         // zweimal dieselbe Stelle
		`INSERT INTO nachweis (job_id, von_hand_am, geaendert) VALUES (4, 'd', 'g')`,       // Datum ohne Weg
		`INSERT INTO nachweis (job_id, zustand, geaendert) VALUES (4, 'uebertragen', 'g')`, // ohne Zeitpunkt
		`INSERT INTO nachweis (job_id, zustand, geaendert) VALUES (4, 'irgendwie', 'g')`,   // unbekannter Stand
		`DELETE FROM job WHERE id = 3`,                                                     // Stelle mit Nachweis
	} {
		if _, err := d.Exec(s); err == nil {
			t.Errorf("angenommen: %s", s)
		}
	}
}

// Beim Zusammenführen geht kein Nachweis verloren, und keiner zählt doppelt.
func TestNachweisBeimZusammenfuehren(t *testing.T) {
	ctx := context.Background()
	const (
		hand       = `INSERT INTO nachweis (job_id, von_hand_am, weg, zustand, uebertragen_am, geaendert) VALUES (?, '2026-12-04T11:00:00Z', 'brieflich', 'uebertragen', 'u', 'g')`
		ergaenzt   = `INSERT INTO nachweis (job_id, strasse, telefon, geaendert) VALUES (?, 'Beispielweg 1', '', 'g')`
		abgehakt   = `INSERT INTO nachweis (job_id, zustand, uebertragen_am, strasse, geaendert) VALUES (?, 'uebertragen', 'u', 'Musterweg 2', 'g')`
		leer       = `INSERT INTO nachweis (job_id, von_hand_am, weg, strasse, geaendert) VALUES (?, '2026-12-04T11:00:00Z', 'brieflich', '', 'g')`
		verschickt = "verschickt"
	)
	for name, f := range map[string]struct {
		w, l                  []string
		zeilen                int
		zustand, weg, strasse string
		fehler                bool
	}{
		"keiner":                                       {},
		"nur Gewinner":                                 {w: []string{hand}, zeilen: 1, zustand: "uebertragen", weg: "brieflich"},
		"nur Verlierer":                                {l: []string{hand}, zeilen: 1, zustand: "uebertragen", weg: "brieflich"},
		"Verlierer zählt, Gewinner nicht":              {w: []string{ergaenzt}, l: []string{hand}, zeilen: 1, zustand: "uebertragen", weg: "brieflich", strasse: "Beispielweg 1"},
		"Gewinner zählt, Verlierer nicht":              {w: []string{hand}, l: []string{ergaenzt}, zeilen: 1, zustand: "uebertragen", weg: "brieflich", strasse: "Beispielweg 1"},
		"verschickter Verlierer, eigene Angabe bleibt": {w: []string{ergaenzt}, l: []string{verschickt, abgehakt}, zeilen: 1, zustand: "uebertragen", strasse: "Musterweg 2"},
		"verschickter Verlierer ohne Zeile":            {w: []string{ergaenzt}, l: []string{verschickt}, zeilen: 1, zustand: "offen", strasse: "Beispielweg 1"},
		"beide von Hand":                               {w: []string{hand}, l: []string{hand}, fehler: true},
		"einmal Stellwerk, einmal von Hand":            {w: []string{verschickt}, l: []string{hand}, fehler: true},
		"geplant und von Hand":                         {w: []string{"geplant"}, l: []string{hand}, fehler: true},
		"von Hand und laeuft":                          {w: []string{hand}, l: []string{"laeuft"}, fehler: true},
		"unklar und von Hand":                          {w: []string{"unklar"}, l: []string{hand}, fehler: true},
		"Entwurf und von Hand":                         {w: []string{"bereit"}, l: []string{hand}, zeilen: 1, zustand: "uebertragen", weg: "brieflich"},
		"leerer Text verdeckt keine Angabe":            {w: []string{leer}, l: []string{ergaenzt}, zeilen: 1, zustand: "offen", weg: "brieflich", strasse: "Beispielweg 1"},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			ausfuehren(t, d, `INSERT INTO job (id, dedupe_key, titel, erstmals_gesehen, zuletzt_gesehen) VALUES (1, 'k1', 'A', 'e', 'z'), (2, 'k2', 'A', 'e', 'z')`)
			for id, befehle := range map[int][]string{1: f.w, 2: f.l} {
				for _, s := range befehle {
					args := []any{id}
					if !strings.HasPrefix(s, "INSERT") {
						s, args = alterVersand, []any{id, s}
					}
					if _, err := d.Exec(s, args...); err != nil {
						t.Fatal(err)
					}
				}
			}
			tx, err := d.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := stellenZusammenfuehren(ctx, tx, 1, 2); (err != nil) != f.fehler {
				t.Fatalf("Fehler: %v", err)
			}
			if f.fehler {
				return
			}
			var n int
			var zustand, weg, strasse string
			if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(MAX(zustand), ''), COALESCE(MAX(weg), ''), COALESCE(MAX(strasse), '') FROM nachweis WHERE job_id = 1`).Scan(&n, &zustand, &weg, &strasse); err != nil {
				t.Fatal(err)
			}
			if n != f.zeilen || zustand != f.zustand || weg != f.weg || strasse != f.strasse {
				t.Errorf("%d %q %q %q", n, zustand, weg, strasse)
			}
		})
	}
}
