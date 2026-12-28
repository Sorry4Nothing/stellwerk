package entwurf

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

func TestNeueAngabenMachenAnschreibenVeraltet(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	st := store.New(conn)
	q, err := st.QuelleAnlegen(ctx, "Portal", model.ArtPortal, "")
	if err != nil {
		t.Fatal(err)
	}
	j, _, err := st.StelleSpeichern(ctx, model.NeueStelle{QuelleID: q.ID, Titel: "Schreinerin", Firma: "Muster AG", URL: "https://muster.example/1"})
	if err != nil {
		t.Fatal(err)
	}
	roh, err := os.ReadFile(filepath.Join("..", "angaben", "testdata", angaben.DateiLebenslauf))
	if err != nil {
		t.Fatal(err)
	}
	neu, err := angaben.Einlesen([]angaben.Datei{{Name: angaben.DateiLebenslauf, Inhalt: roh}})
	if err != nil {
		t.Fatal(err)
	}
	d := Neu(Teile{Store: st, Angaben: angaben.NeuerSpeicher(t.TempDir())})
	a, _, err := d.AngabenSpeichern(ctx, -1, neu)
	if err != nil || a.Version != 1 {
		t.Fatalf("%+v %v", a.Version, err)
	}
	if err := st.AnschreibenSpeichern(ctx, model.Anschreiben{JobID: j.ID, Zustand: model.AnschreibenEntwurf, AngabenVersion: 1, DossierVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.AngabenSpeichern(ctx, 1, neu); err != nil {
		t.Fatal(err)
	}
	if b, err := st.AnschreibenLesen(ctx, j.ID); err != nil || !b.Veraltet {
		t.Errorf("nicht als veraltet markiert: %+v %v", b, err)
	}
	if _, _, err := d.AngabenSpeichern(ctx, 1, neu); !errors.Is(err, angaben.ErrVeraltet) {
		t.Errorf("Änderung an einer alten Fassung: %v", err)
	}
}

type drucker struct{ fehler error }

func (d drucker) Erzeugen(context.Context, angaben.Lebenslauf, *model.BriefFertig, []byte) (vorlage.Dateien, error) {
	return vorlage.Dateien{}, d.fehler
}

func TestSeitenPruefung(t *testing.T) {
	var foto bytes.Buffer
	if err := png.Encode(&foto, image.NewRGBA(image.Rect(0, 0, 200, 200))); err != nil {
		t.Fatal(err)
	}
	a := angaben.Angaben{Lebenslauf: &angaben.Lebenslauf{}, Foto: foto.Bytes()}
	for _, f := range []struct {
		name     string
		drucker  Drucker
		geprueft bool
		zuLang   int
	}{
		{"nicht eingerichtet", nil, false, 0},
		{"passt", drucker{}, true, 0},
		{"zu lang", drucker{&vorlage.ZuLang{Saetze: []string{"Lebenslauf, Seite 1: zu lang"}}}, true, 1},
		{"nicht erreichbar", drucker{&vorlage.NichtErreichbar{Grund: "Der Browser-Dienst antwortet nicht."}}, false, 0},
		{"anderer Fehler", drucker{errors.New("x")}, false, 0},
	} {
		s := Neu(Teile{Drucker: f.drucker}).seiten(context.Background(), a)
		if s.Geprueft != f.geprueft || len(s.ZuLang) != f.zuLang || !s.Geprueft && s.Grund == "" {
			t.Errorf("%s: %+v", f.name, s)
		}
	}
}
