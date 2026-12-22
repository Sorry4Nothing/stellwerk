package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLadenVorgaben(t *testing.T) {
	c, err := Laden(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if c.Adresse != ":8080" || c.DBPfad != "data/stellwerk.db" {
		t.Fatalf("falsche Vorgaben: %+v", c)
	}
}

func TestLadenYAML(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.yaml")
	yaml := "suche:\n  begriffe: [support]\n  orte: [Teststadt]\nvorfilter:\n  min_pensum: 80\n"
	if err := os.WriteFile(pfad, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		if k == "STELLWERK_CONFIG" {
			return pfad
		}
		return ""
	}
	c, err := Laden(env)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Datei.Suche.Begriffe) != 1 || c.Datei.Vorfilter.MinPensum != 80 {
		t.Fatalf("falsch gelesen: %+v", c.Datei)
	}
}

func TestLadenFehlendeDatei(t *testing.T) {
	_, err := Laden(func(k string) string {
		if k == "STELLWERK_CONFIG" {
			return "/gibt/es/nicht.yaml"
		}
		return ""
	})
	if err == nil {
		t.Fatal("Fehler erwartet")
	}
}
