// Paket config liest die Einstellungen: Umgebungsvariablen für Betrieb und
// Geheimnisse, config.yaml für Suchbegriffe und Filterregeln.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// MinTokenLaenge ist die kürzeste erlaubte Länge des API-Tokens.
const MinTokenLaenge = 16

// Config ist die ganze Konfiguration des Programms.
type Config struct {
	Adresse        string  // Dashboard-Port, z. B. ":8080": Oberfläche und API ohne Token, nur Heimnetz/Tailscale
	APIAdresse     string  // API-Port mit Token für den MCP-Server, leer = aus. Nicht nach aussen veröffentlichen
	DBPfad         string  // Pfad zur SQLite-Datei
	Token          string  // Zugangstoken des API-Ports, nur aus der Umgebung; Pflicht, wenn APIAdresse gesetzt ist
	DatenOrdner    string  // Ordner für Dossiers (Word, PDF)
	FirmenPfad     string  // Liste der Firmen mit Karriereseiten (firmen.yaml, persönlich), optional
	Zeitzone       string  // Zeitzone der Suchzeiten
	BackupOrdner   string  // Ordner für die täglichen Sicherungen der Datenbank
	Ablage         string  // STELLWERK_ABLAGE: eingebundener Ordner (z. B. NAS) für Kopien und Beilagen, leer = aus
	ProfilPfad     string  // Suchprofil (Markdown, persönlich, ausserhalb von Git), optional
	StammdatenPfad string  // Stammdaten (Markdown, persönlich), optional
	GeoURL         string  // Adressdienst (Nominatim), leer = openstreetmap.org; für einen eigenen Server oder Tests
	OverpassURL    string  // Overpass-Dienst für die Firmenliste, leer = overpass-api.de; für einen Spiegel, wenn der öffentliche Dienst überlastet ist, oder für Tests
	AdzunaID       string  // Adzuna-API (Schweiz): App-ID, nur aus der Umgebung; leer = Quelle aus
	AdzunaKey      string  // Adzuna-API: Schlüssel, nur aus der Umgebung, nie loggen
	Mail           Mail    // Postfach für die Job-Mails (#87), nur aus der Umgebung
	Versand        Versand // Bewerbungen per Mail (#132), Vorgabe aus
	Browser        Browser // Browser-Dienst für Online-Formulare (#133), leer = aus
	Datei          Datei   // Inhalt der config.yaml

	// Lokales Modell für die Bewertung (Ollama im Heimnetz), optional. Ohne Adresse oder ohne Modelle bleibt die Bewertung aus.
	LLMURL          string        // STELLWERK_LLM_URL, nur http oder https
	LLMModelle      []string      // STELLWERK_LLM_MODELLE, nach Vorzug: das grösste zuerst, bei zu wenig Speicher kommt das nächste
	LLMZeitlimit    time.Duration // STELLWERK_LLM_ZEITLIMIT je Stelle, Vorgabe 15m
	BewertungPrompt string        // STELLWERK_BEWERTUNG_PROMPT: persönliche Prompt-Datei, leer = neutraler Standard
	LLMAlteNeu      bool          // STELLWERK_LLM_ALTE_NEU=ja oder alle: Modell-Bewertungen ohne Fingerabdruck einmal neu bewerten, Vorgabe aus
	LLMExternNeu    bool          // STELLWERK_LLM_ALTE_NEU=alle: auch von aussen gesetzte Bewertungen überschreiben, Vorgabe aus
}

// Datei ist der Inhalt von config.yaml: nichts Geheimes, darf ins Repo (als Beispiel).
type Datei struct {
	Suche     Suche     `yaml:"suche"`
	Lauf      Lauf      `yaml:"lauf"`
	Vorfilter Vorfilter `yaml:"vorfilter"`
}

// Lauf bestimmt, wann gesucht wird.
type Lauf struct {
	Zeiten []string `yaml:"zeiten"` // Uhrzeiten HH:MM; leer = 06:00, 10:00, 14:00 und 18:00
}

// Suche steuert, wonach die Adapter suchen.
type Suche struct {
	Begriffe []string `yaml:"begriffe"`
	Orte     []string `yaml:"orte"`
}

// Vorfilter sind die groben Regeln, die klar Unpassendes aussortieren.
type Vorfilter struct {
	KoTitel    []string `yaml:"ko_titel"`   // Wörter im Titel, die ausschliessen
	MinPensum  int      `yaml:"min_pensum"` // Prozent; darunter wird aussortiert
	Regionen   []string `yaml:"regionen"`   // erlaubte Orte; leer = alle
	Stichworte []string `yaml:"stichworte"` // mindestens eines sollte vorkommen
	ITTitel    []string `yaml:"it_titel"`   // IT-Begriffe im Titel: ohne Stichwort «Vorbehalt» statt «aus»; leer = Vorgabe im Code
}

// Laden liest die Umgebung und, falls vorhanden, die YAML-Datei.
// Fehlt STELLWERK_CONFIG, bleibt die Dateikonfiguration leer.
func Laden(env func(string) string) (Config, error) {
	c := Config{
		Adresse:        vorgabe(env("STELLWERK_ADDR"), ":8080"),
		APIAdresse:     env("STELLWERK_API_ADRESSE"),
		DBPfad:         vorgabe(env("STELLWERK_DB"), "data/stellwerk.db"),
		Token:          env("STELLWERK_TOKEN"),
		DatenOrdner:    vorgabe(env("STELLWERK_DATEN"), "data/dossiers"),
		FirmenPfad:     env("STELLWERK_FIRMEN"),
		Zeitzone:       vorgabe(env("STELLWERK_TZ"), "Europe/Zurich"),
		BackupOrdner:   vorgabe(env("STELLWERK_BACKUP"), "data/backup"),
		Ablage:         strings.TrimSpace(env("STELLWERK_ABLAGE")),
		ProfilPfad:     env("STELLWERK_PROFIL"),
		StammdatenPfad: env("STELLWERK_STAMMDATEN"),
		GeoURL:         env("STELLWERK_GEO_URL"),
		OverpassURL:    env("STELLWERK_OVERPASS_URL"),
		AdzunaID:       env("ADZUNA_APP_ID"),
		AdzunaKey:      env("ADZUNA_APP_KEY"),
	}
	c.LLMURL = env("STELLWERK_LLM_URL")
	c.BewertungPrompt = env("STELLWERK_BEWERTUNG_PROMPT")
	alteNeu := strings.ToLower(strings.TrimSpace(env("STELLWERK_LLM_ALTE_NEU")))
	c.LLMExternNeu = alteNeu == "alle"
	c.LLMAlteNeu = alteNeu == "ja" || c.LLMExternNeu
	for _, m := range strings.Split(env("STELLWERK_LLM_MODELLE"), ",") {
		if m = strings.TrimSpace(m); m != "" {
			c.LLMModelle = append(c.LLMModelle, m)
		}
	}
	c.LLMZeitlimit = 15 * time.Minute
	if z := env("STELLWERK_LLM_ZEITLIMIT"); z != "" {
		d, err := time.ParseDuration(z)
		if err != nil || d <= 0 {
			return c, fmt.Errorf("STELLWERK_LLM_ZEITLIMIT %q ungültig, erwartet eine Dauer wie 15m", z)
		}
		c.LLMZeitlimit = d
	}
	c.Mail = mailLaden(env)
	var err error
	if c.Versand, err = versandLaden(env, c.Mail); err != nil {
		return c, err
	}
	if c.Browser, err = browserLaden(env); err != nil {
		return c, err
	}
	if c.APIAdresse != "" {
		if c.APIAdresse == c.Adresse {
			return c, errors.New("STELLWERK_API_ADRESSE muss ein anderer Port sein als STELLWERK_ADDR")
		}
		// Der API-Port verlangt ein Token; ohne langes Token startet er nicht (SR-54).
		if len(c.Token) < MinTokenLaenge {
			return c, fmt.Errorf("STELLWERK_TOKEN fehlt oder ist kürzer als %d Zeichen (nötig, weil STELLWERK_API_ADRESSE gesetzt ist)", MinTokenLaenge)
		}
	}
	if pfad := env("STELLWERK_CONFIG"); pfad != "" {
		roh, err := os.ReadFile(pfad)
		if err != nil {
			return c, fmt.Errorf("config lesen: %w", err)
		}
		if err := yaml.Unmarshal(roh, &c.Datei); err != nil {
			return c, fmt.Errorf("config parsen: %w", err)
		}
	}
	return c, nil
}

func vorgabe(wert, standard string) string {
	if wert == "" {
		return standard
	}
	return wert
}
