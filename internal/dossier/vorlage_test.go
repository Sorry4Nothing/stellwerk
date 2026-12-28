package dossier

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

func TestFertigeFassungBleibtUnveraendert(t *testing.T) {
	ctx := context.Background()
	d, _, id, aufrufe := aufbau(t)
	dos, err := d.Fertig(ctx, id, `{"person":{"name":"Alex Muster"}}`, vorlage.Dateien{Anschreiben: []byte("a"), Lebenslauf: []byte("l"), Bewerbung: []byte("b"), Einspaltig: []byte("e")})
	if err != nil || dos.Word {
		t.Fatalf("%+v %v", dos, err)
	}
	for format, inhalt := range map[string]string{"pdf": "b", "anschreiben-pdf": "a", "lebenslauf-pdf": "l", "einspaltig-pdf": "e"} {
		pfad, err := d.Datei(ctx, id, dos.Version, format)
		if err != nil {
			t.Fatal(format, err)
		}
		if b, _ := os.ReadFile(pfad); string(b) != inhalt {
			t.Errorf("%s: %q", format, b)
		}
	}
	if _, err := d.Datei(ctx, id, dos.Version, "docx"); !errors.Is(err, model.ErrNichtErzeugt) {
		t.Errorf("Word aus der eigenen Vorlage: %v", err)
	}
	vorher := len(*aufrufe)
	if _, err := d.Erzeugen(ctx, id, dos.Version); err != nil || len(*aufrufe) != vorher {
		t.Errorf("nochmals erzeugt: %v", err)
	}
}

// Lassen sich die Dateien nicht eintragen, darf keine leere Version als neueste stehen bleiben.
func TestFertigGescheitertLaesstKeineVersion(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := store.New(conn)
	q, err := s.QuelleAnlegen(ctx, "Muster-Portal", model.ArtPortal, "")
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := s.StelleSpeichern(ctx, model.NeueStelle{QuelleID: q.ID, Titel: "Beispiel", Firma: "Muster AG", URL: "https://muster.example/1"})
	if err != nil {
		t.Fatal(err)
	}
	d := Neu(s, t.TempDir())
	fertig := func() (model.Dossier, error) {
		return d.Fertig(ctx, job.ID, `{}`, vorlage.Dateien{Lebenslauf: []byte("l")})
	}
	if _, err := fertig(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TRIGGER stoerung BEFORE UPDATE ON dossier BEGIN SELECT RAISE(ABORT, 'gestört'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := fertig(); err == nil {
		t.Fatal("kein Fehler")
	}
	if alle, err := s.Dossiers(ctx, job.ID); err != nil || len(alle) != 1 || alle[0].Version != 1 || alle[0].PDFPfad == "" {
		t.Fatalf("%+v %v", alle, err)
	}
	if _, err := conn.Exec(`DROP TRIGGER stoerung`); err != nil {
		t.Fatal(err)
	}
	if dos, err := fertig(); err != nil || dos.Version != 2 || dos.PDFPfad == "" {
		t.Fatalf("nächster Versuch: %+v %v", dos, err)
	}
}
