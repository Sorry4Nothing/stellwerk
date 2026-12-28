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
