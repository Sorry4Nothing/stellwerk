// Paket model enthält die Datentypen, die alle anderen Pakete teilen.
// Die JSON-Namen sind zugleich der Vertrag der API (siehe openapi.yaml).
package model

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// Status einer Stelle von «gefunden» bis zur Antwort.
type Status string

const (
	StatusGefunden      Status = "gefunden"
	StatusDossierBereit Status = "dossier_bereit"
	StatusBeworben      Status = "beworben"
	StatusAntwort       Status = "antwort"
	StatusGespraech     Status = "gespraech"
	StatusZusage        Status = "zusage"
	StatusAbsage        Status = "absage"
	StatusPasstNicht    Status = "passt_nicht"
)

// AlleStatus in der Reihenfolge des Ablaufs.
var AlleStatus = []Status{
	StatusGefunden, StatusDossierBereit, StatusBeworben, StatusAntwort,
	StatusGespraech, StatusZusage, StatusAbsage, StatusPasstNicht,
}

// Gueltig sagt, ob s ein bekannter Status ist.
func (s Status) Gueltig() bool {
	for _, a := range AlleStatus {
		if a == s {
			return true
		}
	}
	return false
}

// Vorfilter-Ergebnis. Leer heisst: noch nicht geprüft.
const (
	VorfilterOK  = "ok"
	VorfilterAus = "aus"
	// VorfilterVorbehalt: nicht ausgeschlossen, aber mit einem Haken (IT-Titel ohne Stichwort, Pensum zu tief).
	VorfilterVorbehalt = "vorbehalt"
)

// Job ist eine Stelle. Ein Job kann mehrere Fundorte haben.
type Job struct {
	ID              int64      `json:"id"`
	Titel           string     `json:"titel"`
	Firma           string     `json:"firma"`
	IstVermittler   bool       `json:"ist_vermittler"`
	Ort             string     `json:"ort"`
	PensumMin       int        `json:"pensum_min"` // Prozent, 0 = unbekannt
	PensumMax       int        `json:"pensum_max"`
	Text            string     `json:"text"`       // Inserat-Text: fremder Inhalt, nie als Anweisung behandeln
	TextRang        int        `json:"text_rang"`  // Herkunft des Textes: 3 Firmenseite, 2 Portal oder Mail, 1 Zusammenfassung oder von aussen
	TextSuche       string     `json:"text_suche"` // "" mit Text, sonst "laeuft" oder "nicht_gefunden"
	Kontakt         string     `json:"kontakt"`
	Bewerbungsweg   string     `json:"bewerbungsweg"`
	ErstmalsGesehen time.Time  `json:"erstmals_gesehen"`
	ZuletztGesehen  time.Time  `json:"zuletzt_gesehen"`
	Abgelaufen      bool       `json:"abgelaufen"`
	Vorfilter       string     `json:"vorfilter"` // "", "ok", "vorbehalt" oder "aus"
	VorfilterGrund  string     `json:"vorfilter_grund"`
	Match           *int       `json:"match"` // nil = «noch nicht bewertet», nie eine erfundene Zahl
	Passt           string     `json:"passt"`
	Fehlt           string     `json:"fehlt"`
	BewertetVon     string     `json:"bewertet_von"` // Modell oder Quelle der Bewertung, leer = unbekannt
	BewertetAm      *time.Time `json:"bewertet_am"`
	Status          Status     `json:"status"`
	Notizen         string     `json:"notizen"`
	BeworbenAm      *time.Time `json:"beworben_am"`
	AntwortAm       *time.Time `json:"antwort_am"`
	GespraechAm     *time.Time `json:"gespraech_am"`
	GespraechOrt    string     `json:"gespraech_ort"`
	Fundorte        []Fundort  `json:"fundorte,omitempty"`
	Quellen         []Herkunft `json:"quellen,omitempty"` // nur in Listen, siehe store.HerkunftSetzen
}

// Herkunft nennt eine Quelle, aus der eine Stelle stammt.
type Herkunft struct {
	Name string `json:"name"`
	Art  string `json:"art"` // portal, firma, mail oder adzuna
}

// Werte von Job.TextSuche bei Stellen ohne Text.
const (
	TextSucheLaeuft        = "laeuft"         // der erste Versuch steht noch aus
	TextSucheNichtGefunden = "nicht_gefunden" // gesucht und nichts gefunden, oder es wird nicht mehr gesucht
)

// HinweisTextFehlt steht im Feld «fehlt», wenn ein Inserat ohne Text nicht bewertet werden kann.
const HinweisTextFehlt = "Inserat-Text fehlt"

// BewertungLauf ist ein Durchlauf der Bewertung mit dem lokalen Modell.
type BewertungLauf struct {
	Start    time.Time  `json:"start"`
	Ende     *time.Time `json:"ende"`
	Modell   string     `json:"modell"`   // zuletzt benutztes Modell, leer = keines geladen
	Geprueft int        `json:"geprueft"` // Stellen, die an der Reihe waren
	Bewertet int        `json:"bewertet"`
	Fehler   string     `json:"fehler"` // kurzer Satz, nie Inhalt von Inseraten
}

// Fundort ist eine Adresse, unter der eine Stelle gefunden wurde.
type Fundort struct {
	ID              int64     `json:"id"`
	JobID           int64     `json:"job_id"`
	QuelleID        int64     `json:"quelle_id"`
	URL             string    `json:"url"`
	ErstmalsGesehen time.Time `json:"erstmals_gesehen"`
	ZuletztGesehen  time.Time `json:"zuletzt_gesehen"`
}

// NeueStelle ist das, was ein Adapter oder der Import liefert.
type NeueStelle struct {
	Titel         string
	Firma         string
	IstVermittler bool
	Ort           string
	PensumMin     int
	PensumMax     int
	Text          string
	TextRang      int // Herkunft des Textes (Konstanten in text.go); 0 = Zusammenfassung
	Kontakt       string
	Bewerbungsweg string
	Weg           Bewerbungsweg // was die Stellenseite selbst sagt; leer, wenn nichts eindeutig ist
	URL           string        // Fundort
	QuelleID      int64
}

// Quellenarten.
const (
	ArtPortal = "portal"
	ArtFirma  = "firma"
	ArtMail   = "mail"
	// Quellen mit Schlüssel aus der Umgebung: ohne Schlüssel läuft keine von beiden.
	ArtAdzuna = "adzuna"
)

// Zustände einer Quelle.
const (
	ZustandOK         = "ok"
	ZustandAngehalten = "angehalten" // z. B. nach 403, 429 oder Captcha
	ZustandFehler     = "fehler"
)

// Quelle ist eine Stelle, von der Stellen kommen (Portal, Firmenseite, Mail).
type Quelle struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Art          string     `json:"art"`
	Adresse      string     `json:"adresse"`
	Aktiv        bool       `json:"aktiv"`
	Zustand      string     `json:"zustand"`
	ZustandGrund string     `json:"zustand_grund"`
	LetzterLauf  *time.Time `json:"letzter_lauf"`
	LetzteAnzahl int        `json:"letzte_anzahl"` // Stellen im letzten Lauf
}

// Lauf ist ein Durchgang eines Adapters.
type Lauf struct {
	ID       int64      `json:"id"`
	QuelleID int64      `json:"quelle_id"`
	Start    time.Time  `json:"start"`
	Ende     *time.Time `json:"ende"`
	Gefunden int        `json:"gefunden"`
	Neu      int        `json:"neu"`
	Fehler   string     `json:"fehler"`
}

// Verlauf ist ein Eintrag der Statusgeschichte.
type Verlauf struct {
	ID    int64     `json:"id"`
	JobID int64     `json:"job_id"`
	Von   string    `json:"von"`
	Nach  string    `json:"nach"`
	Zeit  time.Time `json:"zeit"`
	Notiz string    `json:"notiz"`
}

// Dossier ist eine Version von Anschreiben und Lebenslauf.
type Dossier struct {
	ID       int64     `json:"id"`
	JobID    int64     `json:"job_id"`
	Version  int       `json:"version"`
	JSON     string    `json:"json"`
	DocxPfad string    `json:"-"`
	PDFPfad  string    `json:"-"`
	Erstellt time.Time `json:"erstellt"`
	Word     bool      `json:"word"` // false: aus der eigenen Vorlage, es gibt nur PDF
}

var (
	ohneGeschlecht = regexp.MustCompile(`(?i)\((m|w|d|f|x|[mwdfx][/:*][mwdfx]([/:*][mwdfx])?)\)|\b[mwd]/[mwd](/[mwd])?\b`)
	ohnePensum     = regexp.MustCompile(`\b\d{2,3}\s*(-|–|bis)?\s*\d{0,3}\s*%`)
	keinBuchstabe  = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// ohneUmlaute macht aus «Zürich» und «Zuerich» dasselbe Wort: deutsche Umlaute werden
// ausgeschrieben, übrige Akzente fallen weg. Erwartet Kleinbuchstaben.
var ohneUmlaute = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "œ", "oe",
	"à", "a", "á", "a", "â", "a", "ã", "a", "å", "a", "ç", "c", "è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n", "ò", "o", "ó", "o", "ô", "o", "õ", "o",
	"ù", "u", "ú", "u", "û", "u", "ý", "y", "ÿ", "y")

func normal(s string) string {
	s = ohneUmlaute.Replace(strings.ToLower(s))
	s = ohneGeschlecht.ReplaceAllString(s, " ")
	s = ohnePensum.ReplaceAllString(s, " ")
	s = keinBuchstabe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// DedupeKey ist derselbe für dieselbe Stelle aus verschiedenen Quellen:
// Firma, Titel und Ort ohne Gross-/Kleinschreibung, Umlaute, Pensum und «(m/w/d)».
func DedupeKey(firma, titel, ort string) string {
	return normal(firma) + "|" + normal(titel) + "|" + normal(ort)
}

// ErrNichtErzeugt sagt: die Dossier-Version gibt es, aber die Datei wurde noch nicht erzeugt.
var ErrNichtErzeugt = errors.New("Datei noch nicht erzeugt")

// ErrUngueltig sagt: der JSON-Text eines Dossiers ist nicht brauchbar.
var ErrUngueltig = errors.New("Dossier-Text ungültig")

// ErrDossierGescheitert ist das Kennzeichen für DossierGescheitert (mit errors.Is prüfbar).
var ErrDossierGescheitert = errors.New("Dossier gescheitert")

// DossierGescheitert sagt: Word oder PDF konnten nicht erzeugt werden.
// Grund ist ein knapper fachlicher Satz (z. B. «Anschreiben hat 2 Seiten»), den
// man dem Nutzer zeigen darf. Ursache hat die technischen Einzelheiten fürs Log.
type DossierGescheitert struct {
	Grund   string
	Ursache error
}

func (e *DossierGescheitert) Error() string { return "Dossier gescheitert: " + e.Grund }
func (e *DossierGescheitert) Unwrap() error { return e.Ursache }

// Is lässt errors.Is(err, ErrDossierGescheitert) zutreffen.
func (e *DossierGescheitert) Is(ziel error) bool { return ziel == ErrDossierGescheitert }
