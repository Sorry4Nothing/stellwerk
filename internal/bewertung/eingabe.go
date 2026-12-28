package bewertung

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/profil"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	maxFaehigkeiten    = 200 // so viele Kenntnisse gehen höchstens ans Modell
	maxFaehigkeitName  = 60
	fingerabdruckStand = "stellwerk-bewertung-2" // ändert sich, wenn die Art des Hashens ändert

	grundOhneHash = "noch nie mit Fingerabdruck bewertet"
)

// eingabe ist genau das, was ins Modell geht und die Bewertung beeinflusst, so wie es im Prompt steht
// (nach dem Kürzen): Suchprofil, Fähigkeiten, System-Prompt, Inserat und das Ergebnis der Pensum-Prüfung.
// Der Modellname gehört nicht dazu: ein Modellwechsel allein löst keine Neubewertung aus.
type eingabe struct {
	profil, faehigkeiten, system, inserat, pensum string

	// Nur zum Prüfen der Antwort (lesen), nicht Teil des Fingerabdrucks.
	pensumErg        pensumErgebnis
	spanne           *regexp.Regexp // das Pensum der Stelle als Text, etwa «60–100»; nil, wenn es keine Spanne ist
	erfahrungGenuegt bool           // Abschluss «oder gleichwertige Erfahrung»
}

func neueEingabe(profil, faehigkeiten, system string, minPensum int, j model.Job) eingabe {
	pensum := "unbekannt"
	if j.PensumMax > 0 {
		pensum = fmt.Sprintf("%d–%d %%", j.PensumMin, j.PensumMax)
	}
	erg, pensumText := pensumPruefen(minPensum, j)
	var spanne *regexp.Regexp
	if j.PensumMin > 0 && j.PensumMin < j.PensumMax {
		spanne = regexp.MustCompile(fmt.Sprintf(`\b%d\s*%%?\s*(?:-|–|—|bis)\s*%d\b`, j.PensumMin, j.PensumMax))
	}
	return eingabe{
		pensum: pensumText, pensumErg: erg, spanne: spanne,
		erfahrungGenuegt: statt.MatchString(strings.ToLower(j.Text)),
		profil:           datenblock(profil, maxProfil),
		faehigkeiten:     faehigkeiten,
		system:           system,
		inserat: fmt.Sprintf("Titel: %s\nFirma: %s\nOrt: %s\nPensum: %s\n\nText:\n%s",
			datenblock(j.Titel, 300), datenblock(j.Firma, 200), datenblock(j.Ort, 200), pensum, datenblock(j.Text, maxInserat)),
	}
}

// nutzerText baut die Frage: Suchprofil, Fähigkeiten (falls vorhanden) und Inserat als abgegrenzte Datenblöcke.
func (e eingabe) nutzerText() string {
	var b strings.Builder
	b.WriteString("<suchprofil>\n" + e.profil + "\n</suchprofil>\n\n")
	if e.faehigkeiten != "" {
		b.WriteString("<faehigkeiten>\n" + e.faehigkeiten + "\n</faehigkeiten>\n\n")
	}
	b.WriteString("<inserat>\n" + e.inserat + "\n</inserat>\n\n<pensum>\n" + e.pensum + "\n</pensum>\n\nBewerte das Inserat nach dem Suchprofil. Antworte nur mit dem JSON.")
	return b.String()
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// fingerabdruck hasht jeden Teil für sich. Der Gesamt-Hash geht über die fünf Einzel-Hashes (je 64 Zeichen),
// darum kann kein Inhalt in den Nachbarteil rutschen.
func (e eingabe) fingerabdruck() store.Fingerabdruck {
	f := store.Fingerabdruck{Profil: hash(e.profil), Faehigkeiten: hash(e.faehigkeiten), Prompt: hash(e.system), Inserat: hash(e.inserat), Pensum: hash(e.pensum)}
	f.Gesamt = hash(strings.Join([]string{fingerabdruckStand, f.Profil, f.Faehigkeiten, f.Prompt, f.Inserat, f.Pensum}, "\n"))
	return f
}

// faehigkeitenAuszug macht aus dem strukturierten Profil (JSON) den Datenblock mit den Kenntnissen.
// Es wird nur die Liste «kenntnisse» gelesen, mit Name und Stufe. Name, Titel, Erfahrung, Angaben
// (Adresse, Telefon, E-Mail, Ausweis, Verfügbarkeit) und die Stammdaten-Datei kommen nie ans Modell.
func faehigkeitenAuszug(profilJSON string) (string, error) {
	if strings.TrimSpace(profilJSON) == "" {
		return "", nil
	}
	var p struct {
		Kenntnisse []profil.Kenntnis `json:"kenntnisse"`
	}
	if err := json.Unmarshal([]byte(profilJSON), &p); err != nil {
		return "", err
	}
	zeilen := make([]string, 0, len(p.Kenntnisse))
	for _, k := range p.Kenntnisse {
		name := datenblock(strings.Join(strings.Fields(k.Name), " "), maxFaehigkeitName)
		if name == "" {
			continue
		}
		if stufe, ok := profil.StufeName[k.Stufe]; ok {
			name += " (" + stufe + ")"
		}
		zeilen = append(zeilen, "- "+name)
	}
	// Feste Reihenfolge: eine umsortierte Liste ist keine Änderung.
	sort.Slice(zeilen, func(i, j int) bool { return strings.ToLower(zeilen[i]) < strings.ToLower(zeilen[j]) })
	if len(zeilen) > maxFaehigkeiten {
		zeilen = zeilen[:maxFaehigkeiten]
	}
	return strings.Join(zeilen, "\n"), nil
}

// grundNeu sagt, was sich seit der letzten Bewertung geändert hat. Ohne Fingerabdruck der alten Bewertung
// lässt sich das nicht sagen, ausser bei einer vorgemerkten Stelle: dort ist der bessere Text der Grund.
func grundNeu(k store.NeuKandidat, neu store.Fingerabdruck) string {
	alt, j := k.Alt, k.Job
	if alt.Gesamt == "" {
		if k.Vorgemerkt {
			return grundInserat(j)
		}
		return grundOhneHash
	}
	var g []string
	if alt.Profil != neu.Profil {
		g = append(g, "Profil geändert")
	}
	if alt.Faehigkeiten != neu.Faehigkeiten {
		g = append(g, "Fähigkeiten geändert")
	}
	if alt.Prompt != neu.Prompt {
		g = append(g, "Prompt geändert")
	}
	if alt.Inserat != neu.Inserat {
		g = append(g, grundInserat(j))
	}
	if alt.Pensum != "" && alt.Pensum != neu.Pensum { // leer: vor der Pensum-Prüfung bewertet
		g = append(g, "Pensum-Prüfung geändert")
	}
	if len(g) == 0 {
		if k.Vorgemerkt {
			return grundInserat(j)
		}
		return "Eingaben geändert"
	}
	return strings.Join(g, ", ")
}

// grundInserat nennt den Grund, wenn sich der Inserat-Text geändert hat: stammt er von der Firmenseite
// (Rang 3), ist es der Originaltext.
func grundInserat(j model.Job) string {
	if j.TextRang == model.TextRangFirmenseite {
		return "Originaltext gefunden"
	}
	return "Text geändert"
}

// faehigkeitenLesen holt den Auszug aus der neuesten Version des strukturierten Profils.
// Gibt es noch kein Profil, ist er leer.
func faehigkeitenLesen(ctx context.Context, st *store.Store) (string, error) {
	v, err := st.ProfilAktuell(ctx)
	if errors.Is(err, store.ErrNichtGefunden) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return faehigkeitenAuszug(v.JSON)
}
