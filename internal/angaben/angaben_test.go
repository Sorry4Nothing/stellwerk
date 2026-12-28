package angaben

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func lesen(t *testing.T, name string) []byte {
	t.Helper()
	roh, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return roh
}

func alle(t *testing.T) []Datei {
	return []Datei{{DateiLebenslauf, lesen(t, DateiLebenslauf)}, {DateiBrief, lesen(t, DateiBrief)}, {DateiFoto, lesen(t, DateiFoto)}}
}

func packen(t *testing.T, dateien ...Datei) []Datei {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, d := range dateien {
		w, err := z.Create(d.Name)
		if err == nil {
			_, err = w.Write(d.Inhalt)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return []Datei{{"angaben.zip", b.Bytes()}}
}

func will(t *testing.T, err error, teil string) {
	t.Helper()
	var u Ungueltig
	if !errors.As(err, &u) || !strings.Contains(err.Error(), teil) {
		t.Errorf("Fehler %v, erwartet «%s»", err, teil)
	}
}

func TestEinlesen(t *testing.T) {
	einzeln, err := Einlesen(alle(t))
	if err != nil || !einzeln.Vollstaendig() || einzeln.Lebenslauf.Person.Name != "Erika Muster" {
		t.Fatalf("einzeln: %v", err)
	}
	gepackt, err := Einlesen(packen(t, alle(t)...))
	if err != nil || !reflect.DeepEqual(einzeln, gepackt) {
		t.Fatalf("ZIP: %v", err)
	}
	nur, err := Einlesen(alle(t)[1:2])
	if err != nil || nur.Brief == nil || nur.Lebenslauf != nil || nur.Foto != nil {
		t.Errorf("nur brief.json: %+v %v", nur, err)
	}
	_, err = Einlesen(nil)
	will(t, err, "Keine Datei")
	_, err = Einlesen([]Datei{alle(t)[1], alle(t)[1]})
	will(t, err, "mehrmals")
	_, err = Einlesen([]Datei{{"andere.json", nil}})
	will(t, err, "Unbekannte Datei")
}

func TestEinlesenKaputtesZip(t *testing.T) {
	b := alle(t)[1]
	bombe := bytes.Repeat([]byte(" "), 50<<20)
	voll := packen(t, alle(t)...)[0].Inhalt
	verdorben := bytes.Clone(voll)
	verdorben[60] ^= 0xff // im Inhalt der ersten Datei
	for name, f := range map[string]struct {
		dateien []Datei
		teil    string
	}{
		"kein ZIP":       {[]Datei{{"a.zip", []byte("kein zip")}}, "kein ZIP"},
		"abgeschnitten":  {[]Datei{{"a.zip", voll[:len(voll)/2]}}, "beschädigt"},
		"verdorben":      {[]Datei{{"a.zip", verdorben}}, "lebenslauf.json ist nicht lesbar"},
		"leer":           {packen(t), "leer"},
		"Ordner":         {packen(t, Datei{"x/brief.json", b.Inhalt}), "ohne Ordner"},
		"Pfad nach oben": {packen(t, Datei{"../brief.json", b.Inhalt}), "ohne Ordner"},
		"vierter Name":   {packen(t, append(alle(t), Datei{"notiz.txt", nil})...), "nur lebenslauf.json"},
		"doppelt":        {packen(t, b, b), "brief.json kommt mehrmals vor"},
		"Bombe":          {packen(t, Datei{DateiBrief, bombe}), "brief.json: grösser als 256 KB"},
		"Bombe Foto":     {packen(t, Datei{DateiFoto, bombe}), "foto.png: grösser als"},
		"zu gross":       {[]Datei{{"a.zip", make([]byte, maxZip+1)}}, "grösser als 8 MB"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Einlesen(f.dateien)
			will(t, err, f.teil)
		})
	}

	// Der Kopf lügt: er nennt 10 Bytes, es kommen 50 MB.
	luege := packen(t, Datei{DateiBrief, bombe})[0].Inhalt
	i := bytes.LastIndex(luege, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(luege[i+24:], 10)
	if _, err := Einlesen([]Datei{{"a.zip", luege}}); err == nil {
		t.Error("falsche Grösse im Kopf ging durch")
	}

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: DateiBrief}
	h.SetMode(fs.ModeSymlink | 0o777)
	w, _ := z.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = z.Close()
	_, err := Einlesen([]Datei{{"a.zip", buf.Bytes()}})
	will(t, err, "keine gewöhnliche Datei")
}

func TestJSONStreng(t *testing.T) {
	l, b := string(lesen(t, DateiLebenslauf)), string(lesen(t, DateiBrief))
	for name, f := range map[string]struct{ datei, alt, neu, teil string }{
		"fehlt": {DateiLebenslauf, `"titel": "Beispieltitel",
    "firma": "Muster GmbH, Musterdorf",`, `"firma": "geheim",`, "lebenslauf.json: beruf[0].titel fehlt"},
		"unbekannt":    {DateiLebenslauf, `"beruf": "Beispielfachfrau EFZ"`, `"beruf": "", "Geheimnis": "geheim"`, "lebenslauf.json: person.Geheimnis ist unbekannt"},
		"Typ":          {DateiLebenslauf, `"name": "Erika Muster"`, `"name": 4711`, "lebenslauf.json: person.name muss Text sein"},
		"Paar":         {DateiLebenslauf, `"Bereich 1",`, ``, "lebenslauf.json: rand_1[0].zeilen[0] muss genau 2 Teile haben"},
		"null":         {DateiLebenslauf, `"name": "Erika Muster"`, `"name": null`, "person.name fehlt"},
		"ohne Name":    {DateiLebenslauf, `"name": "Erika Muster"`, `"name": " "`, "person.name fehlt"},
		"Syntax":       {DateiLebenslauf, `"beruf": "Beispielfachfrau EFZ",`, `geheim`, "kein gültiges JSON (Zeile 4)"},
		"Zahl":         {DateiBrief, `"woerter_max": 190`, `"woerter_max": 1.5`, "brief.json: regeln.woerter_max muss eine ganze Zahl sein"},
		"Zahl riesig":  {DateiBrief, `"woerter_max": 190`, `"woerter_max": 1e300`, "brief.json: "},
		"Regel 0":      {DateiBrief, `"woerter_max": 190`, `"woerter_max": 0`, "regeln.woerter_max muss grösser als 0 sein"},
		"Lücke fehlt":  {DateiBrief, `{technik}`, ``, "{technik} genau einmal"},
		"Lücke fremd":  {DateiBrief, `{technik}.`, `{technik} {lohn}.`, "unbekannte Lücke"},
		"Aufbau":       {DateiBrief, `"beispiel",`, ``, "aufbau muss"},
		"Schluss":      {DateiBrief, `"sie": "Ich kann`, `"sie": "", "x": "Ich kann`, "schluss.x ist unbekannt"},
		"Beispiel-id":  {DateiBrief, `"id": "verein"`, `"id": ""`, "beispiele[0].id fehlt"},
		"Technik leer": {DateiBrief, `"Beispiel A",`, `"",`, "technik_erlaubt[0] ist leer"},
	} {
		t.Run(name, func(t *testing.T) {
			roh := l
			if f.datei == DateiBrief {
				roh = b
			}
			roh = strings.ReplaceAll(roh, "\r\n", "\n")
			neu := strings.Replace(roh, f.alt, f.neu, 1)
			if neu == roh {
				t.Fatal("Vorlage passt nicht mehr zum Test")
			}
			_, err := Einlesen([]Datei{{f.datei, []byte(neu)}})
			will(t, err, f.teil)
			if err != nil && (strings.Contains(err.Error(), "geheim") || strings.Contains(err.Error(), "4711")) {
				t.Errorf("Inhalt in der Meldung: %v", err)
			}
		})
	}
	zwei, _ := BriefLesen([]byte(b))
	zwei.Beispiele = append(zwei.Beispiele, zwei.Beispiele[0])
	will(t, PruefenBrief(zwei), "beispiele[1].id kommt mehrmals vor")
	will(t, PruefenLebenslauf(nil), "fehlt")
	will(t, PruefenBrief(nil), "fehlt")
}

func TestFoto(t *testing.T) {
	bild := func(b, h int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, b, h))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if err := pruefenFoto(bild(4000, 1)); err != nil {
		t.Error(err)
	}
	will(t, pruefenFoto(bild(4001, 1)), "höchstens 4000")
	will(t, pruefenFoto([]byte("\xff\xd8\xff JPEG")), "kein lesbares PNG")
	gut := lesen(t, DateiFoto)
	will(t, pruefenFoto(gut[:len(gut)/2]), "kein lesbares PNG")
	will(t, pruefenFoto(make([]byte, maxFoto+1)), "grösser als 2.5 MB")

	// Winzige Datei, die riesige Masse behauptet: fällt vor dem Dekodieren durch.
	riesig := bild(1, 1)
	binary.BigEndian.PutUint32(riesig[16:], 1<<30)
	binary.BigEndian.PutUint32(riesig[29:], crc32.ChecksumIEEE(riesig[12:29]))
	will(t, pruefenFoto(riesig), "höchstens 4000")
}

func TestSpeicher(t *testing.T) {
	ordner := t.TempDir()
	s := NeuerSpeicher(ordner)
	if a, err := s.Aktuell(); err != nil || a.Version != 0 {
		t.Fatalf("leer: %+v %v", a, err)
	}
	if _, err := s.Version(1); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("Version 1: %v", err)
	}
	voll, err := Einlesen(alle(t))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := s.Speichern(0, Angaben{Brief: voll.Brief}); err != nil || v.Version != 1 || v.Vollstaendig() {
		t.Fatalf("erste Fassung: %+v %v", v, err)
	}
	// Der Rest kommt dazu, der Brief bleibt.
	v2, err := s.Speichern(1, Angaben{Lebenslauf: voll.Lebenslauf, Foto: voll.Foto})
	if err != nil || v2.Version != 2 || !v2.Vollstaendig() {
		t.Fatalf("zweite Fassung: %v", err)
	}
	if _, err := s.Speichern(1, voll); !errors.Is(err, ErrVeraltet) {
		t.Errorf("veraltet: %v", err)
	}
	if v, err := s.Speichern(-1, voll); err != nil || v.Version != 3 {
		t.Errorf("ohne Vergleich: %v", err)
	}
	gelesen, err := s.Version(2)
	if err != nil || !reflect.DeepEqual(gelesen, v2) {
		t.Errorf("gelesen: %v", err)
	}
	if v1, err := s.Version(1); err != nil || v1.Lebenslauf != nil {
		t.Errorf("Fassung 1 hat sich geändert: %v", err)
	}
	_, err = s.Speichern(-1, Angaben{Lebenslauf: &Lebenslauf{}})
	will(t, err, "person.name")
	_, err = s.Speichern(-1, Angaben{})
	will(t, err, "Keine Angaben")

	if runtime.GOOS != "windows" {
		_ = filepath.WalkDir(ordner+"/angaben", func(p string, d fs.DirEntry, err error) error {
			i, _ := d.Info()
			if soll := map[bool]fs.FileMode{true: 0o700, false: 0o600}[d.IsDir()]; i.Mode().Perm() != soll {
				t.Errorf("%s: Rechte %o", p, i.Mode().Perm())
			}
			return nil
		})
	}
}

func TestSpeicherNachAbsturz(t *testing.T) {
	ordner := t.TempDir()
	s := NeuerSpeicher(ordner)
	halb := filepath.Join(ordner, "angaben", "tmp-1")
	if err := os.MkdirAll(halb, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(halb, DateiBrief), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := s.Aktuell(); err != nil || a.Version != 0 {
		t.Errorf("halbe Fassung sichtbar: %+v %v", a, err)
	}
	alt := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(halb, alt, alt); err != nil {
		t.Fatal(err)
	}
	b, _ := BriefLesen(lesen(t, DateiBrief))
	if _, err := s.Speichern(0, Angaben{Brief: b}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(halb); !errors.Is(err, fs.ErrNotExist) {
		t.Error("alter Zwischenordner liegt noch da")
	}
}

func TestSpeicherGleichzeitig(t *testing.T) {
	ordner := t.TempDir()
	b, _ := BriefLesen(lesen(t, DateiBrief))
	var wg sync.WaitGroup
	var mu sync.Mutex
	gewonnen := 0
	for range 8 {
		wg.Add(2)
		// Je ein eigener Speicher: so gilt der Schutz auch über den Mutex hinaus.
		go func() {
			defer wg.Done()
			if _, err := NeuerSpeicher(ordner).Speichern(0, Angaben{Brief: b}); err == nil {
				mu.Lock()
				gewonnen++
				mu.Unlock()
			} else if !errors.Is(err, ErrVeraltet) {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := NeuerSpeicher(ordner).Speichern(-1, Angaben{Brief: b}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	a, err := NeuerSpeicher(ordner).Aktuell()
	if err != nil || a.Version != 8+gewonnen || gewonnen > 1 {
		t.Errorf("Fassung %d, Basis 0 hat %d-mal gewonnen, %v", a.Version, gewonnen, err)
	}
}

// Eine beschädigte Fassung sperrt nicht alles: drei neue Dateien ersetzen sie.
func TestSpeicherNachBeschaedigung(t *testing.T) {
	ordner := t.TempDir()
	s := NeuerSpeicher(ordner)
	a, err := Einlesen(alle(t))
	if err != nil {
		t.Fatal(err)
	}
	erste, err := s.Speichern(-1, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.ordner, ordnerName(erste.Version), DateiBrief), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Speichern(-1, Angaben{Brief: a.Brief}); err == nil {
		t.Error("ein Teil allein kann die beschädigte Fassung nicht ergänzen")
	}
	neu, err := s.Speichern(-1, a)
	if err != nil || neu.Version != erste.Version+1 {
		t.Fatalf("%d %v", neu.Version, err)
	}
	if _, err := s.Aktuell(); err != nil {
		t.Error(err)
	}
}

// Das Dashboard trennt die Sätze an « · » und stellt jeden zu seinem Feld.
func TestMehrereFehlerSindGetrennt(t *testing.T) {
	if got := ungueltig("brief.json: gruss fehlt", "brief.json: name fehlt").Error(); got != "brief.json: gruss fehlt · brief.json: name fehlt" {
		t.Error(got)
	}
}
