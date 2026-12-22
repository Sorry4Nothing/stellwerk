// Paket config liest die Einstellungen: Umgebungsvariablen für Betrieb und
// Geheimnisse, config.yaml für Suchbegriffe und Filterregeln.
package config

import (
	"errors"
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"
)

// MinTokenLaenge ist die kürzeste erlaubte Länge des API-Tokens.
const MinTokenLaenge = 16

// Config ist die ganze Konfiguration des Programms.
type Config struct {
	Adresse        string // Dashboard-Port, z. B. ":8080": Oberfläche und API ohne Token, nur Heimnetz/Tailscale
	APIAdresse     string // API-Port mit Token für den MCP-Server, leer = aus. Nicht nach aussen veröffentlichen
	DBPfad         string // Pfad zur SQLite-Datei
	Token          string // Zugangstoken des API-Ports, nur aus der Umgebung; Pflicht, wenn APIAdresse gesetzt ist
	DatenOrdner    string // Ordner für Dossiers (Word, PDF)
	FirmenPfad     string // Liste der Firmen mit Karriereseiten (firmen.yaml, persönlich), optional
	Zeitzone       string // Zeitzone der Suchzeiten
	BackupOrdner   string // Ordner für die täglichen Sicherungen der Datenbank
	ProfilPfad     string // Suchprofil (Markdown, persönlich, ausserhalb von Git), optional
	StammdatenPfad string // Stammdaten (Markdown, persönlich), optional
	GeoURL         string // Adressdienst (Nominatim), leer = openstreetmap.org; für einen eigenen Server oder Tests
	OverpassURL    string // Overpass-Dienst für die Firmenliste, leer = overpass-api.de; für einen Spiegel, wenn der öffentliche Dienst überlastet ist, oder für Tests
	AdzunaID       string // Adzuna-API (Schweiz): App-ID, nur aus der Umgebung; leer = Quelle aus
	AdzunaKey      string // Adzuna-API: Schlüssel, nur aus der Umgebung, nie loggen
	BraveKey       string // Brave Search API: Schlüssel, nur aus der Umgebung, nie loggen; leer = Websuche aus
	Datei          Datei  // Inhalt der config.yaml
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
		ProfilPfad:     env("STELLWERK_PROFIL"),
		StammdatenPfad: env("STELLWERK_STAMMDATEN"),
		GeoURL:         env("STELLWERK_GEO_URL"),
		OverpassURL:    env("STELLWERK_OVERPASS_URL"),
		AdzunaID:       env("ADZUNA_APP_ID"),
		AdzunaKey:      env("ADZUNA_APP_KEY"),
		BraveKey:       env("BRAVE_API_KEY"),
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
