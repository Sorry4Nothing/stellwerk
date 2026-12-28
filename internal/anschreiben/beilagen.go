package anschreiben

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Arten von Beilagen, die ein Inserat verlangen kann.
const (
	BeilageZeugnis = "zeugnis"
	BeilageDiplom  = "diplom"
)

const maxStelle = 300 // Zeichen der gezeigten Textstelle

// Die Muster laufen über Text mit «ss» statt «ß». Beide belegen zwei Bytes, die Stellen im Original bleiben gleich.
var (
	wortZeugnis = regexp.MustCompile(`(?i)^\p{L}*zeugnis(?:se|sen|ses|kopien?)?$`)
	// Diese Zeugnisse sagen nichts über frühere Arbeit.
	wortFremdesZeugnis = regexp.MustCompile(`(?i)führungs|leumunds|arzt|gesundheits`)
	wortDiplom         = regexp.MustCompile(`(?i)^(?:\p{L}*diplom(?:e|en|s|kopien?|urkunden?)?|\p{L}*(?:fähigkeits|abschluss)zeugnis(?:se|sen|ses)?|abschlüssen?|zertifikaten?|zertifikate?s?|\p{L}*ausbildungsnachweise?n?|diplomas|diploma|transcripts?)$`)
	wortAbschluss      = regexp.MustCompile(`(?i)^\p{L}*abschluss(?:es)?$`)
	wortEnglisch       = regexp.MustCompile(`(?i)^(?:certificates?|references?)$`)
	davorArbeit        = regexp.MustCompile(`(?i)(?:work|employment|employer|job)\s+$`)
	davorFremd         = regexp.MustCompile(`(?i)(?:ärztliche|polizeiliche|amtsärztliche)\p{L}*\s+$`)

	vollstaendig = regexp.MustCompile(`(?i)(?:vollständig|komplett)\p{L}*\s+(?:\p{L}+\s+)?(?:bewerbungsunterlagen|bewerbungsdossiers?|bewerbungsmappe|bewerbung)|(?:complete|full)\s+(?:application(?:\s+(?:documents|dossier|package|file))?|dossier)`)

	// Bitte, etwas zu schicken. «beilegen» und «Kopien» meinen sicher eine Beilage.
	klareBitte = regexp.MustCompile(`(?i)beileg|beizuleg|beigeleg|\blege?n?\s.*\bbei\b|beifüg|beizufüg|\bfüge?n?\s.*\b(?:bei|an)\b|\bkopien?\b|anhäng|\battach|\benclos`)
	bitte      = regexp.MustCompile(`(?i)\bsende|zusend|zuzusend|\bschick|zuschick|zuzuschick|einsend|einreich|einzureich|\breich(?:e|en|t)?\s.*\bein\b|hochlad|hochzulad|\blade?n?\s.*\bhoch\b|\binkl|\bsamt\b|bewerbungsunterlagen|bewerbungsdossier|\b(?:deine?n?|ihre?n?|eure?n?)\s+(?:unterlagen|dossier|bewerbung)\b|\bbitte\b|\bsend\b|\bsubmit|\bupload|\binclud|\bprovide\b|\bapplication\b`)
	wirSenden  = regexp.MustCompile(`(?i)\bwir\s+(?:\p{L}+\s+)?(?:senden|schicken)|\b(?:senden|schicken)\s+wir|\bwe\s+(?:will\s+)?(?:send|provide)`)
	briefTeil  = regexp.MustCompile(`(?i)lebenslauf|\bcv\b|curriculum|motivationsschreiben|motivationsbrief|anschreiben|begleitbrief|bewerbungsbrief|cover letter|\bresume\b`)

	anforderung = regexp.MustCompile(`(?i)\bverfüg|\bbringst\b|\bbringen\b|\bbesitz|abgeschlossen|absolvier|\bhast\b|\bhaben\b|\bausbildung\b|\bstudium\b|vorausgesetzt|von vorteil|wünschenswert|anerkannt|\byou have\b|\bdegree\b`)
	taetigkeit  = regexp.MustCompile(`(?i)\berstell|\bverfass|\bprüf|\bausstell|\bstellen?\s.*\baus\b|\bbearbeit|\bkontrollier|\bverwalt`)

	verneint     = regexp.MustCompile(`(?i)\bnicht\b|\bkeine?\p{L}*\b|\bohne\b|\bverzicht|\bstatt\b|\banstelle\b|\bgenüg|\boptional|\bfreiwillig|\bspäter\b|\berst\b|auf\s+(?:verlangen|anfrage|wunsch)|\bnot\b|\bno\b|\bdon['’]t\b|\bwithout\b|on request`)
	reicht       = regexp.MustCompile(`(?i)\breich(?:t|en)\b`)
	reichtEin    = regexp.MustCompile(`(?i)\bein$`)
	dochVerlangt = regexp.MustCompile(`(?i)nicht\s+(?:nur|zu\s+vergessen|vergessen)|vergiss|vergessen\s+sie|not\s+only|forget`)
	sonstNicht   = regexp.MustCompile(`(?i)\b(?:ohne|without)\b.*(?:nicht|not\b.*)\s*(?:berücksichtig|beachte|bearbeite|considered)|unvollständig`)
	gegensatz    = regexp.MustCompile(`(?i)^\s*(?:dafür|aber|sondern|jedoch|nur|bitte|sende\p{L}*|schick\p{L}*|but|please)\b`)
	eigenesDing  = regexp.MustCompile(`(?i)^\s*(?:und\s+|aber\s+)?(?:eine?|a|an)\s`)

	kopfBewerbung = regexp.MustCompile(`(?i)bewerbung|bewirb|bewerben|unterlagen|dossier|\bsende|\bschick|beileg|einreich|application|\bapply|documents`)
	kopfProfil    = regexp.MustCompile(`(?i)profil|anforderung|voraussetz|mitbring|bringst|bringen|aufgaben|bieten|erwarte|requirement|qualification`)
	aufzaehlung   = regexp.MustCompile(`^\s*(?:[-–•·*▪●✓]|\d+[.)])\s*`)
	alsDatei      = regexp.MustCompile(`(?i)pdf|word|datei|\bfile|anhang|beilage|kopie|scan|dokument|\bform|elektronisch|digital`)
	abkuerzung    = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:\p{L}|bzw|inkl|dipl|eidg|etc|evtl|ggf|ca|nr|usw|resp|allg)$`)
	trennung      = regexp.MustCompile(`[,;:()]|\s[–-]\s`)
)

type fund struct {
	stelle string
	arten  []string
}

// BeilagenVerlangt sucht im Inserat die Bitte um Zeugnisse oder Diplome. stelle ist der wörtliche Satz oder Listenpunkt
// (höchstens 300 Zeichen), leer heisst: nichts verlangt. Ein Diplom unter den Anforderungen ist keine Beilage.
// shortcut: feste Regeln statt Sprachverständnis; im Zweifel nichts, dann gilt der Standard des Nutzers.
func BeilagenVerlangt(inserat string) (stelle string, arten []string) {
	var beste fund
	kopf := false // die Zeilen gehören zu einer Liste von Bewerbungsunterlagen
	zeilen := absaetze(inserat)
	for i, z := range zeilen {
		text := strings.TrimSpace(z)
		punkt := aufzaehlung.MatchString(z)
		vorListe := !punkt && len(strings.Fields(text)) <= 8 && i+1 < len(zeilen) && aufzaehlung.MatchString(zeilen[i+1])
		if strings.HasSuffix(text, ":") || vorListe || kopfProfil.MatchString(text) && len(strings.Fields(text)) <= 8 {
			kopf = kopfBewerbung.MatchString(text) && !kopfProfil.MatchString(text) && !verneint.MatchString(text)
		} else if !punkt && len(strings.Fields(text)) > 8 {
			kopf = false
		}
		for _, satz := range saetze(aufzaehlung.ReplaceAllString(z, "")) {
			a, wo := satzArten(satz, kopf)
			for _, x := range a {
				if !slices.Contains(arten, x) {
					arten = append(arten, x)
				}
			}
			if len(a) > len(beste.arten) { // die Stelle zeigen, die am meisten verlangt
				beste = fund{ausschnitt(satz, wo), a}
			}
		}
	}
	slices.SortFunc(arten, func(a, b string) int { return strings.Compare(b, a) }) // zeugnis vor diplom
	return beste.stelle, arten
}

// absaetze trennt nach Zeilen. Eine Zeile, die klein weitergeht, gehört noch zum Satz davor.
func absaetze(s string) (out []string) {
	ende := -1 // Ende des letzten Absatzes in s
	anfang, pos := 0, 0
	for _, z := range strings.SplitAfter(s, "\n") {
		von := pos
		pos += len(z)
		text := strings.TrimSpace(z)
		if text == "" {
			ende = -1
			continue
		}
		r, _ := utf8.DecodeRuneInString(text)
		if ende >= 0 && unicode.IsLower(r) && !strings.HasSuffix(strings.TrimSpace(s[anfang:ende]), ":") {
			out[len(out)-1] = strings.TrimRight(s[anfang:pos], "\r\n")
		} else {
			anfang = von
			out = append(out, strings.TrimRight(z, "\r\n"))
		}
		ende = pos
	}
	return out
}

// saetze trennt nach Satzzeichen, denen etwas Grosses folgt, und lässt Abkürzungen ganz.
func saetze(s string) (out []string) {
	von := 0
	for i, r := range s {
		if !strings.ContainsRune(".!?", r) || i < von {
			continue
		}
		rest := s[i+1:]
		naechster, _ := utf8.DecodeRuneInString(strings.TrimSpace(rest))
		if rest == strings.TrimLeft(rest, " \t\u00a0") || unicode.IsLower(naechster) || r == '.' && abkuerzung.MatchString(s[von:i]) {
			continue
		}
		out = append(out, strings.TrimSpace(s[von:i+1]))
		von = i + 1
	}
	if rest := strings.TrimSpace(s[von:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

// satzArten nennt die Arten, die ein Satz verlangt, und wo im Satz die erste steht.
func satzArten(original string, inListe bool) (arten []string, wo int) {
	s := strings.ReplaceAll(original, "ß", "ss")
	merken := func(pos int, neu ...string) {
		if len(arten) == 0 {
			wo = pos
		}
		for _, a := range neu {
			if !slices.Contains(arten, a) {
				arten = append(arten, a)
			}
		}
	}
	doch := dochVerlangt.MatchString(s) || sonstNicht.MatchString(s)
	if p := vollstaendig.FindStringIndex(s); p != nil {
		teil, _ := teilsatzUm(s, p[0])
		if (doch || !abgelehnt(s, p[0])) && !taetigkeit.MatchString(teil) {
			merken(p[0], BeilageZeugnis, BeilageDiplom)
		}
	}
	ohneWir := wirSenden.ReplaceAllString(s, "")
	klar := klareBitte.MatchString(ohneWir)
	gebeten := inListe || klar || bitte.MatchString(ohneWir) || briefTeil.MatchString(s) || sonstNicht.MatchString(s)
	if !gebeten {
		return arten, wo
	}
	for _, p := range wortRegex.FindAllStringIndex(s, -1) {
		w := s[p[0]:p[1]]
		teil, _ := teilsatzUm(s, p[0])
		var art []string
		switch {
		case wortDiplom.MatchString(w), wortAbschluss.MatchString(w) && klareBitte.MatchString(teil):
			art = []string{BeilageDiplom}
		case wortZeugnis.MatchString(w) && !wortFremdesZeugnis.MatchString(w) && !davorFremd.MatchString(s[:p[0]]):
			art = []string{BeilageZeugnis}
		case wortEnglisch.MatchString(w) && davorArbeit.MatchString(s[:p[0]]):
			art = []string{BeilageZeugnis}
		case strings.HasPrefix(strings.ToLower(w), "certificate"):
			art = []string{BeilageZeugnis, BeilageDiplom} // das englische Wort meint beides
		default:
			continue
		}
		if taetigkeit.MatchString(teil) || !doch && abgelehnt(s, p[0]) {
			continue
		}
		if slices.Contains(art, BeilageDiplom) && (strings.HasPrefix(s[p[1]:], "-") || fachrichtung(s[p[1]:]) ||
			anforderung.MatchString(teil) && !klareBitte.MatchString(teil)) {
			continue
		}
		merken(p[0], art...)
	}
	return arten, wo
}

// fachrichtung: «Diplom als Informatiker» oder «Diplom in Informatik» ist eine Anforderung, «Diplom als PDF» nicht.
func fachrichtung(danach string) bool {
	w := strings.Fields(danach)
	if len(w) < 2 || !slices.Contains([]string{"als", "in", "im", "of", "der", "des"}, strings.ToLower(w[0])) || !strings.HasPrefix(danach, " ") {
		return false
	}
	return !alsDatei.MatchString(strings.Join(w[1:min(len(w), 4)], " "))
}

// teilsatzUm liefert den Teilsatz um pos und seine Nummer.
func teilsatzUm(s string, pos int) (string, int) {
	teile := teilsaetze(s)
	von := 0
	for i, t := range teile {
		if pos < von+len(t) {
			return t, i
		}
		von += len(t)
	}
	return s, 0
}

// teilsaetze zerlegt lückenlos: jedes Trennzeichen bleibt am Ende seines Teils.
func teilsaetze(s string) (out []string) {
	von := 0
	for _, p := range trennung.FindAllStringIndex(s, -1) {
		out = append(out, s[von:p[1]])
		von = p[1]
	}
	return append(out, s[von:])
}

// abgelehnt: der Teilsatz sagt, dass es das nicht braucht. In einer Aufzählung («keine Zeugnisse, Diplome», «Zeugnisse,
// Diplome sind nicht nötig») gilt das auch für die kurzen Glieder daneben.
func abgelehnt(s string, pos int) bool {
	teile := teilsaetze(s)
	_, i := teilsatzUm(s, pos)
	nein := func(t string) bool {
		t = strings.TrimRight(t, " ,;:().!?–-")
		return verneint.MatchString(t) || reicht.MatchString(t) && !reichtEin.MatchString(t)
	}
	kurz := func(t string) bool { return len(strings.Fields(t)) <= 5 }
	if nein(teile[i]) {
		return true
	}
	if !kurz(teile[i]) {
		return false
	}
	for k := i + 1; k < len(teile) && !eigenesDing.MatchString(teile[k]) && !gegensatz.MatchString(teile[k]); k++ {
		// «keine Fotos» daneben betrifft nur die Fotos.
		if nein(teile[k]) {
			return !strings.HasPrefix(strings.ToLower(strings.TrimSpace(teile[k])), "kein")
		}
		if !kurz(teile[k]) {
			break
		}
	}
	for k := i; k > 0 && kurz(teile[k]) && !gegensatz.MatchString(teile[k]); k-- {
		if nein(teile[k-1]) {
			return true
		}
	}
	return false
}

// ausschnitt kürzt einen langen Satz auf wörtlichen Text um die Fundstelle, an Wortgrenzen.
func ausschnitt(satz string, wo int) string {
	r := []rune(satz)
	if len(r) <= maxStelle {
		return satz
	}
	von := max(0, min(utf8.RuneCountInString(satz[:wo])-maxStelle/2, len(r)-maxStelle))
	bis := von + maxStelle
	for von > 0 && von < bis && !unicode.IsSpace(r[von-1]) {
		von++
	}
	for bis < len(r) && bis > von && !unicode.IsSpace(r[bis]) {
		bis--
	}
	return strings.TrimSpace(string(r[von:bis]))
}

var (
	dateiKeinZeugnis = regexp.MustCompile(`(?:fähigkeits|faehigkeits|führungs|fuehrungs|leumunds|arzt|gesundheits|abschluss|bachelor|master)[^\p{L}]*zeugnis|ärztlich|aerztlich`)
	dateiZeugnis     = regexp.MustCompile(`zeugnis|(?:work|employment)[^\p{L}]*(?:certificate|reference)`)
	dateiDiplom      = regexp.MustCompile(`diplom(?:e|en|a|as)?(?:[^\p{L}]|$)|diplom(?:kopie|urkunde)|(?:fähigkeits|faehigkeits|abschluss)[^\p{L}]*zeugnis|(?:^|[^\p{L}])efz(?:[^\p{L}]|$)|lehrabschluss|(?:bachelor|master)[^\p{L}]*(?:urkunde|zeugnis|degree)`)
)

// BeilagenVorschlag nennt die Dateien der Ablage, deren Name sicher zu einer verlangten Art passt. Es bleibt ein
// Vorschlag: gewählt wird nur, was der Nutzer ankreuzt.
func BeilagenVorschlag(arten, vorhanden []string) []string {
	out := []string{}
	for _, datei := range vorhanden {
		n := strings.ToLower(strings.ReplaceAll(datei, "ß", "ss"))
		if i := strings.LastIndex(n, "."); i > 0 {
			n = n[:i]
		}
		zeugnis := dateiZeugnis.MatchString(dateiKeinZeugnis.ReplaceAllString(n, ""))
		if zeugnis && slices.Contains(arten, BeilageZeugnis) || dateiDiplom.MatchString(n) && slices.Contains(arten, BeilageDiplom) {
			out = append(out, datei)
		}
	}
	return out
}
