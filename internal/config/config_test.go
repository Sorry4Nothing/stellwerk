package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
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

func envAus(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestAPIPortBrauchtToken(t *testing.T) {
	// Ohne API-Port ist kein Token nötig.
	if _, err := Laden(envAus(nil)); err != nil {
		t.Fatalf("ohne API-Port: %v", err)
	}
	// Mit API-Port: Token fehlt, zu kurz, oder gleicher Port wie das Dashboard.
	for name, m := range map[string]map[string]string{
		"ohne Token":    {"STELLWERK_API_ADRESSE": "127.0.0.1:8081"},
		"zu kurz":       {"STELLWERK_API_ADRESSE": "127.0.0.1:8081", "STELLWERK_TOKEN": "kurz"},
		"gleicher Port": {"STELLWERK_API_ADRESSE": ":8080", "STELLWERK_TOKEN": "ein-langes-token-0123456789"},
	} {
		if _, err := Laden(envAus(m)); err == nil {
			t.Errorf("%s: Fehler erwartet", name)
		}
	}
	c, err := Laden(envAus(map[string]string{"STELLWERK_API_ADRESSE": "127.0.0.1:8081", "STELLWERK_TOKEN": "ein-langes-token-0123456789"}))
	if err != nil || c.APIAdresse != "127.0.0.1:8081" {
		t.Fatalf("gültig: %+v %v", c, err)
	}
}

func TestLadenFirmenUndZeitzone(t *testing.T) {
	c, err := Laden(func(k string) string {
		if k == "STELLWERK_FIRMEN" {
			return "firmen.yaml"
		}
		return ""
	})
	if err != nil || c.FirmenPfad != "firmen.yaml" || c.Zeitzone != "Europe/Zurich" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestLadenLokalesModell(t *testing.T) {
	// Ohne Angaben: aus, Zeitlimit mit Vorgabe.
	c, err := Laden(envAus(nil))
	if err != nil || c.LLMURL != "" || len(c.LLMModelle) != 0 || c.LLMZeitlimit != 15*time.Minute {
		t.Fatalf("Vorgaben: %+v, %v", c, err)
	}
	c, err = Laden(envAus(map[string]string{
		"STELLWERK_LLM_URL": "http://llm.example:11434", "STELLWERK_LLM_MODELLE": " gross , klein,,", "STELLWERK_LLM_ZEITLIMIT": "20m",
	}))
	if err != nil || !slices.Equal(c.LLMModelle, []string{"gross", "klein"}) || c.LLMZeitlimit != 20*time.Minute {
		t.Fatalf("gelesen: %+v, %v", c, err)
	}
	for _, z := range []string{"viel", "0s", "-5m"} {
		if _, err := Laden(envAus(map[string]string{"STELLWERK_LLM_ZEITLIMIT": z})); err == nil {
			t.Errorf("Zeitlimit %q müsste abgelehnt werden", z)
		}
	}
}

func TestLadenAlteNeu(t *testing.T) {
	for wert, soll := range map[string][2]bool{"": {}, "nein": {}, "1": {}, "ja": {true, false}, " JA ": {true, false}, "Alle": {true, true}} {
		c, err := Laden(envAus(map[string]string{"STELLWERK_LLM_ALTE_NEU": wert}))
		if err != nil || c.LLMAlteNeu != soll[0] || c.LLMExternNeu != soll[1] {
			t.Errorf("%q: %v %v %v", wert, c.LLMAlteNeu, c.LLMExternNeu, err)
		}
	}
}
