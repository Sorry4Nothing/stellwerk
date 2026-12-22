package firmen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaden(t *testing.T) {
	tests := []struct {
		name    string
		inhalt  string
		wantN   int
		wantErr string
	}{
		{"gültig", "firmen:\n  - name: Beispiel AG\n    ort: Musterstadt\n    karriereseite: https://karriere.beispiel.example/jobs\n", 1, ""},
		{"leer", "firmen: []\n", 0, ""},
		{"Name fehlt", "firmen:\n  - karriereseite: https://a.example/\n", 0, "name fehlt"},
		{"Adresse ohne http", "firmen:\n  - name: A\n    karriereseite: ftp://a.example/\n", 0, "http(s)"},
		{"Adresse ohne Host", "firmen:\n  - name: A\n    karriereseite: https://\n", 0, "http(s)"},
		{"Adresse fehlt", "firmen:\n  - name: A\n", 0, "http(s)"},
		{"Tippfehler im Feld", "firmen:\n  - name: A\n    karriereseit: https://a.example/\n", 0, "karriereseit"},
		{"kein YAML", "firmen: [", 0, "firmen.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pfad := filepath.Join(t.TempDir(), "firmen.yaml")
			if err := os.WriteFile(pfad, []byte(tt.inhalt), 0o600); err != nil {
				t.Fatal(err)
			}
			firmen, err := Laden(pfad)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Fehler = %v, erwartet mit %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || len(firmen) != tt.wantN {
				t.Fatalf("firmen=%v err=%v", firmen, err)
			}
		})
	}
}

func TestLadenFehlendeDatei(t *testing.T) {
	if _, err := Laden(filepath.Join(t.TempDir(), "gibt-es-nicht.yaml")); err == nil {
		t.Fatal("Fehler erwartet")
	}
}

// Die Beispieldatei im Repo muss gültig bleiben und nur .example-Adressen enthalten.
func TestBeispieldatei(t *testing.T) {
	firmen, err := Laden(filepath.Join("..", "..", "..", "firmen.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(firmen) < 5 {
		t.Fatalf("nur %d Firmen", len(firmen))
	}
	for _, f := range firmen {
		name, adresse := f.Quelle()
		if name == "" || !strings.Contains(adresse, ".example/") {
			t.Errorf("Eintrag %q: %q", name, adresse)
		}
	}
}
