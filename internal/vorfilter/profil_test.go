package vorfilter

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Alle Profile hier sind erfunden (Max Muster, Beispielstadt).
const musterProfil = `# Suchprofil Max Muster (IT)

## Gesucht
- Applikationsentwicklung, Web/Full-Stack, Mobile, Junior-Stellen
- ICT-Support, Schul-, Gemeinde- und Kantons-IT, Applikationsbetreuung
- Firmen in der Umgebung sind wichtig: Beispielstadt, Musterhausen

## Rahmen (Vorschlag, nicht bestätigt)
- Pensum 60–100 %
- Start ab 01.02.2027

## K.o.
- Chauffeur, Lehrstelle, Praktikum, Senior/Leitung, Pensum unter 80 %, ausserhalb der Region, Inserat abgelaufen

## Regeln für die Texte
- Nie erwähnen: Geheimnis, Wasserfall
`

func TestProfilParsen(t *testing.T) {
	p := ProfilParsen(musterProfil)
	if want := []string{"Chauffeur", "Lehrstelle", "Praktikum", "Senior", "Leitung"}; !slices.Equal(p.KoTitel, want) {
		t.Errorf("KoTitel %v", p.KoTitel)
	}
	if p.MinPensum != 80 {
		t.Errorf("MinPensum %d", p.MinPensum)
	}
	// Eindeutig: einzelne Wörter, «ICT-Support» auch mit Leerzeichen. Unklar fällt weg:
	// «Web/Full-Stack», «Schul-», «Gemeinde- und Kantons-IT», die Prosa-Zeile mit Doppelpunkt.
	want := []string{"Applikationsentwicklung", "Mobile", "Junior-Stellen", "Junior Stellen", "ICT-Support", "ICT Support", "Applikationsbetreuung"}
	if !slices.Equal(p.Stichworte, want) {
		t.Errorf("Stichworte %v", p.Stichworte)
	}
	// Abschnitte «Rahmen» und «Regeln» liefern nichts.
	for _, s := range append(p.KoTitel, p.Stichworte...) {
		if strings.Contains(s, "Wasserfall") || strings.Contains(s, "Beispielstadt") {
			t.Errorf("fremder Abschnitt gelesen: %q", s)
		}
	}
}

func TestProfilParsenGrenzfaelle(t *testing.T) {
	for name, text := range map[string]string{
		"leer":             "",
		"nur Titel":        "# Suchprofil\n\nText ohne Abschnitte.\n",
		"ohne K.o.":        "## Gesucht\n- Support: Fachperson\n",
		"K.o. ohne Inhalt": "## K.o.\n\n## Gesucht\n",
		"Unterüberschrift": "### K.o.\n- Chauffeur\n",
		"Prosa in Gesucht": "## Gesucht\nSupport, Entwicklung\n",
	} {
		if p := ProfilParsen(text); len(p.KoTitel)+len(p.Stichworte)+p.MinPensum != 0 {
			t.Errorf("%s: %+v", name, p)
		}
	}

	// CRLF, BOM, Gross-/Kleinschreibung der Überschrift, Pensum ohne Prozentzeichen, Doppelte.
	p := ProfilParsen("\ufeff## K.O.\r\n- chauffeur, Chauffeur, pensum UNTER 70\r\n")
	if !slices.Equal(p.KoTitel, []string{"chauffeur"}) || p.MinPensum != 70 {
		t.Errorf("%+v", p)
	}

	// Unklare K.o.-Kriterien werden nicht zu Titelwörtern.
	p = ProfilParsen("## K.o.\n- ausserhalb der Region, zu weit weg, ab 2 Jahren Erfahrung\n")
	if len(p.KoTitel) != 0 {
		t.Errorf("%v", p.KoTitel)
	}
}

func schreibe(t *testing.T, pfad, text string) {
	t.Helper()
	if err := os.WriteFile(pfad, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProfilDatei(t *testing.T) {
	var logPuffer bytes.Buffer
	pfad := filepath.Join(t.TempDir(), "profil.md")
	pd := &ProfilDatei{Pfad: pfad, Log: slog.New(slog.NewTextHandler(&logPuffer, nil))}

	// Datei fehlt: leer, Warnung nur einmal, ohne Inhalt.
	for range 3 {
		if p := pd.Lesen(); len(p.KoTitel) != 0 {
			t.Fatalf("%+v", p)
		}
	}
	if n := strings.Count(logPuffer.String(), "Profil-Datei nicht lesbar"); n != 1 {
		t.Errorf("Warnungen: %d\n%s", n, logPuffer.String())
	}

	// Datei erscheint: wird gelesen. Änderung wirkt ohne Neustart.
	schreibe(t, pfad, "## K.o.\n- Chauffeur\n")
	if p := pd.Lesen(); !slices.Equal(p.KoTitel, []string{"Chauffeur"}) {
		t.Fatalf("%+v", p)
	}
	schreibe(t, pfad, "## K.o.\n- Praktikum, Pensum unter 50 %\n")
	os.Chtimes(pfad, time.Now().Add(time.Minute), time.Now().Add(time.Minute)) // mtime sicher anders
	if p := pd.Lesen(); !slices.Equal(p.KoTitel, []string{"Praktikum"}) || p.MinPensum != 50 {
		t.Fatalf("%+v", p)
	}

	// Leere Datei: keine Regeln, kein Fehler.
	schreibe(t, pfad, "")
	os.Chtimes(pfad, time.Now().Add(2*time.Minute), time.Now().Add(2*time.Minute))
	if p := pd.Lesen(); len(p.KoTitel)+len(p.Stichworte)+p.MinPensum != 0 {
		t.Fatalf("%+v", p)
	}

	// Zu gross: wird nicht gelesen.
	schreibe(t, pfad, "## K.o.\n- Chauffeur\n"+strings.Repeat("x", maxProfilBytes))
	if p := pd.Lesen(); len(p.KoTitel) != 0 {
		t.Fatalf("zu grosse Datei gelesen: %+v", p)
	}
}

func TestProfilDateiNichtEingerichtet(t *testing.T) {
	var nil_ *ProfilDatei
	if p := nil_.Lesen(); len(p.KoTitel) != 0 {
		t.Fatal("nil")
	}
	if p := (&ProfilDatei{}).Lesen(); len(p.KoTitel) != 0 {
		t.Fatal("leerer Pfad")
	}
	// Ein Verzeichnis statt einer Datei ist kaputt, nicht fatal.
	if p := (&ProfilDatei{Pfad: t.TempDir()}).Lesen(); len(p.KoTitel) != 0 {
		t.Fatal("Verzeichnis")
	}
}
