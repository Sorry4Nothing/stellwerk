package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

// Altstand vor dem Update (nur Migrationen bis 007), mit erfundenen Dubletten: beim ersten Öffnen laufen
// alle SQL-Dateien, dann die Zusammenführung. Der Text mit dem höheren Rang kommt samt Bewertung zur
// Stelle, die bleibt; ein zweites Öffnen ändert nichts.
func TestDublettenAltstandTextVonHoeheremRang(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alt.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	if err := migrierenBis(ctx, d, "007_firmen_prioritaet.sql"); err != nil {
		t.Fatal(err)
	}
	exec := func(s string, args ...any) {
		t.Helper()
		if _, err := d.Exec(s, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO quelle (id, name, art) VALUES (1, 'Muster-Portal', 'portal'), (2, 'Muster-Firma', 'firma')`)
	job := func(id int, firma, text string, match any, quellen ...int) {
		t.Helper()
		exec(`INSERT INTO job (id, dedupe_key, titel, firma, ort, text, match, passt, fehlt, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, 'Webentwickler', ?, 'Zürich', ?, ?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`,
			id, fmt.Sprintf("k%d", id), firma, text, match, fmt.Sprintf("passt %d", id), fmt.Sprintf("fehlt %d", id))
		for i, q := range quellen {
			exec(`INSERT INTO fundort (job_id, quelle_id, url, erstmals_gesehen, zuletzt_gesehen)
				VALUES (?, ?, ?, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`, id, q, fmt.Sprintf("https://f%d-%d.example/job", id, i))
		}
		exec(`INSERT INTO status_verlauf (job_id, von, nach, zeit) VALUES (?, '', 'gefunden', '2026-01-01T10:00:00Z')`, id)
	}
	// 1 (Zusammenfassung: Portal und Firma gemischt, Rang 1, Match 65) und 16 (nur Firmenseite, Rang 3, Match 78).
	job(1, "Alpha AG", "Zusammenfassung", 65, 1, 2)
	job(16, "Alpha AG Schweiz", "Originaltext Alpha", 78, 2)
	exec(`UPDATE job SET match_bei_bewerbung = 42 WHERE id = 1`)
	// 2 und 3: Gewinner (Match 50) hat den Originaltext, der Verlierer die Zusammenfassung mit Match 90.
	job(2, "Beta AG", "Originaltext Beta", 50, 2)
	job(3, "Beta AG Schweiz", "Zusammenfassung Beta", 90, 1, 2)
	// 4 (Portal, Match 60) und 5 (Firmenseite, noch ohne Match): Text von 5, Match von 4 vorläufig, vorgemerkt.
	job(4, "Gamma AG", "Text Portal", 60, 1)
	job(5, "Gamma AG Schweiz", "Originaltext Gamma", nil, 2)

	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{16, 3, 5} {
		if zahl(t, d, `SELECT COUNT(*) FROM job WHERE id = ?`, id) != 0 {
			t.Errorf("Stelle %d müsste in die andere aufgegangen sein", id)
		}
	}
	type stand struct {
		text         string
		rang, match  int
		passt, fehlt string
		neu          int
	}
	lesen := func(id int) (s stand) {
		t.Helper()
		if err := d.QueryRow(`SELECT text, text_rang, match, passt, fehlt, neu_bewerten FROM job WHERE id = ?`, id).
			Scan(&s.text, &s.rang, &s.match, &s.passt, &s.fehlt, &s.neu); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for id, want := range map[int]stand{
		1: {"Originaltext Alpha", 3, 78, "passt 16", "fehlt 16", 0},
		2: {"Originaltext Beta", 3, 50, "passt 2", "fehlt 2", 0},
		4: {"Originaltext Gamma", 3, 60, "passt 4", "fehlt 4", 1},
	} {
		if got := lesen(id); got != want {
			t.Errorf("Stelle %d: %+v, erwartet %+v", id, got, want)
		}
	}
	// match_bei_bewerbung bleibt, die Fundorte beider Stellen sind da.
	if got := zahl(t, d, `SELECT match_bei_bewerbung FROM job WHERE id = 1`); got != 42 {
		t.Errorf("match_bei_bewerbung %d, erwartet 42", got)
	}
	if got := zahl(t, d, `SELECT COUNT(*) FROM fundort WHERE job_id = 1`); got != 3 {
		t.Errorf("Fundorte von Stelle 1: %d", got)
	}
	if zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = '015_neu_bewerten.sql'`) != 1 ||
		zahl(t, d, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, markerDubletten) != 1 {
		t.Error("015 und der Marker der Zusammenführung müssten vermerkt sein")
	}
	// Zweites Öffnen: nichts ändert sich, auch die Vormerkung bleibt.
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]stand{
		1: {"Originaltext Alpha", 3, 78, "passt 16", "fehlt 16", 0},
		4: {"Originaltext Gamma", 3, 60, "passt 4", "fehlt 4", 1},
	} {
		if got := lesen(id); got != want {
			t.Errorf("nach dem zweiten Öffnen Stelle %d: %+v, erwartet %+v", id, got, want)
		}
	}
	if zahl(t, d, `SELECT COUNT(*) FROM job`) != 3 {
		t.Error("zweites Öffnen hat Stellen verändert")
	}
}

// fix beschreibt eine Stelle für die Regeln zur Wahl von Text und Bewertung (erfundene Daten).
type fix struct {
	id         int
	status     string
	rang       int
	text       string // leer: kein Text
	match      any    // nil: keine Bewertung
	bewertetAm any    // nil: ohne Datum
	erstmals   string
	neu        int
	bwb        any // match_bei_bewerbung
	extern     any // bewertet_von ohne Fingerabdruck: Bewertung von aussen («extern» oder leer)
}

// Regeln für Text und Bewertung bei zusammengefassten Dubletten: Text, Rang, Match, passt, fehlt,
// bewertet_von, bewertet_am, Fingerabdruck und Vormerkung kommen als Ganzes von einer Stelle.
func TestDublettenTextUndBewertungRegeln(t *testing.T) {
	const frueh, spaet = "2026-01-01T10:00:00Z", "2026-03-01T10:00:00Z"
	faelle := []struct {
		name    string
		a, b    fix // a hat die kleinere id und gewinnt, ausser Status oder Match sprechen dagegen
		bleibt  int // Zeile, die bleibt
		von     int // Stelle, von der Text und Bewertung kommen
		bewVon  int // Stelle, von der die Bewertung kommt (0: wie von)
		vorgem  int // erwartete Vormerkung
		wantBwb any
	}{
		{name: "Beispiel: Zusammenfassung 65 gegen Firmenseite 78",
			a:      fix{id: 1, rang: 1, text: "Zusammenfassung", match: 65, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 16, rang: 3, text: "Originaltext", match: 78, bewertetAm: spaet, erstmals: spaet},
			bleibt: 1, von: 16},
		{name: "höherer Rang beim Gewinner, aber tieferer Match",
			a:      fix{id: 1, rang: 3, text: "Originaltext", match: 50, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 1, text: "Zusammenfassung", match: 90, bewertetAm: spaet, erstmals: spaet},
			bleibt: 1, von: 1},
		{name: "Portal gegen Zusammenfassung",
			a:      fix{id: 1, rang: 1, text: "Zusammenfassung", match: 80, bewertetAm: spaet, erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Portaltext", match: 40, bewertetAm: frueh, erstmals: frueh},
			bleibt: 1, von: 2},
		{name: "gleicher Rang: neuere Bewertung beim Verlierer",
			a:      fix{id: 1, rang: 2, text: "Text a", match: 60, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Text b", match: 70, bewertetAm: spaet, erstmals: frueh},
			bleibt: 1, von: 2},
		{name: "gleicher Rang: neuere Bewertung beim Gewinner",
			a:      fix{id: 1, rang: 2, text: "Text a", match: 60, bewertetAm: spaet, erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Text b", match: 70, bewertetAm: frueh, erstmals: spaet},
			bleibt: 1, von: 1},
		{name: "gleicher Rang: nur eine hat bewertet_am",
			a:      fix{id: 1, rang: 2, text: "Text a", match: 60, erstmals: spaet},
			b:      fix{id: 2, rang: 2, text: "Text b", match: 70, bewertetAm: frueh, erstmals: frueh},
			bleibt: 1, von: 2},
		{name: "gleicher Rang: nirgends bewertet_am, das spätere erstmals_gesehen",
			a:      fix{id: 1, rang: 2, text: "Text a", match: 60, erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Text b", match: 70, erstmals: spaet},
			bleibt: 1, von: 2},
		{name: "gleicher Rang: nur eine bewertet, ihr Text gilt",
			a:      fix{id: 2, rang: 2, text: "Text a", erstmals: frueh},
			b:      fix{id: 3, rang: 2, text: "Text b", match: 70, bewertetAm: frueh, erstmals: frueh},
			bleibt: 3, von: 3},
		{name: "gleicher Rang, keine Bewertung: Text des Gewinners",
			a:      fix{id: 1, rang: 2, text: "Text a", erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Text b, viel länger als der erste Text", erstmals: spaet},
			bleibt: 1, von: 1},
		{name: "Verlierer ohne Text zählt nicht als höherer Rang",
			a:      fix{id: 1, rang: 1, text: "Zusammenfassung", match: 65, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 3, match: 90, bewertetAm: spaet, erstmals: spaet},
			bleibt: 1, von: 1},
		{name: "Gewinner ohne Text: Text des Verlierers",
			a:      fix{id: 1, rang: 3, match: 65, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 1, text: "Zusammenfassung", match: 90, bewertetAm: spaet, erstmals: spaet},
			bleibt: 1, von: 2},
		{name: "höherer Rang ohne Match: alte Bewertung vorläufig, vorgemerkt",
			a:      fix{id: 1, rang: 2, text: "Portaltext", match: 60, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 3, text: "Originaltext", erstmals: spaet},
			bleibt: 1, von: 2, bewVon: 1, vorgem: 1},
		{name: "höherer Rang ohne Match beim Gewinner (Verlierer hat Match): vorgemerkt",
			a:      fix{id: 1, rang: 3, text: "Originaltext", erstmals: frueh},
			b:      fix{id: 2, rang: 1, text: "Zusammenfassung", match: 60, bewertetAm: spaet, erstmals: spaet},
			bleibt: 2, von: 1, bewVon: 2, vorgem: 1},
		{name: "höherer Rang ohne Match, gleicher Text: keine Vormerkung",
			a:      fix{id: 1, rang: 1, text: "Derselbe Text", match: 60, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 3, text: "Derselbe Text", erstmals: spaet},
			bleibt: 1, von: 2, bewVon: 1},
		{name: "Vormerkung der Bewertung wandert mit",
			a:      fix{id: 1, rang: 2, text: "Text a", match: 60, bewertetAm: frueh, erstmals: frueh},
			b:      fix{id: 2, rang: 2, text: "Text b", match: 70, bewertetAm: spaet, erstmals: frueh, neu: 1},
			bleibt: 1, von: 2},
		{name: "von aussen gesetzt: gilt trotz besserem Text und neuerer Bewertung des Modells",
			a:      fix{id: 1, rang: 1, text: "Zusammenfassung", match: 65, bewertetAm: frueh, erstmals: frueh, extern: "extern"},
			b:      fix{id: 2, rang: 3, text: "Originaltext", match: 78, bewertetAm: spaet, erstmals: spaet},
			bleibt: 1, von: 2, bewVon: 1},
		{name: "von aussen gesetzt beim Verlierer, Herkunft leer",
			a:      fix{id: 1, rang: 3, text: "Originaltext", match: 60, bewertetAm: spaet, erstmals: spaet},
			b:      fix{id: 2, rang: 1, text: "Zusammenfassung", match: 90, erstmals: frueh, extern: ""},
			bleibt: 1, von: 1, bewVon: 2},
		{name: "beworben bleibt, Text und Bewertung vom besseren Text, match_bei_bewerbung unberührt",
			a:      fix{id: 1, status: "beworben", rang: 1, text: "Zusammenfassung", match: 80, bewertetAm: frueh, erstmals: frueh, bwb: 42},
			b:      fix{id: 2, rang: 3, text: "Originaltext", match: 55, bewertetAm: spaet, erstmals: spaet, bwb: 99},
			bleibt: 1, von: 2, wantBwb: 42},
	}
	ctx := context.Background()
	d, err := Oeffnen(ctx, filepath.Join(t.TempDir(), "neu.db"))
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
	// Jeder Fall hat eine eigene Firma (und Zeilen mit eigenen ids), damit sich die Fälle nicht vermischen.
	firmen := []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "Eta", "Theta", "Iota", "Kappa", "Lambda", "My", "Ny", "Xi", "Omikron", "Pi", "Rho", "Sigma", "Tau"}
	stelle := func(i int, f fix, schub int) int {
		t.Helper()
		id := f.id + schub
		if f.status == "" {
			f.status = "gefunden"
		}
		exec(`INSERT INTO job (id, dedupe_key, firma_key, titel, firma, ort, status, text, text_rang, match, passt, fehlt,
			bewertet_von, bewertet_am, bewertung_hash, bewertung_teile, neu_bewerten, match_bei_bewerbung, erstmals_gesehen, zuletzt_gesehen)
			VALUES (?, ?, '', 'Koch', ?, 'Bern', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, fmt.Sprintf("k%d", id), firmen[i]+" AG", f.status, f.text, f.rang, f.match,
			fmt.Sprintf("passt %d", f.id), fmt.Sprintf("fehlt %d", f.id), vonVon(f), f.bewertetAm,
			hashVon(f), hashVon(f), f.neu, f.bwb, f.erstmals, f.erstmals)
		return id
	}
	for i, c := range faelle {
		schub := i * 100
		stelle(i, c.a, schub)
		stelle(i, c.b, schub)
	}
	exec(`DELETE FROM schema_migration WHERE name = ?`, markerDubletten)
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	pruefen := func(phase string) {
		t.Helper()
		for i, c := range faelle {
			schub := i * 100
			if n := zahl(t, d, `SELECT COUNT(*) FROM job WHERE id IN (?, ?)`, c.a.id+schub, c.b.id+schub); n != 1 {
				t.Errorf("%s, %s: %d Stellen, erwartet 1", phase, c.name, n)
				continue
			}
			bewVon := c.bewVon
			if bewVon == 0 {
				bewVon = c.von
			}
			var text string
			var rang int
			var match, bewertetAm, hash sql.NullString
			var passt, fehlt, von string
			var neu int
			var bwb sql.NullInt64
			var id int
			if err := d.QueryRow(`SELECT id, text, text_rang, match, passt, fehlt, bewertet_von, bewertet_am, bewertung_hash, neu_bewerten, match_bei_bewerbung
				FROM job WHERE id IN (?, ?)`, c.a.id+schub, c.b.id+schub).Scan(&id, &text, &rang, &match, &passt, &fehlt, &von, &bewertetAm, &hash, &neu, &bwb); err != nil {
				t.Fatal(err)
			}
			quelle := c.a
			if c.von == c.b.id {
				quelle = c.b
			}
			bew := c.a
			if bewVon == c.b.id {
				bew = c.b
			}
			fehler := func(was string, got, want any) { t.Errorf("%s, %s: %s %v, erwartet %v", phase, c.name, was, got, want) }
			if id != c.bleibt+schub {
				fehler("bleibt Zeile", id, c.bleibt+schub)
			}
			if text != quelle.text {
				fehler("Text", text, quelle.text)
			}
			if quelle.text != "" && rang != quelle.rang {
				fehler("Rang", rang, quelle.rang)
			}
			wantMatch := fmt.Sprint(bew.match)
			if bew.match == nil {
				wantMatch = ""
			}
			if match.String != wantMatch {
				fehler("Match", match.String, wantMatch)
			}
			if bew.match != nil {
				if passt != fmt.Sprintf("passt %d", bew.id) || fehlt != fmt.Sprintf("fehlt %d", bew.id) || von != vonVon(bew) ||
					(hashVon(bew) == nil) == hash.Valid || (hash.Valid && hash.String != hashVon(bew)) {
					fehler("Bewertung (passt, fehlt, von, Hash)", []any{passt, fehlt, von, hash.String}, bew.id)
				}
				if got, want := bewertetAm.String, fmt.Sprint(bew.bewertetAm); bew.bewertetAm != nil && got != want {
					fehler("bewertet_am", got, want)
				}
				if bew.bewertetAm == nil && bewertetAm.Valid {
					fehler("bewertet_am", bewertetAm.String, nil)
				}
			}
			wantNeu := max(c.vorgem, bew.neu)
			if bew.match == nil {
				wantNeu = 0
			}
			if neu != wantNeu {
				fehler("neu_bewerten", neu, wantNeu)
			}
			if c.wantBwb != nil && (!bwb.Valid || int(bwb.Int64) != c.wantBwb) {
				fehler("match_bei_bewerbung", bwb, c.wantBwb)
			}
		}
	}
	pruefen("erster Start")
	// Zweiter Start ändert nichts.
	if err := migrieren(ctx, d); err != nil {
		t.Fatal(err)
	}
	pruefen("zweiter Start")
}

func hashVon(f fix) any {
	if f.match == nil || f.extern != nil {
		return nil
	}
	return fmt.Sprintf("hash%d", f.id)
}

func vonVon(f fix) string {
	if f.extern != nil {
		return f.extern.(string)
	}
	return fmt.Sprintf("modell %d", f.id)
}
