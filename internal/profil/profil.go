// Paket profil hält das strukturierte Profil (Kenntnisse, Erfahrung, Angaben),
// liest Lebensläufe und vergleicht sie mit dem Profil. Es kennt weder die
// Datenbank noch HTTP: nur Daten rein, Daten raus.
package profil

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Stufen der Kenntnisse.
const (
	Alltag     = "alltag"
	Gut        = "gut"
	Grundlagen = "grundlagen"
)

// StufeName ist die Beschriftung für die Oberfläche und die Texte der Unterschiede.
var StufeName = map[string]string{Alltag: "Im Alltag", Gut: "Gut", Grundlagen: "Grundlagen"}

// Kenntnis ist eine Fähigkeit mit Stufe. Bei einem Kandidaten aus dem
// Lebenslauf ist die Stufe leer, wenn der Lebenslauf keine nennt.
type Kenntnis struct {
	Name  string `json:"name"`
	Stufe string `json:"stufe"`
}

// Station ist eine Zeile der Erfahrung (Arbeit oder Ausbildung).
type Station struct {
	Zeitraum string `json:"zeitraum"`
	Aufgabe  string `json:"aufgabe"`
	Betrieb  string `json:"betrieb"` // Betrieb, Ort und kurze Beschreibung
}

// Angaben sind die festen Felder neben dem Profil. Alles Text, auch das Datum.
type Angaben struct {
	Email        string `json:"email"`
	Telefon      string `json:"telefon"`
	Wohnort      string `json:"wohnort"`
	Sprachen     string `json:"sprachen"`
	Ausweis      string `json:"ausweis"`
	VerfuegbarAb string `json:"verfuegbar_ab"`
	Pensum       string `json:"pensum"`
}

// Profil ist der Stand, aus dem Match und Dossier lesen.
type Profil struct {
	Name       string     `json:"name"`
	Titel      string     `json:"titel"` // Berufsbezeichnung
	Kenntnisse []Kenntnis `json:"kenntnisse"`
	Erfahrung  []Station  `json:"erfahrung"`
	Angaben    Angaben    `json:"angaben"`
}

// ErrUngueltig kommt bei Eingaben, die nicht zum Profil passen. Der Text ist für den Nutzer.
var ErrUngueltig = errors.New("ungültig")

const (
	maxKenntnisse = 200
	maxStationen  = 60
	maxKurz       = 200 // Namen, Angaben
	maxLang       = 500 // Beschreibungen
)

// Meldung macht aus einem Fehler von Pruefen oder Uebernehmen einen Satz für den Nutzer.
func Meldung(err error) string {
	m := strings.TrimPrefix(err.Error(), ErrUngueltig.Error()+": ")
	r, n := utf8.DecodeRuneInString(m)
	return strings.ToUpper(string(r)) + m[n:]
}

func ungueltig(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrUngueltig, fmt.Sprintf(format, a...))
}

// Leer ist ein Profil ohne Inhalt, mit leeren Listen statt null.
func Leer() Profil { return Profil{Kenntnisse: []Kenntnis{}, Erfahrung: []Station{}} }

// Pruefen kontrolliert und säubert ein Profil von aussen (Dashboard, MCP):
// Längen, Zeichen, Stufen, doppelte Kenntnisse. Es ändert p nicht, sondern
// gibt eine bereinigte Kopie zurück.
func Pruefen(p Profil) (Profil, error) {
	var err error
	out := Leer()
	if out.Name, err = text("Name", p.Name, maxKurz); err != nil {
		return out, err
	}
	if out.Titel, err = text("Titel", p.Titel, maxKurz); err != nil {
		return out, err
	}
	if len(p.Kenntnisse) > maxKenntnisse {
		return out, ungueltig("zu viele Kenntnisse (höchstens %d)", maxKenntnisse)
	}
	gesehen := map[string]bool{}
	for _, k := range p.Kenntnisse {
		name, err := text("Kenntnis", k.Name, 60)
		if err != nil {
			return out, err
		}
		if name == "" {
			return out, ungueltig("eine Kenntnis hat keinen Namen")
		}
		if _, ok := StufeName[k.Stufe]; !ok {
			return out, ungueltig("«%s» hat keine gültige Stufe", name)
		}
		if gesehen[schluessel(name)] {
			return out, ungueltig("%s steht schon in deinem Profil", name)
		}
		gesehen[schluessel(name)] = true
		out.Kenntnisse = append(out.Kenntnisse, Kenntnis{Name: name, Stufe: k.Stufe})
	}
	if len(p.Erfahrung) > maxStationen {
		return out, ungueltig("zu viele Stationen (höchstens %d)", maxStationen)
	}
	for _, s := range p.Erfahrung {
		var st Station
		if st.Aufgabe, err = text("Aufgabe", s.Aufgabe, maxKurz); err != nil {
			return out, err
		}
		if st.Betrieb, err = text("Betrieb und Ort", s.Betrieb, maxLang); err != nil {
			return out, err
		}
		if st.Zeitraum, err = text("Zeitraum", s.Zeitraum, 40); err != nil {
			return out, err
		}
		if st.Aufgabe == "" {
			return out, ungueltig("eine Station hat keine Aufgabe")
		}
		out.Erfahrung = append(out.Erfahrung, st)
	}
	a := p.Angaben
	felder := []struct {
		name string
		in   string
		aus  *string
	}{
		{"E-Mail", a.Email, &out.Angaben.Email}, {"Telefon", a.Telefon, &out.Angaben.Telefon},
		{"Wohnort", a.Wohnort, &out.Angaben.Wohnort}, {"Sprachen", a.Sprachen, &out.Angaben.Sprachen},
		{"Ausweis", a.Ausweis, &out.Angaben.Ausweis}, {"Verfügbar ab", a.VerfuegbarAb, &out.Angaben.VerfuegbarAb},
		{"Pensum", a.Pensum, &out.Angaben.Pensum},
	}
	for _, f := range felder {
		if *f.aus, err = text(f.name, f.in, maxKurz); err != nil {
			return out, err
		}
	}
	if m := out.Angaben.Email; m != "" && !emailOK(m) {
		return out, ungueltig("der E-Mail-Adresse fehlt etwas, zum Beispiel robin@example.ch")
	}
	return out, nil
}

// emailOK: leer ist erlaubt; sonst eine einfache Adresse mit Punkt nach dem @.
func emailOK(m string) bool {
	if m == "" {
		return true
	}
	ad, err := mail.ParseAddress(m)
	_, dom, _ := strings.Cut(m, "@")
	return err == nil && ad.Address == m && strings.Contains(dom, ".")
}

// text trimmt und lehnt Steuerzeichen und zu lange Werte ab.
func text(feld, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", ungueltig("%s enthält ungültige Zeichen", feld)
	}
	if utf8.RuneCountInString(s) > max {
		return "", ungueltig("%s ist zu lang (höchstens %d Zeichen)", feld, max)
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", ungueltig("%s enthält ungültige Zeichen", feld)
		}
	}
	return s, nil
}

// schluessel vergleicht Namen ohne Rücksicht auf Gross- und Kleinschreibung und Leerraum.
func schluessel(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
