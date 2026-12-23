package model

import (
	"fmt"
	"regexp"
	"strconv"
)

// MinTitelanfang ist die Mindestzahl Wörter im kürzeren Titel (nach Entfernen von Pensum, Geschlecht
// und Füllwörtern). Ein einzelnes Wort wie «Engineer» oder «Entwickler» ist der Anfang von sehr vielen
// verschiedenen Stellen derselben Firma; erst zwei Wörter («Software Engineer») benennen eine Rolle.
const MinTitelanfang = 2

// Gründe, warum zwei Stellen mit Titelanfang trotzdem getrennt bleiben.
const (
	GrundStufe  = "Stufe oder Zahl nur in einem Titel"
	GrundPensum = "Pensum widerspricht"
)

// pensumTitelAnfang liest «80-100%», «80%-100%», «(80–100 %)» oder «- 100%». Das Steuerzeichen
// U+0096 steht für den Windows-Gedankenstrich.
var pensumTitelAnfang = regexp.MustCompile(`\b(\d{2,3})\s*%?\s*(?:[-–\x{96}]|bis)\s*(\d{2,3})\s*%|\b(\d{2,3})\s*%`)

// pensumDesTitels liest das Pensum aus dem Titel, wenn dort genau eine Angabe steht. Sonst 0, 0.
// (Eine eigene kleine Fassung für die Titelanfang-Regel; sie kann später mit dem Leser im Mail-Paket zusammenfallen.)
func pensumDesTitels(titel string) (min, max int) {
	t := pensumTitelAnfang.FindAllStringSubmatch(titel, -1)
	if len(t) != 1 {
		return 0, 0
	}
	if t[0][3] != "" {
		min, _ = strconv.Atoi(t[0][3])
		max = min
	} else {
		min, _ = strconv.Atoi(t[0][1])
		max, _ = strconv.Atoi(t[0][2])
	}
	if min < 10 || max > 100 || min > max {
		return 0, 0
	}
	return min, max
}

// TitelanfangStelle ist, was die Regel «ein Titel ist der Anfang des anderen» von einer Stelle braucht.
type TitelanfangStelle struct {
	M        Merkmale
	Titel    string
	pensumLo int // Pensum der Stelle, sonst aus dem Titel; 0 = unbekannt
	pensumHi int
}

// NeueTitelanfangStelle bereitet eine Stelle vor. pensumMin und pensumMax sind die Werte der Stelle
// (0 = unbekannt); fehlen sie, zählt eine eindeutige Angabe im Titel.
func NeueTitelanfangStelle(firma, titel, ort string, pensumMin, pensumMax int) TitelanfangStelle {
	s := TitelanfangStelle{M: NeueMerkmale(firma, titel, ort), Titel: titel, pensumLo: pensumMin, pensumHi: pensumMax}
	if s.pensumLo == 0 && s.pensumHi == 0 {
		s.pensumLo, s.pensumHi = pensumDesTitels(titel)
	} else if s.pensumHi == 0 {
		s.pensumHi = s.pensumLo
	} else if s.pensumLo == 0 {
		s.pensumLo = s.pensumHi
	}
	return s
}

// TitelanfangErgebnis ist das Urteil der Regel für zwei Stellen.
type TitelanfangErgebnis struct {
	Anfang bool   // gleiche Firma, gleicher oder leerer Ort, und der kürzere Titel ist der Anfang des längeren
	AKurz  bool   // der Titel von a ist der kürzere (nur bei Anfang)
	Grund  string // nicht leer: es gibt einen Widerspruch (GrundStufe, GrundPensum mit Werten); die Stellen bleiben getrennt
}

// Paar sagt, ob die Stellen zusammengefasst werden dürfen.
func (e TitelanfangErgebnis) Paar() bool { return e.Anfang && e.Grund == "" }

// Titelanfang prüft: gleiche Firma (FirmaKey, nie leer), gleicher oder leerer Ort, und die Wörter des
// kürzeren Titels sind der Anfang (Präfix der geordneten Wortfolge) des längeren, mindestens
// MinTitelanfang Wörter und echt kürzer. Ein Widerspruch verhindert das Zusammenfassen:
//   - Stufe: ein Stufenwort (titelStufen) oder eine Zahl im Rest des längeren Titels, nach dem Anfang.
//     «Software Engineer» und «Software Engineer Senior Backend» sind zwei Stellen.
//   - Pensum: haben beide eines (eigenes oder aus dem Titel) und überschneiden sich die Bereiche nicht,
//     etwa 60 gegen 100. «80-100» und «100» überschneiden sich. Fehlt es einer Seite, ist das kein Widerspruch.
func (a TitelanfangStelle) Titelanfang(b TitelanfangStelle) TitelanfangErgebnis {
	if a.M.Firma == "" || a.M.Firma != b.M.Firma || !ortGleich(a.M, b.M) {
		return TitelanfangErgebnis{}
	}
	kurz, lang, aKurz, kurzMenge := a.M.Folge, b.M.Folge, true, a.M.Woerter
	if len(kurz) > len(lang) {
		kurz, lang, aKurz, kurzMenge = lang, kurz, false, b.M.Woerter
	}
	if len(kurz) < MinTitelanfang || len(kurz) == len(lang) {
		return TitelanfangErgebnis{}
	}
	for i, w := range kurz {
		if lang[i] != w {
			return TitelanfangErgebnis{}
		}
	}
	e := TitelanfangErgebnis{Anfang: true, AKurz: aKurz}
	for _, w := range lang[len(kurz):] {
		if !kurzMenge[w] && (titelStufen[w] || hatZiffer(w)) {
			e.Grund = GrundStufe
			return e
		}
	}
	if a.pensumLo > 0 && b.pensumLo > 0 && (a.pensumHi < b.pensumLo || b.pensumHi < a.pensumLo) {
		k, l := a, b // im Text zuerst die Stelle mit dem kürzeren Titel
		if !aKurz {
			k, l = b, a
		}
		e.Grund = fmt.Sprintf("%s (%s gegen %s)", GrundPensum, pensumText(k), pensumText(l))
	}
	return e
}

func pensumText(s TitelanfangStelle) string {
	if s.pensumLo == s.pensumHi {
		return fmt.Sprintf("%d %%", s.pensumLo)
	}
	return fmt.Sprintf("%d–%d %%", s.pensumLo, s.pensumHi)
}
