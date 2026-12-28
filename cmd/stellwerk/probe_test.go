package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func TestAnschreibenProbe(t *testing.T) {
	ctx := context.Background()
	ordner := t.TempDir()
	pfad := filepath.Join(ordner, "t.db")
	d, err := db.Oeffnen(ctx, pfad)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []model.NeueStelle{
		{Titel: "Schreinerin", Firma: "Holz Beispiel AG", Ort: "Beispielstadt", Text: "Du planst mit uns. Wir planen Aufträge gemeinsam im Team.", TextRang: model.TextRangFirmenseite},
		{Titel: "Malerin", Firma: "Farbe Beispiel AG", Ort: "Beispielstadt"},
	} {
		if _, _, err := store.New(d).StelleSpeichern(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()

	var entladen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&a)
		if r.URL.Path == "/api/generate" {
			entladen = append(entladen, a.Model)
			return
		}
		satz := "Mich reizt, dass ihr Aufträge gemeinsam plant."
		if a.Model == "schwach" {
			satz = "Ich beherrsche alles, was ihr sucht."
		}
		teil := map[string]string{"beleg": "Wir planen Aufträge gemeinsam", "text": satz}
		inhalt, _ := json.Marshal(map[string]any{"beispiel": "verein", "technik": "Beispiel A", "einstieg": teil, "firmensatz": teil})
		_ = json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]string{"content": string(inhalt)}})
	}))
	defer srv.Close()

	var dateien []angaben.Datei
	for _, n := range []string{angaben.DateiBrief, angaben.DateiLebenslauf} {
		roh, err := os.ReadFile(filepath.Join("..", "..", "internal", "angaben", "testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		dateien = append(dateien, angaben.Datei{Name: n, Inhalt: roh})
	}
	a, err := angaben.Einlesen(dateien)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = db.OeffnenNurLesen(ctx, pfad); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var log, aus bytes.Buffer
	p := probe{Store: store.New(d), Angaben: a, URL: srv.URL, Modelle: []string{"gut", "schwach"}, Zeitlimit: time.Minute, Log: slog.New(slog.NewTextHandler(&log, nil))}
	if err := p.ausfuehren(ctx, []int64{1, 2}, &aus); err != nil {
		t.Fatal(err)
	}
	for _, soll := range []string{
		"## 1: Schreinerin (Holz Beispiel AG), Anrede «du»", "| | gut | schwach |",
		"| Einstieg | Mich reizt, dass ihr Aufträge gemeinsam plant. | Einstieg fehlt: Behauptet",
		"| Einstieg | Fehler: Inserat-Text fehlt | Fehler: Inserat-Text fehlt |",
	} {
		if !strings.Contains(aus.String(), soll) {
			t.Errorf("%q fehlt in:\n%s", soll, aus.String())
		}
	}
	if strings.Join(entladen, ",") != "gut,schwach" {
		t.Errorf("entladen: %v", entladen)
	}
	if strings.Contains(log.String(), "Mich reizt") || strings.Contains(log.String(), "Schreinerin") {
		t.Errorf("Inhalt im Log: %s", log.String())
	}
	if err := p.ausfuehren(ctx, []int64{9}, &aus); err == nil {
		t.Error("unbekannte Stelle ging durch")
	}
	p.Angaben.Brief = nil
	if err := p.ausfuehren(ctx, []int64{1}, &aus); err == nil {
		t.Error("ohne Angaben ging die Probe durch")
	}
}
