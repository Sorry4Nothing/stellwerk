package main

import (
	"bytes"
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func TestPaareLesen(t *testing.T) {
	p, err := paareLesen(" 3:95, 7:12 ")
	if err != nil || !reflect.DeepEqual(p, [][2]int64{{3, 95}, {7, 12}}) {
		t.Fatalf("paare = %v, %v", p, err)
	}
	for _, s := range []string{"", "  ", "alle", "3", "3:x", "0:5", "3:95,"} {
		if _, err := paareLesen(s); err == nil {
			t.Errorf("-paare %q hätte scheitern müssen", s)
		}
	}
}

// Beide Befehle auf einer Test-Datenbank mit erfundenen Stellen (Umgebung wie beim Server).
func TestDublettenBefehle(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "t.db")
	t.Setenv("STELLWERK_DB", pfad)
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, pfad)
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(d)
	if _, _, err := st.StelleSpeichern(ctx, model.NeueStelle{Titel: "Junior Software Engineer", Firma: "Muster AG", Ort: "Zürich", URL: "https://jobs.example.com/a"}); err != nil {
		t.Fatal(err)
	}
	// Der Gegenpart kommt direkt in die Tabelle: beim Speichern würde ihn die laufende Erkennung schon zusammenfassen.
	if _, err := d.Exec(`INSERT INTO job (dedupe_key, firma_key, titel, firma, ort, erstmals_gesehen, zuletzt_gesehen)
		VALUES ('x', 'muster', 'Junior Software Engineer 80-100% - Schwerpunkt Applikationsbetreuung …', 'Muster AG', 'Zürich', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	d.Close()

	var aus bytes.Buffer
	if err := dublettenPaare(nil, &aus); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aus.String(), "1 2 | Muster AG | Zürich | Junior Software Engineer | Junior Software Engineer 80-100% - Schwerpunkt Applikationsbetreuung … | gefunden/gefunden | -/-") {
		t.Errorf("Ausgabe:\n%s", aus.String())
	}

	aus.Reset()
	if err := dublettenZusammenfuehren(nil, &aus); err == nil {
		t.Error("ohne -paare müsste es scheitern")
	}
	if err := dublettenZusammenfuehren([]string{"-paare", "1:7"}, &aus); err == nil {
		t.Error("falsches Paar müsste scheitern")
	}
	if err := dublettenZusammenfuehren([]string{"-paare", "2:1"}, &aus); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aus.String(), "Stelle 2 in Stelle 1 aufgegangen") {
		t.Errorf("Ausgabe:\n%s", aus.String())
	}
}
