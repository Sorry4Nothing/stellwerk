package model

import "time"

// Zustände eines Versands in der Datenbank. «frage_offen» gibt es nur in der Anzeige.
const (
	VersandEntwurf        = "entwurf"
	VersandFrageOffen     = "frage_offen"
	VersandBereit         = "bereit"
	VersandGeplant        = "geplant"
	VersandLaeuft         = "laeuft"
	VersandVerschickt     = "verschickt"
	VersandVonHand        = "von_hand"
	VersandFehlgeschlagen = "fehlgeschlagen"
	VersandUnklar         = "unklar"
	VersandVerpasst       = "verpasst"
)

// Betriebsarten des Versands (STELLWERK_VERSAND).
const (
	VersandAus  = "aus"
	VersandTest = "test" // alles nur an die eigene Adresse
	VersandEin  = "ein"
)

// Versand ist die geprüfte Bewerbung einer Stelle und ihr Weg nach draussen.
type Versand struct {
	ID             int64
	JobID          int64
	Zustand        string
	Grund          string
	Empfaenger     string
	Betreff        string
	Text           string
	DossierVersion int
	Beilagen       []string
	DateiName      string
	DateiPfad      string // relativ zum Datenordner
	DateiGroesse   int64
	DateiHash      string
	QuelleHash     string
	Pruefsumme     string
	Art            string // WegMail oder WegFormular
	Formular       string // freigegebener Auftrag als JSON, nur beim Formular
	Modus          string
	Zeitpunkt      *time.Time
	MessageID      string
	Begonnen       *time.Time
	VerschicktAm   *time.Time
	TestAm         *time.Time
}

// VersandKurz ist der Stand einer Bewerbung, wie ihn Listen zeigen.
type VersandKurz struct {
	Stand        string     `json:"stand"`
	Grund        string     `json:"grund"`
	Zeitpunkt    *time.Time `json:"zeitpunkt"`
	VerschicktAm *time.Time `json:"verschickt_am"`
	TestAm       *time.Time `json:"test_am"`
	Empfaenger   string     `json:"empfaenger"` // leer, solange nicht geprüft
	Pruefsumme   string     `json:"pruefsumme"` // leer, solange nicht geprüft
}

// VersandDatei ist die eingefrorene PDF.
type VersandDatei struct {
	Name     string   `json:"name"`
	Groesse  int64    `json:"groesse"`
	Gross    bool     `json:"gross"`
	Beilagen []string `json:"beilagen"`
}

// VersandDetail ist alles für die Prüfansicht.
type VersandDetail struct {
	VersandKurz
	Modus          string           `json:"modus"`
	Eingerichtet   bool             `json:"eingerichtet"` // Mail-Server oder Browser-Dienst, je nach Weg
	Weg            Bewerbungsweg    `json:"weg"`
	Formular       *FormularAnzeige `json:"formular"` // nur wenn die Firma ein Online-Formular hat
	WegBestaetigt  bool             `json:"weg_bestaetigt"`
	Betreff        string           `json:"betreff"`
	Text           string           `json:"text"`
	DossierVersion int              `json:"dossier_version"` // 0 = noch keine PDF erzeugt
	Datei          *VersandDatei    `json:"datei"`
	Link           string           `json:"link"`
}

// VersandMonat ist der Monatsstand.
type VersandMonat struct {
	Modus        string `json:"modus"`
	Eingerichtet bool   `json:"eingerichtet"`
	Monat        string `json:"monat"` // JJJJ-MM
	Verschickt   int    `json:"verschickt"`
	Ziel         int    `json:"ziel"` // 0 = keines gesetzt
	// Nachweis der Arbeitsbemühungen: nil = ausgeschaltet.
	Nachweis *NachweisStand `json:"nachweis"`
	// Vormonat ist gesetzt, solange seine Frist läuft und noch nicht alles im Job-Room steht.
	Vormonat *NachweisStand `json:"vormonat"`
}

// Freigabe nennt eine geprüfte Bewerbung und die Prüfsumme dessen, was der Nutzer gesehen hat.
type Freigabe struct {
	JobID      int64  `json:"job_id"`
	Pruefsumme string `json:"pruefsumme"`
}

// FreigabeErgebnis sagt je Bewerbung, ob die Freigabe gilt.
type FreigabeErgebnis struct {
	JobID  int64  `json:"job_id"`
	OK     bool   `json:"ok"`
	Fehler string `json:"fehler"`
}
