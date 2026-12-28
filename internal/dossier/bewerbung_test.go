package dossier

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestBewerbungZusammenfuegen(t *testing.T) {
	d, _, jobID, _ := aufbau(t)
	ctx := context.Background()
	if _, err := d.TextAblegen(ctx, jobID, gueltigerText); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Erzeugen(ctx, jobID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Datei(ctx, jobID, 1, "bewerbung-pdf"); !errors.Is(err, model.ErrNichtErzeugt) {
		t.Fatalf("vor dem Zusammenfügen: %v", err)
	}
	var args []string
	d.WithBeilagen(func(_ context.Context, _ int64, ziel string) ([]string, error) {
		p := filepath.Join(ziel, "Zeugnis.pdf")
		return []string{p}, os.WriteFile(p, []byte("z"), 0o600)
	}).WithBefehl(func(_ context.Context, a ...string) error {
		args = a
		return os.WriteFile(a[slices.Index(a, "--ziel")+1], make([]byte, model.GrosseBewerbung), 0o600)
	})
	b, err := d.Bewerbung(ctx, jobID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Gross || b.Groesse != model.GrosseBewerbung || len(b.SHA256) != 64 || !slices.Equal(b.Beilagen, []string{"Zeugnis.pdf"}) {
		t.Errorf("Ergebnis: %+v", b)
	}
	if n := len(args); filepath.Base(args[n-2]) != "gesamt.pdf" || filepath.Base(args[n-1]) != "Zeugnis.pdf" {
		t.Errorf("Reihenfolge: %v", args)
	}
	pfad, err := d.Datei(ctx, jobID, 1, "bewerbung-pdf")
	if err != nil {
		t.Fatal(err)
	}
	// Quelle ist gleich, solange nichts ändert, und anders, sobald eine Beilage andere Bytes hat.
	if q, err := d.Quelle(ctx, jobID, 1); err != nil || q != b.Quelle {
		t.Errorf("Quelle: %q statt %q, %v", q, b.Quelle, err)
	}
	d.WithBeilagen(func(_ context.Context, _ int64, ziel string) ([]string, error) {
		p := filepath.Join(ziel, "Zeugnis.pdf")
		return []string{p}, os.WriteFile(p, []byte("anders"), 0o600)
	})
	if q, _ := d.Quelle(ctx, jobID, 1); q == b.Quelle {
		t.Error("geänderte Beilage nicht erkannt")
	}
	// Scheitert der nächste Versuch, bleibt die fertige Datei und nichts Halbes zurück.
	d.WithBefehl(func(context.Context, ...string) error { return errors.New("kaputt") })
	if _, err := d.Bewerbung(ctx, jobID, 1); err == nil {
		t.Error("Fehler erwartet")
	}
	reste, _ := filepath.Glob(filepath.Join(filepath.Dir(pfad), "tmp-*"))
	if info, err := os.Stat(pfad); err != nil || info.Size() != model.GrosseBewerbung || len(reste) != 0 {
		t.Errorf("nach dem Fehler: %v, Reste %v", err, reste)
	}
	// Neu erzeugtes Dossier: die alte Bewerbung gilt nicht mehr.
	d.WithBefehl(attrappe(new([][]string), nil))
	if _, err := d.Erzeugen(ctx, jobID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Datei(ctx, jobID, 1, "bewerbung-pdf"); !errors.Is(err, model.ErrNichtErzeugt) {
		t.Errorf("alte Bewerbung noch da: %v", err)
	}
}
