package jobseite

import "testing"

const inserat = "Softwareentwickler\nWerde Teil unseres Teams und bewirb dich.\nDeine Aufgaben\nDu baust Dinge.\nDein Profil\nDu kannst Go.\nWir freuen uns auf dich."

// Alle Firmen und Texte sind erfunden, die Titel nennen Muster von Karriereseiten.
func TestKeineStelle(t *testing.T) {
	bereiche := "Offene Stellen\nZurzeit ist keine Stelle ausgeschrieben.\nWir freuen uns über deine Initiativbewerbung!\nFrontend Engineer\nProjektleiter:in\nProfil anzeigen: Muster"
	for _, f := range []struct {
		titel, text string
		keine       bool
	}{
		{"Werde Teil unseres Teams", "", true},
		{"Werde Teil unseres Teams", bereiche, true},
		{"Jetzt bewerben und Teil unseres Teams werden.", "", true},
		{"Jobs & Karriere", "", true},
		{"Jobs & Karriere Offene Stellen. Erfahren Sie mehr über uns als Arbeitgeber.", "", true},
		{"So sind wir", "", true},
		{"So profitierst du von uns", "", true},
		{"Karriere | Bewerben", "", true},
		{"Jobs für Quereinsteigende", "", true},
		{"Jobs für Young Professionals", "", true},
		{"Jobs bei den Generalagenturen", "", true},
		{"Jobs in Poland", "", true},
		{"Jobs bei der M\u2060u\u2060s\u2060t\u2060e\u2060r", "", true},
		{"Arbeiten + Jobs", "", true},
		{"Zur Initiativbewerbung", "", true},
		{"Initiativbewerbung absenden ›", "", true},
		{"Initiativbewerbung Wir sind immer auf der Suche nach kreativen Köpfen", "", true},
		{"Spontanbewerbung Elektro / Elektrotechnik (w/m)", "", true},
		{"Deine IT Karriere bei Muster: Entdecke spannende IT Jobs", "Karriere\n80 - 100%\nCloud Solution Engineer\nWir suchen eine Person.", true},
		{"/content/site/de/jobs-und-karriere", "", true},
		{"Details anzeigen", "", true},
		{"Alle Jobs ansehen", "", true},
		{"Unsere Werte", "Aktuell keine Vakanzen", true},

		{"Softwareentwickler", inserat, false},
		{"Werde Teil unseres Teams", inserat, false}, // eigene Aufgaben und Anforderungen: der Titel allein zählt nicht
		{"Softwareentwickler", "", false},
		{"Verstärke unser Team als Applikationsentwickler (m/w/d)", "", false},
		{"Software Engineer & Architekt", "", false},
		{"Karriereberater/in 80%", "", false},
		{"Sachbearbeiter Jobs und Karriere", "", false},
		{"Galenischer Entwickler Pharma", "", false},
		{"Maurer", "", false},
		{"Open Source Engineer", "", false},
		{"Polymechaniker/in EFZ (Fachrichtung Montage)", "Kurzer Text", false},
	} {
		if got := KeineStelle(f.titel, f.text); got != f.keine {
			t.Errorf("KeineStelle(%q) = %v, erwartet %v", f.titel, got, f.keine)
		}
	}
}

func TestSagtKeineOffene(t *testing.T) {
	for _, s := range []string{
		"Zurzeit ist keine Stelle ausgeschrieben.", "Keine offenen Stellen", "aktuell keine Vakanzen", "Derzeit haben wir leider keine offenen Stellen.",
		"Momentan sind bei uns keine Stellen zu besetzen", "Alle Stellen sind besetzt.", "Im Moment suchen wir keine neuen Jobs",
		"There are currently no open positions.", "We have no vacancies at the moment", "No current openings", "Es gibt keine freien Stellen",
	} {
		if !SagtKeineOffene(s) {
			t.Errorf("nicht erkannt: %q", s)
		}
	}
	for _, s := range []string{"Wir haben offene Stellen", "Keine Berufserfahrung nötig", "Es gibt keine Stelle, an der wir nicht lernen", "Aktuell suchen wir dich. Keine Angst vor Neuem."} {
		if SagtKeineOffene(s) {
			t.Errorf("fälschlich erkannt: %q", s)
		}
	}
}

func TestInitiativ(t *testing.T) {
	text := "Software Engineer\nWir freuen uns über deine Initiativbewerbung\njobs@beispiel.ch"
	if !Offen(text) || !NenntEntwickler(text) || Mail(text) != "jobs@beispiel.ch" {
		t.Errorf("Einladung nicht erkannt: %v %v %q", Offen(text), NenntEntwickler(text), Mail(text))
	}
	if Offen("Initiativbewerbungen nehmen wir nicht an.") {
		t.Error("Ablehnung gilt als Einladung")
	}
	if NenntEntwickler("Pflege und Hotellerie") {
		t.Error("Pflege ist kein Entwickler-Bereich")
	}
	if !IstInitiativ("Bewerben", "https://beispiel.ch/Vacancies/InitiativeApplication/1") {
		t.Error("Adresse der Initiativbewerbung nicht erkannt")
	}
}
