// Paket angaben liest, prüft und verwahrt die Angaben des Nutzers für Anschreiben und Lebenslauf:
// lebenslauf.json, brief.json und foto.png. Sie sind persönlich, liegen nur im Datenordner und gehören nie in ein Log.
package angaben

import "time"

// Angaben ist eine Fassung aller drei Dateien. Fehlt eine, ist das Feld nil.
type Angaben struct {
	Version    int // 0 = noch nichts hochgeladen
	Erstellt   time.Time
	Lebenslauf *Lebenslauf
	Brief      *Brief
	Foto       []byte // PNG
}

// Vollstaendig: erst dann entstehen Anschreiben und Lebenslauf aus der eigenen Vorlage.
func (a Angaben) Vollstaendig() bool {
	return a.Lebenslauf != nil && a.Brief != nil && len(a.Foto) > 0
}

// Lebenslauf ist lebenslauf.json. Leere Felder sind "", Listen dürfen beliebig lang sein.
type Lebenslauf struct {
	Person     Person `json:"person"`
	Lebenslauf Inhalt `json:"lebenslauf"`
}

type Person struct {
	Name        string `json:"name"`
	Beruf       string `json:"beruf"`
	Schwerpunkt string `json:"schwerpunkt"`
	Strasse     string `json:"strasse"`
	Ort         string `json:"ort"`
	Telefon     string `json:"telefon"`
	Mail        string `json:"mail"`
	Web         string `json:"web"`
	Geboren     string `json:"geboren"`
}

type Inhalt struct {
	Rand1           []Gruppe  `json:"rand_1"`
	Projekte        []Eintrag `json:"projekte"`
	Beruf           []Eintrag `json:"beruf"`
	Abschluss       string    `json:"abschluss"`
	Ausbildung      []Eintrag `json:"ausbildung"`
	Rand2           []Gruppe  `json:"rand_2"`
	HomelabText     string    `json:"homelab_text"`
	Homelab         []Eintrag `json:"homelab"`
	WeitereProjekte []Eintrag `json:"weitere_projekte"`
	Freizeit        []Eintrag `json:"freizeit"`
}

// Gruppe ist ein Abschnitt am Rand, z. B. «Kenntnisse». Jede Zeile hat genau zwei Teile: Bezeichnung und Text.
type Gruppe struct {
	Titel  string      `json:"titel"`
	Zeilen [][2]string `json:"zeilen"`
}

type Eintrag struct {
	Zeit    string `json:"zeit"`
	Firma   string `json:"firma"`
	Titel   string `json:"titel"`
	Text    string `json:"text"`
	Technik string `json:"technik"`
}

// Brief ist brief.json: das feste Gerüst des Anschreibens.
type Brief struct {
	Regeln    Regeln     `json:"regeln"`
	Aufbau    []string   `json:"aufbau"`
	Einstieg  Auftrag    `json:"einstieg"`
	Beispiele []Beispiel `json:"beispiele"`
	Werdegang Werdegang  `json:"werdegang"`
	Schluss   Schluss    `json:"schluss"`
	Gruss     string     `json:"gruss"`
}

type Regeln struct {
	WoerterMax           int `json:"woerter_max"`
	EinstiegWoerterMax   int `json:"einstieg_woerter_max"`
	FirmensatzWoerterMax int `json:"firmensatz_woerter_max"`
}

// Auftrag beschreibt einen Teil, den das Modell schreibt.
type Auftrag struct {
	Von     string   `json:"von"`
	Auftrag string   `json:"auftrag"`
	Muster  []string `json:"muster"`
}

type Beispiel struct {
	ID   string `json:"id"`
	Wann string `json:"wann"`
	Text string `json:"text"`
}

// Werdegang: Text enthält die Lücken {technik} und {firmensatz}.
type Werdegang struct {
	Text           string   `json:"text"`
	TechnikErlaubt []string `json:"technik_erlaubt"`
	Firmensatz     Auftrag  `json:"firmensatz"`
}

type Schluss struct {
	Du  string `json:"du"`
	Sie string `json:"sie"`
}
