package anschreiben

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBeilagenVerlangt(t *testing.T) {
	const z, d, zd = "zeugnis", "diplom", "zeugnis,diplom"
	for _, f := range []struct{ text, arten, stelle string }{
		// verlangt
		{"Wir sind ein Team. Bitte sende uns deinen Lebenslauf und deine Arbeitszeugnisse. Bis bald!", z, "Bitte sende uns deinen Lebenslauf und deine Arbeitszeugnisse."},
		{"Senden Sie uns Ihr Dossier inkl. Zeugnissen und Diplomen.", zd, "Senden Sie uns Ihr Dossier inkl. Zeugnissen und Diplomen."},
		{"Wir freuen uns auf Ihre vollständigen Bewerbungsunterlagen.", zd, "Wir freuen uns auf Ihre vollständigen Bewerbungsunterlagen."},
		{"Schick uns dein vollständiges Bewerbungsdossier.", zd, "Schick uns dein vollständiges Bewerbungsdossier."},
		{"Bitte den Abschluß beilegen.", d, "Bitte den Abschluß beilegen."},
		{"Legen Sie Ihren Abschluss als Kopie bei.", d, "Legen Sie Ihren Abschluss als Kopie bei."},
		{"Lade Lebenslauf, Zeugnisse und Diplome als PDF hoch.", zd, ""},
		{"Sende uns Lebenslauf und Diplome in einem PDF.", d, ""},
		{"Deine Bewerbung enthält:\n- Lebenslauf\n- Arbeitszeugnisse\n- Diplome", zd, "Arbeitszeugnisse"},
		{"So bewirbst du dich\n• CV\n• Zeugnisse", z, "Zeugnisse"},
		{"Sende uns deinen Lebenslauf und\nalle Zeugnisse per Mail.", z, "Sende uns deinen Lebenslauf und\nalle Zeugnisse per Mail."},
		{"Sende uns CV und Zeugnisse, ein Motivationsschreiben ist nicht nötig.", z, ""},
		{"Wir möchten kein Motivationsschreiben, dafür Arbeitszeugnisse und CV.", z, ""},
		{"Wir brauchen kein Motivationsschreiben, bitte sende uns Zeugnisse.", z, ""},
		{"Sende uns CV, Zeugnisse, keine Fotos.", z, ""},
		{"Bitte vergiss deine Zeugnisse nicht.", z, ""},
		{"Bewerbungen ohne Zeugnisse werden nicht berücksichtigt.", z, ""},
		{"Sende uns dein eidg. Fähigkeitszeugnis und den CV.", d, ""},
		{"Du hast ein Diplom als Informatiker.\nSende uns CV und Arbeitszeugnisse.", z, "Sende uns CV und Arbeitszeugnisse."},
		{"Please send your CV, work certificates and diplomas.", zd, ""},
		{"Please submit your complete application.", zd, ""},

		// nicht verlangt
		{"", "", ""},
		{"Diplom als Informatiker", "", ""},
		{"Dein Profil:\n- Diplom als Informatikerin EFZ\n- Abschluss als Fachfrau\n- Gute Zeugnisse", "", ""},
		{"Du hast ein Diplom als Informatiker und schickst uns deinen Lebenslauf.", "", ""},
		{"Sie verfügen über ein anerkanntes Diplom, senden Sie uns Ihren CV.", "", ""},
		{"Ausbildung mit Diplom. Sende uns deinen Lebenslauf.", "", ""},
		{"Nach Abschluss des Verfahrens senden wir dir Bescheid.", "", ""},
		{"Arbeitszeugnisse sind nicht nötig.", "", ""},
		{"Sende uns deinen CV, Arbeitszeugnisse sind nicht nötig.", "", ""},
		{"Lebenslauf genügt, Zeugnisse, Diplome und Fotos sind nicht nötig.", "", ""},
		{"Bitte keine Zeugnisse, Diplome oder Fotos senden.", "", ""},
		{"Vollständige Bewerbungsunterlagen sind nicht nötig, ein CV reicht.", "", ""},
		{"Statt vollständiger Bewerbungsunterlagen reicht uns dein CV.", "", ""},
		{"Zeugnisse kannst du auf Anfrage senden.", "", ""},
		{"Sende uns nur CV.", "", ""},
		{"Sende uns deinen Lebenslauf.", "", ""},
		{"Du prüfst Bewerbungsunterlagen und erstellst Arbeitszeugnisse.", "", ""},
		{"Wir senden dir nach dem Praktikum ein Zeugnis.", "", ""},
		{"Bitte sende uns ein Führungszeugnis.", "", ""},
		{"Diplom-Informatiker gesucht, sende uns deinen CV.", "", ""},
		{"Diploma in computer science. Please send your CV.", "", ""},
		{"Work certificates are not required, please send your CV only.", "", ""},
	} {
		stelle, arten := BeilagenVerlangt(f.text)
		if strings.Join(arten, ",") != f.arten || (stelle == "") != (f.arten == "") || f.stelle != "" && stelle != f.stelle {
			t.Errorf("%q\n  %v %q, erwartet %s %q", f.text, arten, stelle, f.arten, f.stelle)
		}
		if !strings.Contains(f.text, stelle) {
			t.Errorf("nicht wörtlich: %q", stelle)
		}
	}
}

func TestBeilagenStelleGekuerzt(t *testing.T) {
	text := "Bitte sende uns " + strings.Repeat("möglichst früh ", 40) + "deine Zeugnisse " + strings.Repeat("und größere Dinge ", 40) + "zu."
	stelle, arten := BeilagenVerlangt(text)
	if n := utf8.RuneCountInString(stelle); n > maxStelle || n < maxStelle/2 || !strings.Contains(stelle, "Zeugnisse") || !strings.Contains(text, " "+stelle+" ") || len(arten) != 1 {
		t.Errorf("%d Zeichen, %v: %q", n, arten, stelle)
	}
}

func TestBeilagenVorschlag(t *testing.T) {
	da := []string{"Diplom_Muster.pdf", "Arbeitszeugnis Holz AG.pdf", "Lebenslauf.pdf", "Fähigkeitszeugnis.pdf", "Führungszeugnis.pdf",
		"Diplomarbeit.pdf", "ZEUGNISSE und Diplome.PDF", "Jahresabschluss.pdf", "Muster EFZ.pdf", "Scan 1.pdf"}
	for _, f := range []struct{ arten, soll []string }{
		{[]string{BeilageZeugnis}, []string{"Arbeitszeugnis Holz AG.pdf", "ZEUGNISSE und Diplome.PDF"}},
		{[]string{BeilageDiplom}, []string{"Diplom_Muster.pdf", "Fähigkeitszeugnis.pdf", "ZEUGNISSE und Diplome.PDF", "Muster EFZ.pdf"}},
		{[]string{BeilageZeugnis, BeilageDiplom}, []string{"Diplom_Muster.pdf", "Arbeitszeugnis Holz AG.pdf", "Fähigkeitszeugnis.pdf", "ZEUGNISSE und Diplome.PDF", "Muster EFZ.pdf"}},
		{nil, []string{}},
	} {
		if ist := BeilagenVorschlag(f.arten, da); ist == nil || !slices.Equal(ist, f.soll) {
			t.Errorf("%v: %q", f.arten, ist)
		}
	}
	if ist := BeilagenVorschlag([]string{BeilageZeugnis}, []string{"Scan 1.pdf"}); ist == nil || len(ist) != 0 {
		t.Errorf("geraten: %q", ist)
	}
}
