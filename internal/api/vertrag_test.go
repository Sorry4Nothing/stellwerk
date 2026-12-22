package api

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Jede Route aus openapi.yaml muss es im Server geben (kein 405, kein «Route unbekannt»).
func TestRoutenStehenInOpenAPI(t *testing.T) {
	roh, err := os.ReadFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(roh, &spec); err != nil {
		t.Fatal(err)
	}
	u := neueUmgebung(t, nil)
	methoden := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}
	n := 0
	for pfad, ops := range spec.Paths {
		url := "/api/v1" + strings.NewReplacer("{id}", "1", "{version}", "1", "{format}", "pdf").Replace(pfad)
		for m := range ops {
			if !methoden[m] {
				continue
			}
			n++
			if m == "delete" {
				t.Errorf("%s: DELETE darf es nicht geben", pfad)
			}
			rec := u.anfrage(strings.ToUpper(m), url, "")
			if rec.Code == http.StatusMethodNotAllowed || strings.Contains(rec.Body.String(), "Route unbekannt") {
				t.Errorf("%s %s steht in openapi.yaml, fehlt aber im Server (%d)", strings.ToUpper(m), pfad, rec.Code)
			}
		}
	}
	if n < 15 {
		t.Fatalf("nur %d Operationen gefunden, Datei gelesen?", n)
	}
}
