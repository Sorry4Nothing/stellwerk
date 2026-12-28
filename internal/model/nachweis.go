package model

import "time"

// Stand einer Bewerbung im Nachweis der Arbeitsbemühungen (Job-Room).
const (
	NachweisOffen          = "offen"
	NachweisUebertragen    = "uebertragen"
	NachweisFehlgeschlagen = "fehlgeschlagen"
)

// Bewerbungsformen, wie sie der Job-Room nennt.
const (
	FormElektronisch = "elektronisch"
	FormBrieflich    = "brieflich"
	FormPersoenlich  = "persoenlich"
	FormTelefonisch  = "telefonisch"
)

// NachweisAngaben ergänzt der Nutzer. nil = nichts gesagt, beim Speichern: unverändert. Leerer Text = bewusst leer.
type NachweisAngaben struct {
	Strasse       *string `json:"strasse"`
	PlzOrt        *string `json:"plz_ort"`
	Kontaktperson *string `json:"kontaktperson"`
	Email         *string `json:"email"`
	Link          *string `json:"link"`
	Telefon       *string `json:"telefon"`
	ZuweisungRAV  *bool   `json:"zuweisung_rav"`
	Pensum        *string `json:"pensum"` // vollzeit oder teilzeit
	Absagegrund   *string `json:"absagegrund"`
}

// NachweisZeile ist eine wirklich verschickte Bewerbung, wie sie in der Datenbank steht.
type NachweisZeile struct {
	JobID                int64
	Titel, Firma, Ort    string
	Kontakt              string
	Status               Status
	PensumMin, PensumMax int
	Am                   time.Time
	VonHand              bool
	Form                 string        // nur von Hand
	Weg                  Bewerbungsweg // Art und Adresse, die der Versand verwendet hat; leer bei von Hand
	Zustand, Grund       string
	UebertragenAm        *time.Time
	Angaben              NachweisAngaben
}

// NachweisEintrag ist eine Bewerbung mit allen Feldern, die der Job-Room verlangt.
type NachweisEintrag struct {
	JobID         int64      `json:"job_id"`
	Datum         string     `json:"datum"` // JJJJ-MM-TT in der eingestellten Zeitzone
	VonHand       bool       `json:"von_hand"`
	Form          string     `json:"form"`
	Firma         string     `json:"firma"`
	Strasse       string     `json:"strasse"`
	PlzOrt        string     `json:"plz_ort"`
	Kontaktperson string     `json:"kontaktperson"`
	Email         string     `json:"email"`
	Link          string     `json:"link"`
	Telefon       string     `json:"telefon"`
	Titel         string     `json:"titel"`
	ZuweisungRAV  *bool      `json:"zuweisung_rav"` // null = noch nicht gesagt
	Pensum        string     `json:"pensum"`        // vollzeit, teilzeit oder leer = unklar
	Ergebnis      string     `json:"ergebnis"`      // offen, gespraech, anstellung oder absage
	Absagegrund   string     `json:"absagegrund"`
	Fehlt         []string   `json:"fehlt"` // Felder, die nur der Nutzer kennt
	Zustand       string     `json:"zustand"`
	Grund         string     `json:"grund"`
	UebertragenAm *time.Time `json:"uebertragen_am"`
}

// NachweisUngezaehlt ist eine Stelle auf «beworben», von der Datum und Weg nicht belegt sind. Sie zählt nicht.
type NachweisUngezaehlt struct {
	JobID int64  `json:"job_id"`
	Titel string `json:"titel"`
	Firma string `json:"firma"`
	Datum string `json:"datum"` // Tag des Statuswechsels, nicht unbedingt der Tag des Versands
}

// NachweisStand zählt einen Monat.
type NachweisStand struct {
	Monat       string `json:"monat"` // JJJJ-MM
	Verschickt  int    `json:"verschickt"`
	Uebertragen int    `json:"uebertragen"`
	Frist       string `json:"frist"` // JJJJ-MM-TT, der 5. des Folgemonats
}

// NachweisMonat ist ein Monat mit allen Bewerbungen.
type NachweisMonat struct {
	NachweisStand
	Aktiv       bool                 `json:"aktiv"` // in den Einstellungen eingeschaltet
	Ziel        int                  `json:"ziel"`
	Eintraege   []NachweisEintrag    `json:"eintraege"`
	Ungezaehlte []NachweisUngezaehlt `json:"ungezaehlte"`
}
