package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Das wirksame Mindestpensum (hier aus dem Suchprofil) kommt auch im Vergleich bis in die Anfrage.
func TestVergleichenNimmtMindestpensum(t *testing.T) {
	var anfragen strings.Builder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(&anfragen, r.Body)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	ordner := t.TempDir()
	profil, datei := filepath.Join(ordner, "profil.md"), filepath.Join(ordner, "t.db")
	if err := os.WriteFile(profil, []byte("## K.o.\n- Pensum unter 70 %\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := db.Oeffnen(context.Background(), datei)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = store.New(d).StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: "Webentwickler", Firma: "Muster AG", Ort: "Beispielstadt", PensumMin: 40, PensumMax: 60, Text: "Text"})
	d.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("STELLWERK_LLM_URL", srv.URL)
	t.Setenv("STELLWERK_LLM_MODELLE", "gross")
	t.Setenv("STELLWERK_DB", datei)
	t.Setenv("STELLWERK_PROFIL", profil)
	t.Setenv("STELLWERK_CONFIG", filepath.Join("..", "..", "config.example.yaml"))
	if err := vergleichen(slog.New(slog.NewTextHandler(io.Discard, nil)), []string{"-stellen", "1"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(anfragen.String(), "Pensum zu tief: höchstens 60 %, gesucht sind mindestens 70 %") {
		t.Fatalf("Mindestpensum fehlt in der Anfrage: %s", anfragen.String())
	}
}

func TestIdsUndErwartetLesen(t *testing.T) {
	ids, err := idsLesen(" 1, 5,16 ")
	if err != nil || !reflect.DeepEqual(ids, []int64{1, 5, 16}) {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	soll, err := erwartetLesen("1=91, 5=80", ids)
	if err != nil || !reflect.DeepEqual(soll, map[int64]int{1: 91, 5: 80}) {
		t.Fatalf("erwartet = %v, %v", soll, err)
	}
	for _, s := range []string{"", "x", "0", "-3"} {
		if _, err := idsLesen(s); err == nil {
			t.Errorf("-stellen %q hätte scheitern müssen", s)
		}
	}
	for _, s := range []string{"1", "1=101", "1=x", "2=50"} {
		if _, err := erwartetLesen(s, []int64{1}); err == nil {
			t.Errorf("-erwartet %q hätte scheitern müssen", s)
		}
	}
}
