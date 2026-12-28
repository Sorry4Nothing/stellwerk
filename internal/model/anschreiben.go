package model

import "time"

// Anrede im Anschreiben und in der Bewerbungsmail. Im Zweifel gilt «Sie».
const (
	AnredeDu  = "du"
	AnredeSie = "sie"
)

// Herkunft eines geschriebenen Teils.
const (
	TeilModell = "modell"
	TeilMCP    = "mcp"
	TeilHand   = "hand" // von Hand geändert: wird nie automatisch überschrieben
)

// Zustände eines Anschreibens.
const (
	AnschreibenLaeuft      = "laeuft"
	AnschreibenEntwurf     = "entwurf" // wartet auf die Freigabe
	AnschreibenFehler      = "fehler"  // kein PDF, siehe Grund
	AnschreibenFreigegeben = "freigegeben"
	AnschreibenVerworfen   = "verworfen"
)

// BriefFertig ist der zusammengesetzte Brief, wie die Vorlage ihn druckt.
type BriefFertig struct {
	Empfaenger []string `json:"empfaenger"`
	OrtDatum   string   `json:"ort_datum"`
	Betreff    string   `json:"betreff"`
	Anrede     string   `json:"anrede"`
	Absaetze   []string `json:"absaetze"`
	Gruss      string   `json:"gruss"`
}

// BriefTeil ist ein geschriebener Teil. Beleg ist die wörtliche Textstelle im Inserat.
type BriefTeil struct {
	Text    string `json:"text"`
	Beleg   string `json:"beleg"`
	Von     string `json:"von"`     // modell, mcp, hand; leer = fehlt
	Hinweis string `json:"hinweis"` // warum der Teil fehlt
}

// BriefTeile ist alles, was je Stelle verschieden ist. Der Rest kommt aus den Angaben.
type BriefTeile struct {
	Form       string    `json:"form"` // du oder sie
	Empfaenger []string  `json:"empfaenger"`
	Betreff    string    `json:"betreff"`
	Anrede     string    `json:"anrede"`
	Beispiel   string    `json:"beispiel"` // id aus brief.json
	Technik    string    `json:"technik"`  // aus technik_erlaubt
	Einstieg   BriefTeil `json:"einstieg"`
	Firmensatz BriefTeil `json:"firmensatz"`
	// VonHand nennt die übrigen Felder, die der Nutzer selbst gesetzt hat (form, empfaenger, betreff, anrede, beispiel, technik).
	VonHand []string `json:"von_hand"`
}

// Anschreiben ist der Stand je Stelle.
type Anschreiben struct {
	JobID          int64
	Zustand        string
	Grund          string
	Teile          BriefTeile
	Modell         string
	AngabenVersion int
	DossierVersion int // 0 = noch kein PDF
	Automatisch    bool
	Veraltet       bool
	Erstellt       time.Time
	Geaendert      time.Time
	Freigegeben    *time.Time
}

// AnschreibenKurz ist eine Zeile der Ansicht «Zur Freigabe».
type AnschreibenKurz struct {
	JobID          int64      `json:"job_id"`
	Firma          string     `json:"firma"`
	Titel          string     `json:"titel"`
	Ort            string     `json:"ort"`
	Match          *int       `json:"match"`
	Zustand        string     `json:"zustand"` // leer = noch keines
	Grund          string     `json:"grund"`
	Sperren        []string   `json:"sperren"` // was die Freigabe verhindert
	Veraltet       bool       `json:"veraltet"`
	Automatisch    bool       `json:"automatisch"`
	DossierVersion int        `json:"dossier_version"`
	Geaendert      *time.Time `json:"geaendert"`
}

// AnschreibenBereit sagt, ob Stellwerk Anschreiben erzeugen kann.
type AnschreibenBereit struct {
	Bereit bool   `json:"bereit"`
	Fehlt  string `json:"fehlt"`  // was fehlt, als Satz
	Modell bool   `json:"modell"` // lokales Modell eingerichtet
}

type AnschreibenUebersicht struct {
	AnschreibenBereit
	Heute      int               `json:"heute"` // heute selbst erzeugt
	Hoechstens int               `json:"hoechstens"`
	Stellen    []AnschreibenKurz `json:"stellen"`
}

// AnschreibenBeispiel ist ein fester Absatz zur Auswahl.
type AnschreibenBeispiel struct {
	ID   string `json:"id"`
	Wann string `json:"wann"`
	Text string `json:"text"`
}

type AnschreibenRegeln struct {
	WoerterMax           int `json:"woerter_max"`
	EinstiegWoerterMax   int `json:"einstieg_woerter_max"`
	FirmensatzWoerterMax int `json:"firmensatz_woerter_max"`
}

type AnschreibenDetail struct {
	AnschreibenKurz
	AnschreibenBereit
	InseratOK      bool                  `json:"inserat_ok"`
	Inserat        string                `json:"inserat"`
	Form           string                `json:"form"`
	Empfaenger     []string              `json:"empfaenger"`
	Betreff        string                `json:"betreff"`
	Anrede         string                `json:"anrede"`
	Beispiel       string                `json:"beispiel"`
	Beispiele      []AnschreibenBeispiel `json:"beispiele"`
	Technik        string                `json:"technik"`
	TechnikErlaubt []string              `json:"technik_erlaubt"`
	Einstieg       BriefTeil             `json:"einstieg"`
	Firmensatz     BriefTeil             `json:"firmensatz"`
	Regeln         AnschreibenRegeln     `json:"regeln"`
	Absaetze       []string              `json:"absaetze"`
	Pruefsumme     string                `json:"pruefsumme"` // leer = nichts freizugeben
	Beilagen       AnschreibenBeilagen   `json:"beilagen"`
	FreigegebenAm  *time.Time            `json:"freigegeben_am"`
}

// AnschreibenAenderung: nil heisst unverändert.
type AnschreibenAenderung struct {
	Form       *string   `json:"form"`
	Empfaenger *[]string `json:"empfaenger"`
	Betreff    *string   `json:"betreff"`
	Anrede     *string   `json:"anrede"`
	Beispiel   *string   `json:"beispiel"`
	Technik    *string   `json:"technik"`
	Einstieg   *string   `json:"einstieg"`
	Firmensatz *string   `json:"firmensatz"`
}

// SeitenPruefung sagt nach einer Änderung der Angaben, ob noch alles auf die Seiten passt.
type SeitenPruefung struct {
	Geprueft bool     `json:"geprueft"`
	Grund    string   `json:"grund"`
	ZuLang   []string `json:"zu_lang"`
}

// AnschreibenBeilagen: was das Inserat an Beilagen verlangt. Stellwerk schlägt nur vor, gewählt wird im Dashboard.
type AnschreibenBeilagen struct {
	Verlangt  bool     `json:"verlangt"`
	Stelle    string   `json:"stelle"`    // wörtliche Textstelle aus dem Inserat, leer = nichts verlangt
	Vorschlag []string `json:"vorschlag"` // passende Dateien aus der Ablage, die noch nicht gewählt sind
}
