package profil

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Lesen macht aus dem Text eines Lebenslaufs einen Profil-Kandidaten. Es gibt
// kein Sprachmodell auf dem Server: der Parser erkennt Überschriften (Kenntnisse,
// Erfahrung, Sprachen ...), Kontaktzeilen und Zeiträume. Was er nicht sicher
// erkennt, lässt er weg. Der Kandidat überschreibt nichts, er wird nur mit dem
// Profil verglichen (siehe Unterschiede).
func Lesen(text string) Profil {
	p := Leer()
	zeilen := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	abschnitt := ""
	stufe := ""
	var station *Station
	var kopf []string // Zeilen vor der ersten Überschrift
	abschliessen := func() {
		if station != nil && station.Aufgabe != "" && len(p.Erfahrung) < maxStationen {
			p.Erfahrung = append(p.Erfahrung, *station)
		}
		station = nil
	}

	for i := 0; i < len(zeilen); i++ {
		z := bereinigt(zeilen[i])
		if z == "" {
			continue
		}
		if k, ok := ueberschrift(z); ok {
			abschliessen()
			abschnitt, stufe = k, ""
			// «Sprachen: Deutsch, Englisch» steht oft in einer Zeile.
			if _, rest, ok := strings.Cut(z, ":"); ok && strings.TrimSpace(rest) != "" {
				if abschnitt == "kenntnisse" {
					kenntnisZeile(&p, rest, &stufe)
				} else {
					angabeZeile(&p, z)
				}
			}
			continue
		}
		if abschnitt == "" {
			kopf = append(kopf, z)
		}
		kontakt(&p, z)

		switch abschnitt {
		case "kenntnisse":
			kenntnisZeile(&p, z, &stufe)
		case "erfahrung":
			if zr, rest, ok := zeitraumAmAnfang(z); ok {
				abschliessen()
				station = &Station{Zeitraum: zr, Aufgabe: kuerzen(rest, maxKurz)}
				if rest == "" { // Zeitraum allein in der Zeile: die Aufgabe folgt
					station.Aufgabe = ""
				}
			} else if station != nil {
				if station.Aufgabe == "" {
					station.Aufgabe = kuerzen(z, maxKurz)
				} else if len(station.Betrieb) < maxLang {
					station.Betrieb = kuerzen(strings.TrimSpace(station.Betrieb+" "+z), maxLang)
				}
			}
		case "", "angaben", "sprachen":
			angabeZeile(&p, z)
			if abschnitt == "sprachen" && !strings.Contains(z, ":") && p.Angaben.Sprachen == "" {
				p.Angaben.Sprachen = kuerzen(z, maxKurz)
			}
		}
	}
	abschliessen()
	kopfLesen(&p, kopf)
	// Nur gültige Werte gehen weiter; alles andere fällt weg.
	return saeubern(p)
}

var (
	reMail   = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
	reTelNr  = regexp.MustCompile(`(?:\+|00)\d{2}[\d ]{8,13}\d|\b0\d{2}[ ]?\d{3}[ ]?\d{2}[ ]?\d{2}\b`)
	rePLZOrt = regexp.MustCompile(`^\d{4}\s+(\p{Lu}[\p{L} .\-]{1,40})$`)
	// Zeitraum am Zeilenanfang: «2021–2025», «03.2021 - heute», «2024».
	reZeitraum = regexp.MustCompile(`(?i)^((?:\d{1,2}[./])?\d{4})\s*(?:[–—-]\s*((?:\d{1,2}[./])?\d{4}|heute|jetzt|aktuell|present|today))?\s*[:|,]?\s*(.*)$`)
	reLabel    = regexp.MustCompile(`^([\p{L}.\- ]{2,25}):\s*(.*)$`)
)

// bereinigt entfernt Markdown-Zeichen, Aufzählungszeichen und Leerraum am Rand.
func bereinigt(z string) string {
	z = strings.TrimSpace(z)
	z = strings.TrimLeft(z, "#*>•·▪●◦-–— \t")
	z = strings.ReplaceAll(z, "**", "")
	z = strings.ReplaceAll(z, "__", "")
	z = strings.ReplaceAll(z, "\t", " ")
	return strings.TrimSpace(z)
}

// ueberschrift erkennt Abschnittsüberschriften. Eine Überschrift ist kurz und
// beginnt mit einem bekannten Wort, optional mit «: Inhalt».
func ueberschrift(z string) (string, bool) {
	kopf, _, _ := strings.Cut(z, ":")
	kopf = strings.ToLower(strings.TrimSpace(kopf))
	if utf8.RuneCountInString(kopf) > 40 {
		return "", false
	}
	switch kopf {
	case "kenntnisse", "kompetenzen", "fähigkeiten", "faehigkeiten", "skills", "technologien", "it-kenntnisse",
		"technische kenntnisse", "fachkenntnisse", "it-skills", "kenntnisse und fähigkeiten":
		return "kenntnisse", true
	case "berufserfahrung", "erfahrung", "werdegang", "beruflicher werdegang", "stationen", "ausbildung",
		"berufserfahrung und ausbildung", "ausbildung und erfahrung", "lebenslauf", "laufbahn":
		return "erfahrung", true
	case "sprachen", "sprachkenntnisse":
		return "sprachen", true
	case "kontakt", "persönliche daten", "personalien", "angaben", "persönliches", "zur person":
		return "angaben", true
	case "interessen", "hobbys", "hobbies", "referenzen", "weiterbildung", "weiterbildungen", "zertifikate",
		"projekte", "profil", "kurzprofil", "über mich":
		return "andere", true
	}
	return "", false
}

// stufeAus erkennt Stufenwörter, auch aus anderen Lebensläufen («Basis», «Experte»).
func stufeAus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "im alltag", "alltag", "täglich", "taeglich", "sehr gut", "experte", "expertenwissen", "hohe kompetenz":
		return Alltag
	case "gut", "erweitert", "fortgeschritten", "gute kenntnisse", "solide":
		return Gut
	case "grundlagen", "basis", "grundkenntnisse", "grundkenntnis", "erste erfahrungen", "einsteiger":
		return Grundlagen
	}
	return ""
}

func kenntnisZeile(p *Profil, z string, stufe *string) {
	if s := stufeAus(z); s != "" { // Zeile besteht nur aus dem Stufenwort
		*stufe = s
		return
	}
	liste := z
	s := *stufe
	if l, rest, ok := strings.Cut(z, ":"); ok {
		if st := stufeAus(l); st != "" {
			s, liste = st, rest
			*stufe = st
		}
	}
	if strings.HasSuffix(strings.TrimSpace(liste), ".") && len(strings.Fields(liste)) > 6 {
		return // ein Satz, keine Liste
	}
	for _, teil := range strings.FieldsFunc(liste, func(r rune) bool { return r == ',' || r == ';' || r == '|' || r == '•' || r == '·' }) {
		n := strings.TrimSpace(bereinigt(teil))
		// Kurze Begriffe sind Kenntnisse, ganze Sätze nicht.
		if n == "" || utf8.RuneCountInString(n) > 40 || len(strings.Fields(n)) > 4 || strings.HasSuffix(n, ".") && len(strings.Fields(n)) > 2 {
			continue
		}
		if !hatKenntnis(*p, n) && len(p.Kenntnisse) < maxKenntnisse {
			p.Kenntnisse = append(p.Kenntnisse, Kenntnis{Name: n, Stufe: s})
		}
	}
}

func hatKenntnis(p Profil, name string) bool {
	for _, k := range p.Kenntnisse {
		if schluessel(k.Name) == schluessel(name) {
			return true
		}
	}
	return false
}

// kontakt holt E-Mail und Telefon aus jeder Zeile, solange das Feld noch leer ist.
func kontakt(p *Profil, z string) {
	if p.Angaben.Email == "" {
		p.Angaben.Email = reMail.FindString(z)
	}
	if p.Angaben.Telefon == "" {
		if m := reTelNr.FindString(z); m != "" && !reZeitraum.MatchString(z) {
			p.Angaben.Telefon = strings.TrimSpace(m)
		}
	}
	if p.Angaben.Wohnort == "" {
		if m := rePLZOrt.FindStringSubmatch(z); m != nil {
			p.Angaben.Wohnort = strings.TrimSpace(m[1])
		}
	}
}

// angabeZeile liest «Wohnort: ...», «Sprachen: ...» und ähnliche Zeilen.
func angabeZeile(p *Profil, z string) {
	m := reLabel.FindStringSubmatch(z)
	if m == nil {
		return
	}
	wert := kuerzen(strings.TrimSpace(m[2]), maxKurz)
	if wert == "" {
		return
	}
	set := func(ziel *string) {
		if *ziel == "" {
			*ziel = wert
		}
	}
	switch strings.ToLower(strings.TrimSpace(m[1])) {
	case "name":
		set(&p.Name)
	case "wohnort", "ort", "wohnhaft in", "adresse":
		set(&p.Angaben.Wohnort)
	case "sprachen", "sprachkenntnisse":
		set(&p.Angaben.Sprachen)
	case "ausweis", "führerausweis", "fuehrerausweis", "führerschein", "mobilität":
		set(&p.Angaben.Ausweis)
	case "verfügbar ab", "verfuegbar ab", "eintritt", "verfügbarkeit", "eintrittsdatum":
		set(&p.Angaben.VerfuegbarAb)
	case "pensum", "arbeitspensum", "beschäftigungsgrad":
		set(&p.Angaben.Pensum)
	case "e-mail", "email", "mail":
		set(&p.Angaben.Email)
	case "telefon", "tel", "tel.", "mobile", "mobil", "handy", "natel":
		set(&p.Angaben.Telefon)
	case "beruf", "titel", "berufsbezeichnung":
		set(&p.Titel)
	}
}

// kopfLesen: die erste Zeile ist der Name, die zweite die Berufsbezeichnung,
// sofern sie keine Kontaktzeile ist.
func kopfLesen(p *Profil, kopf []string) {
	var nutz []string
	for _, z := range kopf {
		if reMail.MatchString(z) || reTelNr.MatchString(z) || rePLZOrt.MatchString(z) || reLabel.MatchString(z) {
			continue
		}
		nutz = append(nutz, z)
	}
	if p.Name == "" && len(nutz) > 0 && len(strings.Fields(nutz[0])) <= 5 && utf8.RuneCountInString(nutz[0]) <= 60 {
		p.Name = nutz[0]
		nutz = nutz[1:]
	}
	if p.Titel == "" && len(nutz) > 0 && utf8.RuneCountInString(nutz[0]) <= 100 {
		p.Titel = nutz[0]
	}
}

// zeitraumAmAnfang trennt «2021–2025 Aufgabe» in Zeitraum und Rest.
func zeitraumAmAnfang(z string) (zeitraum, rest string, ok bool) {
	m := reZeitraum.FindStringSubmatch(z)
	if m == nil {
		return "", "", false
	}
	zeitraum = m[1]
	if m[2] != "" {
		zeitraum += "–" + m[2]
	}
	return zeitraum, strings.TrimSpace(m[3]), true
}

func kuerzen(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max]))
	}
	return s
}

// saeubern wirft alles weg, was Pruefen ablehnen würde, statt den ganzen Kandidaten zu verwerfen.
func saeubern(p Profil) Profil {
	gut := func(v string, max int) bool { _, err := text("", v, max); return err == nil }
	out := Leer()
	if gut(p.Name, maxKurz) {
		out.Name = strings.TrimSpace(p.Name)
	}
	if gut(p.Titel, maxKurz) {
		out.Titel = strings.TrimSpace(p.Titel)
	}
	for _, k := range p.Kenntnisse {
		if gut(k.Name, 60) && k.Name != "" {
			out.Kenntnisse = append(out.Kenntnisse, k)
		}
	}
	for _, s := range p.Erfahrung {
		if gut(s.Aufgabe, maxKurz) && gut(s.Betrieb, maxLang) && gut(s.Zeitraum, 40) && s.Aufgabe != "" {
			out.Erfahrung = append(out.Erfahrung, s)
		}
	}
	a := &out.Angaben
	for _, f := range []struct {
		in  string
		aus *string
	}{
		{p.Angaben.Telefon, &a.Telefon}, {p.Angaben.Wohnort, &a.Wohnort}, {p.Angaben.Sprachen, &a.Sprachen},
		{p.Angaben.Ausweis, &a.Ausweis}, {p.Angaben.VerfuegbarAb, &a.VerfuegbarAb}, {p.Angaben.Pensum, &a.Pensum},
	} {
		if gut(f.in, maxKurz) {
			*f.aus = strings.TrimSpace(f.in)
		}
	}
	if emailOK(p.Angaben.Email) {
		a.Email = p.Angaben.Email
	}
	return out
}
