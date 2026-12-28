// Paket vorfilter sortiert nur klar Unpassendes aus und nennt immer den Grund.
// Drei Ergebnisse: «ok», «vorbehalt» (nicht ausgeschlossen, aber mit einem Haken, den der Mensch
// sehen soll) und «aus». Unbekanntes (leerer Ort, Pensum 0) wird nie aussortiert: im Zweifel ok.
// Kein Sprachmodell, kein Netzwerk: nur einfache Textvergleiche.
package vorfilter

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/jobseite"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// ITTitelVorgabe gilt, wenn config.yaml keine it_titel nennt. Kurz gehalten: nur Begriffe, die im Titel
// allein schon IT heissen; Mehrdeutiges («Entwickler», «Engineer», «Developer») fehlt, weil es auch
// Produkt- oder Immobilienentwicklung meint. Begriffe bis 4 Zeichen und «Linux» gelten nur als ganzes Wort.
var ITTitelVorgabe = []string{
	"Cloud", "DevOps", "Informatik", "ICT", "IT", "Software", "Java", "JavaScript", "Python",
	"C#", ".NET", "Android", "iOS", "Frontend", "Backend", "Fullstack", "Data Engineer", "Data Scientist",
	"AI", "KI", "Linux",
}

// lehrWoerter machen einen Titel nie zum IT-Titel: Lehrpersonen und Dozierende für Informatik
// bleiben «aus», wenn im Inserat kein Stichwort steht. Als Teilwort, damit «Informatiklehrer» trifft.
const lehrWoerter = "lehrer lehrperson lehrkraft lehrbeauftragt dozent dozierend professor"

// projektWoerter nennen Projektleitung; sie ist nur mit IT im Titel oder bei einer IT-Firma IT.
// Teilwörter, damit «Projektleiterin» und «Projektmanagerin» treffen.
const projektWoerter = "project manager|projektleiter|projektleitung|projektmanager"

// Neu gibt die Prüffunktion zurück, die die API bei jeder neuen Stelle aufruft.
// Ergebnis ist model.VorfilterOK, VorfilterVorbehalt oder VorfilterAus, dazu der Grund.
func Neu(c config.Vorfilter) func(model.Job) (ergebnis, grund string) {
	return func(j model.Job) (string, string) { return Pruefen(c, j) }
}

// Pruefen wendet die Regeln in fester Reihenfolge an: keine Stelle, abgelaufen, K.-o.-Wort im Titel und Region
// führen zu «aus». Danach das Thema (Stichwort; ohne Treffer «vorbehalt», wenn der Titel klar IT ist,
// sonst «aus»), zuletzt das Pensum: zu tief gibt «vorbehalt», nie «aus», sofern das Thema passt.
func Pruefen(c config.Vorfilter, j model.Job) (ergebnis, grund string) {
	if jobseite.KeineStelle(j.Titel, j.Text) || (j.TextRang == model.TextRangFirmenseite && jobseite.AndereSeite(j.Titel, j.Text)) {
		return model.VorfilterAus, jobseite.GrundKeineStelle
	}
	if j.Abgelaufen {
		return model.VorfilterAus, "Inserat abgelaufen"
	}

	for _, w := range bereinigt(c.KoTitel) {
		if ganzesWort(j.Titel, w) {
			return model.VorfilterAus, fmt.Sprintf("Titel enthält «%s»", w)
		}
	}

	// Ein Treffer genügt, daher auch bei «Musterstadt, Beispieldorf» korrekt.
	if strings.TrimSpace(j.Ort) == "" {
		if ort := auslandImTitel(j.Titel); ort != "" {
			return model.VorfilterAus, fmt.Sprintf("Ort «%s» liegt im Ausland", ort)
		}
	}
	regionen := bereinigt(c.Regionen)
	if ort := strings.TrimSpace(j.Ort); len(regionen) > 0 && ort != "" {
		if !enthaeltEines(ort, regionen) {
			return model.VorfilterAus, fmt.Sprintf("Ort «%s» liegt ausserhalb der Region", ort)
		}
	}

	// Ohne Inserat-Text (z. B. Stelle aus einer Job-Mail) muss der Titel selbst passen.
	// Kommt der Text später dazu, prüft die Neuprüfung nochmals, dann mit dem ganzen Inserat.
	var gruende []string
	stichworte := bereinigt(c.Stichworte)
	if len(stichworte) > 0 && strings.TrimSpace(j.Text) == "" && !TitelPasst(c, j) {
		return model.VorfilterAus, "Titel passt nicht zum Suchprofil"
	}
	if len(stichworte) > 0 && strings.TrimSpace(j.Text) != "" && !enthaeltEines(j.Titel+"\n"+j.Text, stichworte) {
		if !istITStelle(c, j) {
			return model.VorfilterAus, "Kein Stichwort aus dem Suchprofil im Inserat"
		}
		gruende = append(gruende, "IT, aber kein Stichwort")
	}

	if PensumZuTief(c.MinPensum, j) {
		gruende = append(gruende, fmt.Sprintf("Pensum %d %%, du suchst ab %d %%", j.PensumMax, c.MinPensum))
	}

	if len(gruende) > 0 {
		// Zwei Haken stehen in einem Grund; Art() liest den ersten.
		return model.VorfilterVorbehalt, strings.Join(gruende, " · ")
	}
	return model.VorfilterOK, ""
}

// PensumZuTief sagt, ob das Pensum der Stelle das Mindestpensum nicht erreicht.
// Nur das Maximum zählt: «60–100 %» ist okay. Unbekannt (0) ist nie zu tief.
func PensumZuTief(minPensum int, j model.Job) bool {
	return j.PensumMax > 0 && j.PensumMax < minPensum
}

// IstIT sagt, ob eine Stelle zur IT gehört: ein Stichwort aus dem Suchprofil kommt vor oder der Titel ist klar IT.
// Nur für Vorgaben im Dashboard (Beilagen), nicht für das Aussortieren.
func IstIT(c config.Vorfilter, j model.Job) bool {
	stichworte := bereinigt(c.Stichworte)
	return (len(stichworte) > 0 && enthaeltEines(j.Titel+"\n"+j.Text, stichworte)) || istITStelle(c, j)
}

// istITStelle sagt, ob der Titel klar IT ist. Lehrpersonen und Dozierende nie. Projektleitung nur,
// wenn die Firma eine IT-Firma ist (der Titel selbst enthält dann keinen IT-Begriff, sonst träfe schon der erste Test).
func istITStelle(c config.Vorfilter, j model.Job) bool {
	if istLehre(j.Titel) {
		return false
	}
	titel := strings.ToLower(j.Titel)
	begriffe := itBegriffe(c)
	if trifftITBegriff(j.Titel, begriffe) {
		return true
	}
	for _, w := range strings.Split(projektWoerter, "|") {
		if strings.Contains(titel, w) {
			// shortcut: IT-Firma heisst nur, dass der Firmenname einen IT-Begriff enthält; kein Branchenverzeichnis.
			return trifftITBegriff(j.Firma, begriffe)
		}
	}
	return false
}

func istLehre(titel string) bool { return enthaeltEines(titel, strings.Fields(lehrWoerter)) }

// itBegriffe sind die IT-Begriffe aus config.yaml, sonst die Vorgabe.
func itBegriffe(c config.Vorfilter) []string {
	if b := bereinigt(c.ITTitel); len(b) > 0 {
		return b
	}
	return ITTitelVorgabe
}

// trifftITBegriff: kurze Begriffe (bis 4 Zeichen) und «Linux» nur als ganzes Wort, damit «IT» nicht in «Digital» trifft;
// längere auch als Wortteil, damit «Cloud» in «Cloud-Engineer» und «Informatik» in «Informatiker» trifft.
func trifftITBegriff(text string, begriffe []string) bool {
	for _, b := range begriffe {
		if utf8.RuneCountInString(b) <= 4 || strings.EqualFold(b, "Linux") {
			if ganzesWort(text, b) {
				return true
			}
		} else if strings.Contains(strings.ToLower(text), strings.ToLower(b)) {
			return true
		}
	}
	return false
}

// bereinigt wirft leere Einträge weg: ein leerer String würde sonst überall
// «enthalten» sein und alles treffen.
func bereinigt(liste []string) []string {
	var aus []string
	for _, s := range liste {
		if s = strings.TrimSpace(s); s != "" {
			aus = append(aus, s)
		}
	}
	return aus
}

// enthaeltEines prüft ohne Gross-/Kleinschreibung, ob ein Eintrag als Teilwort vorkommt.
func enthaeltEines(text string, eintraege []string) bool {
	text = strings.ToLower(text)
	for _, e := range eintraege {
		if strings.Contains(text, strings.ToLower(e)) {
			return true
		}
	}
	return false
}

// ganzesWort sucht wort im text ohne Gross-/Kleinschreibung, aber nur als
// ganzes Wort: «Senior» trifft «Senior Engineer», nicht «Seniorenbetreuer».
// strings.ToLower und unicode.IsLetter kennen Umlaute (Unicode, nicht nur ASCII).
// shortcut: «Leiterin» trifft «Leiter» nicht, dann beide in ko_titel eintragen.
func ganzesWort(text, wort string) bool {
	text, wort = strings.ToLower(text), strings.ToLower(wort)
	for ab := 0; ab < len(text); {
		i := strings.Index(text[ab:], wort)
		if i < 0 {
			return false
		}
		start := ab + i
		ende := start + len(wort)
		if !buchstabeVor(text, start) && !buchstabeNach(text, ende) {
			return true
		}
		ab = start + 1
		// An den nächsten Rune-Anfang springen, damit wir nie mitten in einem Zeichen starten.
		for ab < len(text) && !runeStart(text[ab]) {
			ab++
		}
	}
	return false
}

func runeStart(b byte) bool { return b&0xC0 != 0x80 }

func istWortZeichen(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func buchstabeVor(s string, pos int) bool {
	r, n := utf8.DecodeLastRuneInString(s[:pos])
	return n > 0 && istWortZeichen(r)
}

func buchstabeNach(s string, pos int) bool {
	for _, r := range s[pos:] {
		return istWortZeichen(r)
	}
	return false
}

// Arten der Gründe, nach denen das Dashboard gruppiert. Der Grundtext enthält Wörter aus dem
// Profil und Ortsnamen und taugt nicht als Schlüssel. ArtITOhneStichwort gibt es nur bei «vorbehalt»;
// ArtPensum bei «vorbehalt» (und bei alten «aus»-Zeilen vor der Neuprüfung).
const (
	ArtAbgelaufen      = "abgelaufen"
	ArtTitel           = "titel"
	ArtPensum          = "pensum"
	ArtOrt             = "ort"
	ArtStichwort       = "stichwort"
	ArtITOhneStichwort = "it_ohne_stichwort"
	ArtTitelProfil     = "titel_profil" // ohne Text: der Titel passt nicht zum Suchprofil
	ArtKeineStelle     = "keine_stelle" // Jobseite, Menüpunkt oder Initiativbewerbung
	ArtAndere          = "andere"
)

// Art ordnet den Grundtext von Pruefen einer Art zu; alles Unbekannte (auch ein leerer Grund) ist «andere».
func Art(grund string) string {
	switch {
	case grund == jobseite.GrundKeineStelle:
		return ArtKeineStelle
	case strings.HasPrefix(grund, "Titel passt nicht"):
		return ArtTitelProfil
	case grund == "Inserat abgelaufen":
		return ArtAbgelaufen
	case strings.HasPrefix(grund, "Titel enthält"):
		return ArtTitel
	case strings.HasPrefix(grund, "IT, aber kein Stichwort"):
		return ArtITOhneStichwort
	case strings.HasPrefix(grund, "Pensum "):
		return ArtPensum
	case strings.HasPrefix(grund, "Ort «"):
		return ArtOrt
	case strings.HasPrefix(grund, "Kein Stichwort"):
		return ArtStichwort
	}
	return ArtAndere
}
