package model

// Arten des Bewerbungswegs.
const (
	WegMail     = "mail"
	WegFormular = "formular"
	WegKeiner   = "keiner" // gesucht und nichts gefunden: von Hand nötig
)

// Bewerbungsweg sagt, wohin eine Bewerbung geht und woher Stellwerk das weiss.
type Bewerbungsweg struct {
	Art        string `json:"art"`         // "", "mail", "formular" oder "keiner"
	Adresse    string `json:"adresse"`     // Mail-Adresse oder https-Adresse des Formulars
	Fundstelle string `json:"fundstelle"`  // Adresse der Seite oder «Inserat», wo die Angabe steht
	AusInserat bool   `json:"aus_inserat"` // false: allgemeine Adresse der Firma, nicht aus dem Inserat
}
