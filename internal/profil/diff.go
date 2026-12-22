package profil

import "fmt"

// Arten von Unterschieden.
const (
	ArtKenntnis  = "kenntnis"
	ArtStufe     = "stufe"
	ArtErfahrung = "erfahrung"
	ArtAngabe    = "angabe"
)

// Unterschied ist eine mögliche Übernahme aus einem neuen Lebenslauf. Es gibt
// nur Hinzufügen und Ändern, nie Löschen: was im Profil steht, bleibt.
type Unterschied struct {
	ID   string `json:"id"` // stabil für denselben Kandidaten, z. B. «k:go»
	Art  string `json:"art"`
	Text string `json:"text"`

	anwenden func(*Profil)
}

// Unterschiede vergleicht den Kandidaten mit dem Profil. Leere Felder im
// Kandidaten zählen nicht: ein Lebenslauf ohne Telefon löscht kein Telefon.
func Unterschiede(aktuell, kandidat Profil) []Unterschied {
	out := []Unterschied{}
	gesehen := map[string]bool{}
	add := func(u Unterschied) {
		if !gesehen[u.ID] {
			gesehen[u.ID] = true
			out = append(out, u)
		}
	}

	for _, k := range kandidat.Kenntnisse {
		k := k
		key := schluessel(k.Name)
		var bekannt *Kenntnis
		for i := range aktuell.Kenntnisse {
			if schluessel(aktuell.Kenntnisse[i].Name) == key {
				bekannt = &aktuell.Kenntnisse[i]
			}
		}
		switch {
		case bekannt == nil:
			stufe := k.Stufe
			if stufe == "" {
				stufe = Gut
			}
			add(Unterschied{ID: "k:" + key, Art: ArtKenntnis, Text: k.Name, anwenden: func(p *Profil) {
				p.Kenntnisse = append(p.Kenntnisse, Kenntnis{Name: k.Name, Stufe: stufe})
			}})
		case k.Stufe != "" && k.Stufe != bekannt.Stufe:
			add(Unterschied{ID: "s:" + key, Art: ArtStufe, Text: fmt.Sprintf("%s: neu «%s»", bekannt.Name, StufeName[k.Stufe]), anwenden: func(p *Profil) {
				for i := range p.Kenntnisse {
					if schluessel(p.Kenntnisse[i].Name) == key {
						p.Kenntnisse[i].Stufe = k.Stufe
					}
				}
			}})
		}
	}

	for _, s := range kandidat.Erfahrung {
		s := s
		key := schluessel(s.Aufgabe)
		var bekannt *Station
		for i := range aktuell.Erfahrung {
			if schluessel(aktuell.Erfahrung[i].Aufgabe) == key {
				bekannt = &aktuell.Erfahrung[i]
			}
		}
		switch {
		case bekannt == nil:
			text := s.Aufgabe
			if s.Zeitraum != "" {
				text += " (" + s.Zeitraum + ")"
			}
			add(Unterschied{ID: "e:" + key, Art: ArtErfahrung, Text: text, anwenden: func(p *Profil) {
				p.Erfahrung = append(p.Erfahrung, s)
			}})
		case s.Zeitraum != "" && s.Zeitraum != bekannt.Zeitraum:
			add(Unterschied{ID: "e:" + key, Art: ArtErfahrung, Text: fmt.Sprintf("%s: neuer Zeitraum «%s»", bekannt.Aufgabe, s.Zeitraum), anwenden: func(p *Profil) {
				for i := range p.Erfahrung {
					if schluessel(p.Erfahrung[i].Aufgabe) == key {
						p.Erfahrung[i].Zeitraum = s.Zeitraum
					}
				}
			}})
		}
	}

	felder := []struct {
		id, name string
		neu, alt string
		setzen   func(*Profil, string)
	}{
		{"name", "Name", kandidat.Name, aktuell.Name, func(p *Profil, v string) { p.Name = v }},
		{"titel", "Titel", kandidat.Titel, aktuell.Titel, func(p *Profil, v string) { p.Titel = v }},
		{"email", "E-Mail", kandidat.Angaben.Email, aktuell.Angaben.Email, func(p *Profil, v string) { p.Angaben.Email = v }},
		{"telefon", "Telefon", kandidat.Angaben.Telefon, aktuell.Angaben.Telefon, func(p *Profil, v string) { p.Angaben.Telefon = v }},
		{"wohnort", "Wohnort", kandidat.Angaben.Wohnort, aktuell.Angaben.Wohnort, func(p *Profil, v string) { p.Angaben.Wohnort = v }},
		{"sprachen", "Sprachen", kandidat.Angaben.Sprachen, aktuell.Angaben.Sprachen, func(p *Profil, v string) { p.Angaben.Sprachen = v }},
		{"ausweis", "Ausweis", kandidat.Angaben.Ausweis, aktuell.Angaben.Ausweis, func(p *Profil, v string) { p.Angaben.Ausweis = v }},
		{"verfuegbar_ab", "Verfügbar ab", kandidat.Angaben.VerfuegbarAb, aktuell.Angaben.VerfuegbarAb, func(p *Profil, v string) { p.Angaben.VerfuegbarAb = v }},
		{"pensum", "Pensum", kandidat.Angaben.Pensum, aktuell.Angaben.Pensum, func(p *Profil, v string) { p.Angaben.Pensum = v }},
	}
	for _, f := range felder {
		f := f
		if f.neu == "" || f.neu == f.alt {
			continue
		}
		text := fmt.Sprintf("%s: «%s»", f.name, f.neu)
		if f.alt != "" {
			text = fmt.Sprintf("%s: neu «%s»", f.name, f.neu)
		}
		add(Unterschied{ID: "a:" + f.id, Art: ArtAngabe, Text: text, anwenden: func(p *Profil) { f.setzen(p, f.neu) }})
	}
	return out
}

// Uebernehmen wendet die gewählten Unterschiede auf das Profil an. Eine
// unbekannte ID ist ein Fehler (der Lebenslauf hat sich dann seit der Anzeige geändert).
func Uebernehmen(aktuell, kandidat Profil, ids []string) (Profil, error) {
	alle := map[string]Unterschied{}
	for _, u := range Unterschiede(aktuell, kandidat) {
		alle[u.ID] = u
	}
	// Auf einer Kopie arbeiten: die Slices des Aufrufers bleiben unberührt.
	neu := aktuell
	neu.Kenntnisse = append([]Kenntnis{}, aktuell.Kenntnisse...)
	neu.Erfahrung = append([]Station{}, aktuell.Erfahrung...)
	fertig := map[string]bool{}
	for _, id := range ids {
		u, ok := alle[id]
		if fertig[id] {
			continue // doppelte IDs zählen einmal
		}
		if !ok {
			return aktuell, ungueltig("der Unterschied «%s» gibt es nicht mehr", id)
		}
		u.anwenden(&neu)
		fertig[id] = true
	}
	return Pruefen(neu)
}
