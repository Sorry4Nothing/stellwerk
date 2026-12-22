package vorfilter

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// maxProfilBytes begrenzt die Profil-Datei; sie ist klein, alles darüber ist ein Fehler.
const maxProfilBytes = 256 << 10

// Profil sind die Regeln, die sich aus dem Suchprofil (Markdown) eindeutig ablesen lassen.
// Was unklar ist, fehlt hier absichtlich: der Vorfilter sortiert nur klar Unpassendes aus.
type Profil struct {
	KoTitel    []string // aus «## K.o.»: einzelne Wörter, die im Titel ausschliessen
	MinPensum  int      // aus «Pensum unter N %»; 0 = keine Angabe
	Stichworte []string // aus «## Gesucht»: nur einzelne Wörter, siehe stichworteAus
}

var pensumUnter = regexp.MustCompile(`(?i)^pensum\s+unter\s+(\d{1,3})\s*%?$`)

// ProfilParsen liest den Text eines Suchprofils. Abschnitte sind «## Name»-Überschriften;
// nur «Gesucht» und «K.o.» zählen, alles andere (Rahmen, Match, Texte) wird ignoriert.
// «Rahmen» ist bewusst nicht Quelle: dort stehen Vorschläge, keine Regeln.
func ProfilParsen(text string) Profil {
	var p Profil
	abschnitt := ""
	for _, zeile := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		zeile = strings.TrimSpace(zeile)
		if k, ok := strings.CutPrefix(zeile, "##"); ok && !strings.HasPrefix(k, "#") {
			// Erstes Wort der Überschrift, ohne Punkte: «K.o.» -> «ko», «Rahmen (Vorschlag)» -> «rahmen».
			abschnitt = ""
			if f := strings.Fields(k); len(f) > 0 {
				abschnitt = strings.ToLower(strings.ReplaceAll(f[0], ".", ""))
			}
			continue
		}
		punkt := strings.TrimSpace(strings.TrimLeft(zeile, "-*"))
		if punkt == "" {
			continue
		}
		switch abschnitt {
		case "ko":
			p.koZeile(punkt)
		case "gesucht":
			if zeile[0] == '-' || zeile[0] == '*' { // nur Aufzählungspunkte, keine freie Prosa
				p.Stichworte = append(p.Stichworte, stichworteAus(punkt)...)
			}
		}
	}
	p.KoTitel, p.Stichworte = ohneDoppelte(p.KoTitel), ohneDoppelte(p.Stichworte)
	return p
}

// koZeile liest eine K.o.-Zeile: Kriterien mit Komma getrennt.
func (p *Profil) koZeile(zeile string) {
	for _, k := range strings.Split(zeile, ",") {
		k = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(k), "."))
		if m := pensumUnter.FindStringSubmatch(k); m != nil {
			fmt.Sscan(m[1], &p.MinPensum)
			continue
		}
		// «Senior/Leitung» sind zwei Wörter. Alles mit Leerzeichen («ausserhalb der Region»,
		// «Inserat abgelaufen») ist kein Titelwort: die Regionen und das Ablaufdatum
		// prüft der Vorfilter ohnehin selbst.
		for _, w := range strings.Split(k, "/") {
			if einzelnesWort(w) {
				p.KoTitel = append(p.KoTitel, strings.TrimSpace(w))
			}
		}
	}
}

// stichworteAus leitet Stichworte aus einer Aufzählungszeile ab, nur wenn es eindeutig ist:
// Zeilen mit Doppelpunkt sind Prosa («Firmen in der Umgebung: ...») und fallen ganz weg.
// Von den kommagetrennten Teilen zählen nur einzelne Wörter; «Web/Full-Stack», «Schul-»
// oder «Gemeinde- und Kantons-IT» sind unklar und fallen weg. Ein Wort mit Bindestrich
// («ICT-Support») gilt auch mit Leerzeichen («ICT Support»), wie es im Inserat steht.
// shortcut: Wortstämme fehlen («Applikationsentwicklung» findet «Applikationsentwickler» nicht),
// dann Stichwörter im Dashboard ergänzen.
func stichworteAus(zeile string) []string {
	if strings.Contains(zeile, ":") {
		return nil
	}
	var aus []string
	for _, t := range strings.Split(zeile, ",") {
		t = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(t), "."))
		if !einzelnesWort(t) || strings.HasSuffix(t, "-") {
			continue
		}
		aus = append(aus, t)
		if strings.Contains(t, "-") {
			aus = append(aus, strings.ReplaceAll(t, "-", " "))
		}
	}
	return aus
}

// einzelnesWort: 3 bis 40 Buchstaben, Ziffern oder Bindestriche, ohne Leerzeichen und Schrägstrich.
func einzelnesWort(s string) bool {
	s = strings.TrimSpace(s)
	n := 0
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
			return false
		}
		n++
	}
	return n >= 3 && n <= 40 && !strings.HasPrefix(s, "-")
}

func ohneDoppelte(l []string) []string {
	var aus []string
	gesehen := map[string]bool{}
	for _, s := range l {
		if k := strings.ToLower(s); !gesehen[k] {
			gesehen[k] = true
			aus = append(aus, s)
		}
	}
	return aus
}

// ProfilDatei liest das Suchprofil und merkt sich das Ergebnis, bis sich die Datei
// ändert (Zeit und Grösse). So wirkt eine Änderung ohne Neustart, und der Vorfilter
// kostet pro Stelle nur einen stat-Aufruf. Pfad kommt aus der Konfiguration, nie vom Client.
type ProfilDatei struct {
	Pfad string // leer = nicht eingerichtet
	Log  *slog.Logger

	mu      sync.Mutex
	stand   time.Time
	groesse int64
	profil  Profil
	gelesen bool
	fehler  string // letzte gemeldete Störung, damit sie nicht bei jeder Stelle im Log steht
}

// Lesen gibt die Regeln aus dem Profil zurück. Fehlt die Datei oder ist sie kaputt,
// steht eine Warnung im Log (nur der Fehler, nie der Inhalt) und die Regeln sind leer:
// der Vorfilter läuft mit den übrigen Quellen weiter.
func (p *ProfilDatei) Lesen() Profil {
	if p == nil || p.Pfad == "" {
		return Profil{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	fi, err := os.Stat(p.Pfad)
	if err != nil {
		return p.stoerung(err)
	}
	if p.gelesen && fi.ModTime().Equal(p.stand) && fi.Size() == p.groesse {
		return p.profil
	}
	f, err := os.Open(p.Pfad)
	if err != nil {
		return p.stoerung(err)
	}
	defer f.Close()
	roh, err := io.ReadAll(io.LimitReader(f, maxProfilBytes+1))
	if err != nil {
		return p.stoerung(err)
	}
	if len(roh) > maxProfilBytes {
		return p.stoerung(fmt.Errorf("Datei grösser als %d KB", maxProfilBytes>>10))
	}
	p.profil, p.stand, p.groesse, p.gelesen, p.fehler = ProfilParsen(string(roh)), fi.ModTime(), fi.Size(), true, ""
	return p.profil
}

func (p *ProfilDatei) stoerung(err error) Profil {
	p.gelesen, p.profil = false, Profil{}
	if err.Error() != p.fehler {
		p.fehler = err.Error()
		l := p.Log
		if l == nil {
			l = slog.Default()
		}
		l.Warn("Profil-Datei nicht lesbar, Vorfilter läuft ohne sie", "fehler", err)
	}
	return Profil{}
}
