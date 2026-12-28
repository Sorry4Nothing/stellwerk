package dossier

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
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
