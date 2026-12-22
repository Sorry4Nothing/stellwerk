package profil

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// Erfundener Lebenslauf, wie ihn ein Mensch als Text oder Markdown schreibt.
const beispielLebenslauf = `# Max Muster
Informatiker EFZ

Kontakt
max.muster@example.ch
079 555 01 23
8000 Musterstadt
Sprachen: Deutsch, Englisch C1
Ausweis: Auto, Kategorie B
Verfügbar ab: 01.02.2027

## Kenntnisse
Im Alltag: React, TypeScript, Git
Gut: Python, Docker
Grundlagen
- Kubernetes
- Java

## Berufserfahrung
2025–heute Web-Entwicklung, selbständig
Eigene Anwendungen vom Entwurf bis zum Betrieb
2021-2025 Informatiker EFZ, Applikationsentwicklung
Versicherung in Musterstadt
interne Anwendungen und Support
2018 – 2021
Sekundarschule Beispiel
Beispieldorf

## Interessen
Wandern, Kochen
`

func TestLesenErkenntAlles(t *testing.T) {
	p := Lesen(beispielLebenslauf)
	if p.Name != "Max Muster" || p.Titel != "Informatiker EFZ" {
		t.Errorf("Kopf: %q / %q", p.Name, p.Titel)
	}
	a := p.Angaben
	if a.Email != "max.muster@example.ch" || a.Telefon != "079 555 01 23" || a.Wohnort != "Musterstadt" ||
		a.Sprachen != "Deutsch, Englisch C1" || a.Ausweis != "Auto, Kategorie B" || a.VerfuegbarAb != "01.02.2027" {
		t.Errorf("Angaben: %+v", a)
	}
	stufen := map[string]string{}
	for _, k := range p.Kenntnisse {
		stufen[k.Name] = k.Stufe
	}
	want := map[string]string{"React": Alltag, "TypeScript": Alltag, "Git": Alltag, "Python": Gut, "Docker": Gut, "Kubernetes": Grundlagen, "Java": Grundlagen}
	if len(stufen) != len(want) {
		t.Errorf("Kenntnisse: %v", stufen)
	}
	for n, s := range want {
		if stufen[n] != s {
			t.Errorf("%s: Stufe %q, erwartet %q", n, stufen[n], s)
		}
	}
	if len(p.Erfahrung) != 3 {
		t.Fatalf("Erfahrung: %+v", p.Erfahrung)
	}
	e := p.Erfahrung
	if e[0].Zeitraum != "2025–heute" || e[0].Aufgabe != "Web-Entwicklung, selbständig" || e[0].Betrieb != "Eigene Anwendungen vom Entwurf bis zum Betrieb" {
		t.Errorf("Station 1: %+v", e[0])
	}
	if e[1].Zeitraum != "2021–2025" || e[1].Betrieb != "Versicherung in Musterstadt interne Anwendungen und Support" {
		t.Errorf("Station 2: %+v", e[1])
	}
	if e[2].Zeitraum != "2018–2021" || e[2].Aufgabe != "Sekundarschule Beispiel" || e[2].Betrieb != "Beispieldorf" {
		t.Errorf("Station 3: %+v", e[2])
	}
}

func TestLesenOhneStufeLaesstStufeLeer(t *testing.T) {
	p := Lesen("Kenntnisse\nGo, SQL\nEin ganzer Satz, der keine Kenntnis ist und viel zu lang wird.\n")
	if len(p.Kenntnisse) != 2 || p.Kenntnisse[0].Stufe != "" {
		t.Errorf("%+v", p.Kenntnisse)
	}
}

func TestLesenUeberschriftMitInhaltInDerZeile(t *testing.T) {
	p := Lesen("Kenntnisse: Go, SQL\nSprachen: Deutsch, Englisch\n")
	if len(p.Kenntnisse) != 2 || p.Kenntnisse[1].Name != "SQL" || p.Angaben.Sprachen != "Deutsch, Englisch" {
		t.Errorf("%+v", p)
	}
}

func TestLesenJahreszahlenSindKeinTelefon(t *testing.T) {
	p := Lesen("Max Muster\nBerufserfahrung\n2021-2025 Aufgabe\n")
	if p.Angaben.Telefon != "" {
		t.Errorf("Telefon %q", p.Angaben.Telefon)
	}
}

func TestLesenLeererTextGibtLeeresProfil(t *testing.T) {
	p := Lesen("   \n\n")
	if len(p.Kenntnisse) != 0 || len(p.Erfahrung) != 0 || p.Name != "" {
		t.Errorf("%+v", p)
	}
}

func TestPruefen(t *testing.T) {
	gut := Profil{Name: " Max Muster ", Kenntnisse: []Kenntnis{{"Go", Alltag}}, Erfahrung: []Station{{"2020", "Aufgabe", "Beispiel AG"}}}
	p, err := Pruefen(gut)
	if err != nil || p.Name != "Max Muster" {
		t.Fatalf("%v %+v", err, p)
	}
	lang := strings.Repeat("x", 300)
	schlecht := map[string]Profil{
		"doppelt":         {Kenntnisse: []Kenntnis{{"Go", Gut}, {" go ", Gut}}},
		"Stufe":           {Kenntnisse: []Kenntnis{{"Go", "profi"}}},
		"leerer Name":     {Kenntnisse: []Kenntnis{{"  ", Gut}}},
		"zu lang":         {Name: lang},
		"Steuerzeichen":   {Titel: "a\x00b"},
		"Mail":            {Angaben: Angaben{Email: "max.muster.example.ch"}},
		"Mail ohne Punkt": {Angaben: Angaben{Email: "max@beispiel"}},
		"Mail mit Name":   {Angaben: Angaben{Email: "Max <max@example.ch>"}},
		"ohne Aufgabe":    {Erfahrung: []Station{{Zeitraum: "2020"}}},
	}
	for n, s := range schlecht {
		if _, err := Pruefen(s); !errors.Is(err, ErrUngueltig) {
			t.Errorf("%s: erwartet ErrUngueltig, bekam %v", n, err)
		}
	}
	if p, err := Pruefen(Profil{Angaben: Angaben{Email: "max@example.ch"}}); err != nil || p.Kenntnisse == nil {
		t.Errorf("gültige Mail: %v, Listen nie null: %+v", err, p)
	}
}

func TestUnterschiedeUndUebernehmen(t *testing.T) {
	aktuell := Profil{
		Name: "Max Muster", Kenntnisse: []Kenntnis{{"React", Alltag}, {"Next.js", Gut}, {"Azure", Grundlagen}},
		Erfahrung: []Station{{"2021–2025", "Informatiker EFZ", "Beispiel AG"}},
		Angaben:   Angaben{Email: "max@example.ch", Telefon: "079 555 01 23"},
	}
	kandidat := Profil{
		Name: "Max Muster", // gleich: kein Unterschied
		Kenntnisse: []Kenntnis{
			{"react", ""},       // gleich (Schreibweise egal, Stufe unbekannt)
			{"Go", ""},          // neu, Stufe unbekannt
			{"Next.js", Alltag}, // Stufe geändert
			{"PostgreSQL", Gut}, // neu
		},
		Erfahrung: []Station{
			{"2021–2025", "Informatiker EFZ", "Anderer Text"}, // gleich (Betrieb zählt nicht)
			{"2025–2026", "Web-Entwicklung, selbständig", ""}, // neu
		},
		Angaben: Angaben{Email: "max.neu@example.ch", Telefon: "", Wohnort: "Musterstadt"}, // Telefon leer: kein Löschen
	}
	diff := Unterschiede(aktuell, kandidat)
	var ids []string
	for _, u := range diff {
		ids = append(ids, u.ID)
	}
	want := []string{"k:go", "s:next.js", "k:postgresql", "e:web-entwicklung, selbständig", "a:email", "a:wohnort"}
	if strings.Join(ids, "|") != strings.Join(want, "|") {
		t.Fatalf("IDs %v, erwartet %v", ids, want)
	}
	if diff[1].Text != "Next.js: neu «Im Alltag»" || diff[3].Text != "Web-Entwicklung, selbständig (2025–2026)" || diff[4].Text != "E-Mail: neu «max.neu@example.ch»" || diff[5].Text != "Wohnort: «Musterstadt»" {
		t.Errorf("Texte: %+v", diff)
	}

	// Nichts gewählt: Profil bleibt gleich.
	leer, err := Uebernehmen(aktuell, kandidat, nil)
	if err != nil || len(leer.Kenntnisse) != 3 || leer.Angaben.Email != "max@example.ch" {
		t.Fatalf("nichts übernehmen: %v %+v", err, leer)
	}
	// Auswahl: Go (ohne Stufe -> Gut), Stufe, Station, doppelte ID.
	neu, err := Uebernehmen(aktuell, kandidat, []string{"k:go", "s:next.js", "e:web-entwicklung, selbständig", "k:go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(neu.Kenntnisse) != 4 || neu.Kenntnisse[3] != (Kenntnis{"Go", Gut}) || neu.Kenntnisse[1].Stufe != Alltag || len(neu.Erfahrung) != 2 {
		t.Errorf("%+v", neu)
	}
	if neu.Angaben.Email != "max@example.ch" {
		t.Errorf("nicht gewählt, trotzdem geändert: %+v", neu.Angaben)
	}
	// Das Original bleibt unberührt.
	if len(aktuell.Kenntnisse) != 3 || aktuell.Kenntnisse[1].Stufe != Gut || len(aktuell.Erfahrung) != 1 {
		t.Errorf("aktuell verändert: %+v", aktuell)
	}
	if _, err := Uebernehmen(aktuell, kandidat, []string{"k:gibtsnicht"}); !errors.Is(err, ErrUngueltig) {
		t.Errorf("unbekannte ID: %v", err)
	}
}

func TestKeineUnterschiede(t *testing.T) {
	p := Lesen(beispielLebenslauf)
	if d := Unterschiede(p, p); len(d) != 0 {
		t.Errorf("%+v", d)
	}
}

// --- Dateien ---

func docx(t *testing.T, absaetze ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("word/document.xml")
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, a := range absaetze {
		sb.WriteString(`<w:p><w:r><w:t xml:space="preserve">` + a + `</w:t></w:r></w:p>`)
	}
	sb.WriteString(`</w:body></w:document>`)
	w.Write([]byte(sb.String()))
	z.Close()
	return buf.Bytes()
}

func TestErkennen(t *testing.T) {
	zipOhneWord := func() []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, _ := z.Create("anderes.txt")
		w.Write([]byte("x"))
		z.Close()
		return b.Bytes()
	}()
	faelle := []struct {
		name, endung string
		daten        []byte
		typ          string
		fehler       error
	}{
		{"pdf", "pdf", []byte("%PDF-1.7\n..."), TypPDF, nil},
		{"pdf mit Grossbuchstaben und Punkt", ".PDF", []byte("%PDF-1.4"), TypPDF, nil},
		{"docx", "docx", docx(t, "Hallo"), TypDocx, nil},
		{"md", "md", []byte("# Titel\näöü"), TypMD, nil},
		{"txt", "txt", []byte("Text"), TypTxt, nil},
		{"leer", "txt", nil, "", ErrLesen},
		{"exe als pdf getarnt", "pdf", []byte("MZ\x90\x00"), "", ErrTyp},
		{"pdf-Inhalt mit Endung txt", "txt", []byte("%PDF-1.7"), "", ErrTyp},
		{"zip als docx", "docx", zipOhneWord, "", ErrTyp},
		{"docx-Inhalt mit Endung pdf", "pdf", docx(t, "x"), "", ErrTyp},
		{"Binär als txt", "txt", []byte("abc\x00def"), "", ErrTyp},
		{"ungültiges UTF-8 als md", "md", []byte{0xff, 0xfe, 'a'}, "", ErrTyp},
		{"unbekannte Endung", "exe", []byte("Text"), "", ErrTyp},
		{"html", "html", []byte("<script>"), "", ErrTyp},
		{"keine Endung", "", []byte("Text"), "", ErrTyp},
	}
	for _, f := range faelle {
		typ, err := Erkennen(f.daten, f.endung)
		if typ != f.typ || !errors.Is(err, f.fehler) {
			t.Errorf("%s: %q, %v (erwartet %q, %v)", f.name, typ, err, f.typ, f.fehler)
		}
	}
}

func TestTextAusDocxUndText(t *testing.T) {
	l := &Leser{}
	got, err := l.Text(context.Background(), TypDocx, docx(t, "Max Muster", "Kenntnisse", "Go &amp; SQL"), "")
	if err != nil || got != "Max Muster\nKenntnisse\nGo & SQL\n" {
		t.Errorf("%q %v", got, err)
	}
	got, err = l.Text(context.Background(), TypMD, []byte("# Hallo\x00"), "")
	if err != nil || got != "# Hallo" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := l.Text(context.Background(), TypTxt, []byte("  \n "), ""); !errors.Is(err, ErrLesen) {
		t.Errorf("leerer Text: %v", err)
	}
}

func TestDocxZipBombeUndKaputtesZip(t *testing.T) {
	// Ein Dokument, das entpackt über 8 MiB gross wird, lehnen wir ab.
	gross := docx(t, strings.Repeat("a", 9<<20))
	if _, err := (&Leser{}).Text(context.Background(), TypDocx, gross, ""); !errors.Is(err, ErrLesen) {
		t.Errorf("zu gross: %v", err)
	}
	kaputt := docx(t, "x")[:30]
	if _, err := (&Leser{}).Text(context.Background(), TypDocx, kaputt, ""); !errors.Is(err, ErrLesen) {
		t.Errorf("kaputtes Zip: %v", err)
	}
}

func TestPDFLaeuftOhneShellUndMitFestenArgumenten(t *testing.T) {
	var args []string
	l := &Leser{Python: "py", Skript: "skript.py", Lauf: func(_ context.Context, a ...string) ([]byte, error) {
		args = a
		return []byte("Max Muster\n"), nil
	}}
	got, err := l.Text(context.Background(), TypPDF, []byte("%PDF-"), "/daten/lebenslauf-ab.pdf")
	if err != nil || got != "Max Muster\n" {
		t.Fatalf("%q %v", got, err)
	}
	if strings.Join(args, "|") != "py|-I|skript.py|/daten/lebenslauf-ab.pdf" {
		t.Errorf("Argumente: %v", args)
	}
	l.Lauf = func(context.Context, ...string) ([]byte, error) { return nil, errors.New("exit 1: Pfad /geheim") }
	if _, err := l.Text(context.Background(), TypPDF, nil, "x"); !errors.Is(err, ErrLesen) || strings.Contains(err.Error(), "geheim") {
		t.Errorf("Fehler darf keine Interna zeigen: %v", err)
	}
}

// Das Testprogramm startet sich selbst als Hilfsprozess und schreibt Text auf die Standardausgabe.
func TestHilfsprozess(t *testing.T) {
	if os.Getenv("PROFIL_TEST_HILFSPROZESS") == "1" {
		os.Stdout.WriteString("Max Muster\nKenntnisse: Go\n")
		os.Exit(0)
	}
}

func TestAusfuehrenLiefertDieAusgabe(t *testing.T) {
	t.Setenv("PROFIL_TEST_HILFSPROZESS", "1")
	aus, err := ausfuehren(context.Background(), os.Args[0], "-test.run=^TestHilfsprozess$")
	if err != nil || string(aus) != "Max Muster\nKenntnisse: Go\n" {
		t.Errorf("%q %v", aus, err)
	}
	if _, err := ausfuehren(context.Background(), os.Args[0], "-test.run=^$", "-test.nichtda"); err == nil {
		t.Error("ein fehlgeschlagener Prozess muss einen Fehler liefern")
	}
}
