package model

import "time"

// Zustände des Online-Formulars einer Stelle. "" = noch nie ausgefüllt.
const (
	FormularLaeuft  = "laeuft"
	FormularFragen  = "fragen"
	FormularBereit  = "bereit"
	FormularVonHand = "von_hand"
	FormularFehler  = "fehler"
)

// FormularFeld ist ein Feld aus dem Formular der Firma. Beschriftung, Optionen und Link sind fremder Inhalt.
type FormularFeld struct {
	ID           string   `json:"id"`
	Schritt      int      `json:"schritt"`
	Beschriftung string   `json:"beschriftung"`
	Art          string   `json:"art"` // text, datum, auswahl, radio, haken, datei
	Pflicht      bool     `json:"pflicht"`
	Optionen     []string `json:"optionen"`
	Wert         string   `json:"wert"`
	Quelle       string   `json:"quelle"` // antwort, regel, zuordnung, datei, offen
	Einwilligung bool     `json:"einwilligung"`
	Link         string   `json:"link"`
	Schluessel   string   `json:"schluessel"` // darunter lässt sich eine Antwort merken, leer = nicht
}

// FormularDatei ist eine eingefrorene Datei für das Formular.
type FormularDatei struct {
	Art    string `json:"art"` // gesamt, anschreiben, lebenslauf, beilage
	Name   string `json:"name"`
	Typ    string `json:"typ"`
	Datei  string `json:"datei"` // Name im eingefrorenen Ordner
	SHA256 string `json:"sha256"`
}

// FormularAuftrag ist alles, was der Browser-Dienst für eine Stelle bekommt, dazu der Stand der Unterlagen dahinter.
type FormularAuftrag struct {
	URL            string            `json:"url"`
	Hosts          []string          `json:"hosts"`
	Angaben        map[string]string `json:"angaben"`
	Zuordnung      map[string]string `json:"zuordnung"`
	Antworten      map[string]string `json:"antworten"`
	Einwilligungen map[string]bool   `json:"einwilligungen"`
	Dateien        []FormularDatei   `json:"dateien"`

	DossierVersion int      `json:"dossier_version"`
	Beilagen       []string `json:"beilagen"`
	DateiName      string   `json:"datei_name"`
	DateiPfad      string   `json:"datei_pfad"`
	DateiGroesse   int64    `json:"datei_groesse"`
	DateiHash      string   `json:"datei_hash"`
	QuelleHash     string   `json:"quelle_hash"`
}

// FormularFreigabe ist, was der Nutzer freigibt: der Auftrag und der Fingerabdruck des ausgefüllten Formulars.
type FormularFreigabe struct {
	Auftrag       FormularAuftrag `json:"auftrag"`
	Fingerabdruck string          `json:"fingerabdruck"`
}

// Formular ist der letzte Durchgang einer Stelle.
type Formular struct {
	ID            int64
	JobID         int64
	Zustand       string
	Grund         string
	Auftrag       FormularAuftrag
	Felder        []FormularFeld
	Fingerabdruck string
	Bilder        int
	Belege        int
	GeprueftAm    *time.Time
}

// FormularEingabe sind die Angaben des Nutzers zu einem Durchgang, je nach Feld-ID.
type FormularEingabe struct {
	Antworten         map[string]string `json:"antworten"`
	Einwilligungen    map[string]bool   `json:"einwilligungen"`
	Merken            []string          `json:"merken"`
	AdresseBestaetigt bool              `json:"adresse_bestaetigt"`
}

// FormularFeldAnzeige ist ein Feld für die Prüfansicht.
type FormularFeldAnzeige struct {
	FormularFeld
	Merkbar bool `json:"merkbar"`
	Gemerkt bool `json:"gemerkt"`
}

// FormularAnzeige ist das Formular für die Prüfansicht.
type FormularAnzeige struct {
	Pruefbar   bool                  `json:"pruefbar"` // Browser-Dienst eingerichtet und Versand nicht aus
	Zustand    string                `json:"zustand"`
	Grund      string                `json:"grund"`
	GeprueftAm *time.Time            `json:"geprueft_am"`
	Felder     []FormularFeldAnzeige `json:"felder"`
	Bilder     []string              `json:"bilder"`
	Belege     []string              `json:"belege"`
	Pruefsumme string                `json:"pruefsumme"`
}
