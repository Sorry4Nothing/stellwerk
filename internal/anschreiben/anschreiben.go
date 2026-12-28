// Paket anschreiben schreibt und prüft das Anschreiben. Es kennt keine Datenbank und keinen Server: das Gerüst kommt
// aus den Angaben, zwei Teile (Einstieg und Firmensatz) vom lokalen Modell, über MCP oder von Hand.
package anschreiben

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Die Teile, die geschrieben werden. Alles andere ist festes Gerüst.
const (
	TeilEinstieg   = "einstieg"
	TeilFirmensatz = "firmensatz"
)

var (
	// ErrModell: vom Modell kam keine brauchbare Antwort, aus welchem Grund auch immer. Die bestehenden Texte bleiben.
	ErrModell = errors.New("Fehler beim Sprachmodell")
	// ErrNichtErreichbar: der Modell-Server antwortet nicht oder das Modell lässt sich nicht laden. Es kommt immer
	// zusammen mit ErrModell. Zeitlimit und abgeschnittene Antwort gehören nicht dazu.
	ErrNichtErreichbar = errors.New("Sprachmodell nicht erreichbar")
	// ErrInseratFehlt: ohne Originaltext wird nichts geschrieben.
	ErrInseratFehlt = errors.New(model.HinweisTextFehlt)
)

// Schreiber fragt das lokale Modell (umgesetzt in internal/bewertung). Ist der Server nicht erreichbar oder das Modell
// nicht ladbar, enthält err ErrNichtErreichbar. Die Umsetzung meldet das selbst: importierte dieses Paket
// internal/bewertung, gäbe es dort in den Tests einen Import-Zyklus.
type Schreiber interface {
	Schreiben(ctx context.Context, schema, system, nutzer string) (antwort, modell string, err error)
}

// Vorgabe ist alles, woraus ein Anschreiben entsteht.
type Vorgabe struct {
	Brief       angaben.Brief
	Lebenslauf  angaben.Lebenslauf
	Job         model.Job
	Teile       model.BriefTeile
	Freigegeben []string // freigegebene Briefe als weitere Muster, der neueste zuerst; höchstens fünf zählen
	// Beide Listen gelten so, wie sie hier stehen. Leer heisst: nichts ist gesperrt.
	Floskeln, Sperrwoerter []string
	Jetzt                  time.Time
}

// Vorbereiten setzt alles, was ohne Modell geht. Felder, die der Nutzer selbst gesetzt hat, bleiben.
func Vorbereiten(v Vorgabe) model.BriefTeile {
	t := v.Teile
	hand := func(feld string) bool { return slices.Contains(t.VonHand, feld) }
	if !hand("form") {
		t.Form = Form(v.Job.Text)
	}
	if !hand("empfaenger") {
		t.Empfaenger = []string{}
		for _, z := range []string{v.Job.Firma, v.Job.Ort} {
			if z = einzeilig(z); z != "" {
				t.Empfaenger = append(t.Empfaenger, z)
			}
		}
	}
	if !hand("betreff") {
		t.Betreff = "Bewerbung als " + Titel(v.Job.Titel)
	}
	if !hand("anrede") {
		t.Anrede = Anrede(v.Job.Text, t.Form)
	}
	if t.VonHand == nil {
		t.VonHand = []string{}
	}
	return t
}

const geschlecht = `(?:m|w|d|f|x|i|a|gn|div|divers|alle|all genders?)`

var (
	zusatzKlammer = regexp.MustCompile(`(?i)\s*[(\[]\s*` + geschlecht + `(?:\s*[/|,;:*–-]\s*` + geschlecht + `)*\s*[)\]]`)
	zusatzOffen   = regexp.MustCompile(`(?i)\s+(?:[|,–-]\s*)?[mwfd](?:\s*[/|]\s*[mwfdxi]){1,3}(\s|$)`)
)

// Titel ist der Stellentitel ohne «(m/w/d)».
func Titel(titel string) string {
	titel = zusatzKlammer.ReplaceAllString(einzeilig(titel), "")
	titel = zusatzOffen.ReplaceAllString(titel, "$1")
	return strings.TrimRight(einzeilig(titel), " -–,|")
}

// einzeilig macht aus Leerraum und Steuerzeichen einzelne Leerzeichen.
func einzeilig(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// Mailtext ist der Standardtext der Bewerbungsmail, mit derselben Anredeform wie der Brief.
func Mailtext(form, titel, name string) string {
	satz := "bei Ihnen als %s. Meine Unterlagen finden Sie im Anhang."
	if form == model.AnredeDu {
		satz = "bei euch als %s. Meine Unterlagen findet ihr im Anhang."
	}
	return "Guten Tag\n\nGerne bewerbe ich mich " + fmt.Sprintf(satz, Titel(titel)) + "\n\nFreundliche Grüsse\n" + einzeilig(name)
}

// Zusammensetzen baut den Brief. Fehlt ein geschriebener Teil, fehlt er auch im Brief. Fehlt die Technik,
// bleibt die Lücke sichtbar stehen und sperrt die Freigabe.
func Zusammensetzen(v Vorgabe) model.BriefFertig {
	t := v.Teile
	out := model.BriefFertig{
		Empfaenger: append([]string{}, t.Empfaenger...),
		OrtDatum:   datum(v.Jetzt),
		Betreff:    t.Betreff, Anrede: t.Anrede, Gruss: v.Brief.Gruss,
		Absaetze: []string{},
	}
	if ort := wohnort(v.Lebenslauf.Person.Ort); ort != "" {
		out.OrtDatum = ort + ", " + out.OrtDatum
	}
	technik := t.Technik
	if technik == "" {
		technik = "{technik}"
	}
	werdegang := v.Brief.Werdegang.Text
	satz := strings.TrimSpace(t.Firmensatz.Text)
	if satz == "" {
		werdegang = strings.ReplaceAll(werdegang, " {firmensatz}", "")
	}
	werdegang = strings.NewReplacer("{technik}", technik, "{firmensatz}", satz).Replace(werdegang)
	for _, a := range []string{t.Einstieg.Text, beispielText(v), werdegang, schluss(v)} {
		if a = strings.TrimSpace(a); a != "" {
			out.Absaetze = append(out.Absaetze, a)
		}
	}
	return out
}

func beispielText(v Vorgabe) string {
	for _, b := range v.Brief.Beispiele {
		if b.ID == v.Teile.Beispiel {
			return b.Text
		}
	}
	return ""
}

func schluss(v Vorgabe) string {
	if v.Teile.Form == model.AnredeDu {
		return v.Brief.Schluss.Du
	}
	return v.Brief.Schluss.Sie
}

var plz = regexp.MustCompile(`^(?:[A-Z]{1,2}-)?\d{4,5}\s+`)

func wohnort(ort string) string { return plz.ReplaceAllString(einzeilig(ort), "") }

var monate = []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

func datum(t time.Time) string {
	return fmt.Sprintf("%d. %s %d", t.Day(), monate[t.Month()-1], t.Year())
}
