package angaben

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

// Die drei Dateien. Andere Namen gibt es nicht.
const (
	DateiLebenslauf = "lebenslauf.json"
	DateiBrief      = "brief.json"
	DateiFoto       = "foto.png"
)

const (
	maxJSON  = 256 << 10
	maxFoto  = 5 << 19 // 2.5 MB: das Foto steckt zweimal in der Bewerbung, und der Browser-Dienst nimmt höchstens 8 MB
	maxZip   = 8 << 20
	maxKante = 4000 // Pixel je Seite
)

// Ungueltig sagt, was an den Angaben nicht stimmt. Die Sätze nennen Feldnamen, nie den Inhalt.
type Ungueltig struct{ Felder []string }

func (u Ungueltig) Error() string { return strings.Join(u.Felder, " · ") }

func ungueltig(felder ...string) error {
	if len(felder) == 0 {
		return nil
	}
	return Ungueltig{Felder: felder}
}

// LebenslaufLesen liest lebenslauf.json streng: genau die bekannten Felder mit dem richtigen Typ.
func LebenslaufLesen(roh []byte) (*Lebenslauf, error) {
	var l Lebenslauf
	if err := strengLesen(DateiLebenslauf, roh, &l); err != nil {
		return nil, err
	}
	return &l, PruefenLebenslauf(&l)
}

// BriefLesen liest brief.json streng, wie LebenslaufLesen.
func BriefLesen(roh []byte) (*Brief, error) {
	var b Brief
	if err := strengLesen(DateiBrief, roh, &b); err != nil {
		return nil, err
	}
	return &b, PruefenBrief(&b)
}

// strengLesen vergleicht das JSON selbst mit dem Typ: encoding/json nennt bei Fehlern keinen ganzen Pfad, dafür
// manchmal den Inhalt, und füllt oder kürzt Paare mit falscher Länge stillschweigend.
func strengLesen(datei string, roh []byte, ziel any) error {
	if len(roh) > maxJSON {
		return ungueltig(fmt.Sprintf("%s: grösser als %d KB", datei, maxJSON>>10))
	}
	roh = bytes.TrimPrefix(roh, []byte("\ufeff"))
	if !utf8.Valid(roh) {
		return ungueltig(datei + ": nicht in UTF-8 gespeichert")
	}
	var wert any
	if err := json.Unmarshal(roh, &wert); err != nil {
		var s *json.SyntaxError
		if errors.As(err, &s) {
			zeile := 1 + bytes.Count(roh[:min(int(s.Offset), len(roh))], []byte("\n"))
			return ungueltig(fmt.Sprintf("%s: kein gültiges JSON (Zeile %d)", datei, zeile))
		}
		return ungueltig(datei + ": kein gültiges JSON")
	}
	var felder []string
	formPruefen(datei+": ", "", wert, reflect.TypeOf(ziel).Elem(), &felder)
	if len(felder) > 0 {
		return ungueltig(felder...)
	}
	if json.Unmarshal(roh, ziel) != nil {
		return ungueltig(datei + ": passt nicht zum erwarteten Aufbau") // z. B. eine Zahl ausserhalb des Bereichs
	}
	return nil
}

func formPruefen(datei, pfad string, wert any, typ reflect.Type, felder *[]string) {
	melden := func(p, was string) {
		if p == "" {
			p = "Inhalt"
		}
		// Der Abschnitt «lebenslauf» in lebenslauf.json sagt dem Leser nichts.
		*felder = append(*felder, datei+strings.TrimPrefix(p, "lebenslauf.")+" "+was)
	}
	if wert == nil {
		melden(pfad, "fehlt")
		return
	}
	switch typ.Kind() {
	case reflect.Struct:
		m, ok := wert.(map[string]any)
		if !ok {
			melden(pfad, "muss ein Objekt sein")
			return
		}
		davor := pfad
		if davor != "" {
			davor += "."
		}
		bekannt := map[string]bool{}
		for i := range typ.NumField() {
			name := typ.Field(i).Tag.Get("json")
			bekannt[name] = true
			formPruefen(datei, davor+name, m[name], typ.Field(i).Type, felder)
		}
		var fremd []string
		for name := range m {
			if !bekannt[name] {
				fremd = append(fremd, name)
			}
		}
		slices.Sort(fremd)
		for _, name := range fremd {
			if r := []rune(name); len(r) > 40 {
				name = string(r[:40]) + "…"
			}
			melden(davor+name, "ist unbekannt")
		}
	case reflect.Slice, reflect.Array:
		l, ok := wert.([]any)
		if !ok {
			melden(pfad, "muss eine Liste sein")
			return
		}
		if typ.Kind() == reflect.Array && len(l) != typ.Len() {
			melden(pfad, fmt.Sprintf("muss genau %d Teile haben", typ.Len()))
			return
		}
		for i, w := range l {
			formPruefen(datei, fmt.Sprintf("%s[%d]", pfad, i), w, typ.Elem(), felder)
		}
	case reflect.String:
		if _, ok := wert.(string); !ok {
			melden(pfad, "muss Text sein")
		}
	case reflect.Int:
		if z, ok := wert.(float64); !ok || z != float64(int(z)) {
			melden(pfad, "muss eine ganze Zahl sein")
		}
	}
}

// PruefenLebenslauf: Pflicht ist nur der Name. Alles andere darf leer sein.
func PruefenLebenslauf(l *Lebenslauf) error {
	if l == nil || leer(l.Person.Name) {
		return ungueltig(DateiLebenslauf + ": person.name fehlt")
	}
	return nil
}

// PruefenBrief prüft, ob sich aus dem Gerüst ein Brief bauen lässt.
func PruefenBrief(b *Brief) error {
	if b == nil {
		return ungueltig(DateiBrief + ": Inhalt fehlt")
	}
	var f []string
	melden := func(s string, args ...any) { f = append(f, DateiBrief+": "+fmt.Sprintf(s, args...)) }

	for _, r := range []struct {
		name string
		wert int
	}{
		{"woerter_max", b.Regeln.WoerterMax},
		{"einstieg_woerter_max", b.Regeln.EinstiegWoerterMax},
		{"firmensatz_woerter_max", b.Regeln.FirmensatzWoerterMax},
	} {
		if r.wert <= 0 {
			melden("regeln.%s muss grösser als 0 sein", r.name)
		}
	}
	if !slices.Equal(b.Aufbau, []string{"einstieg", "beispiel", "werdegang", "schluss"}) {
		melden("aufbau muss einstieg, beispiel, werdegang, schluss sein, in dieser Reihenfolge")
	}
	if len(b.Beispiele) == 0 {
		melden("beispiele ist leer")
	}
	ids := map[string]bool{}
	for i, x := range b.Beispiele {
		switch {
		case leer(x.ID):
			melden("beispiele[%d].id fehlt", i)
		case ids[x.ID]:
			melden("beispiele[%d].id kommt mehrmals vor", i)
		}
		ids[x.ID] = true
		if leer(x.Text) {
			melden("beispiele[%d].text fehlt", i)
		}
	}
	rest := b.Werdegang.Text
	for _, l := range []string{"{technik}", "{firmensatz}"} {
		if strings.Count(b.Werdegang.Text, l) != 1 {
			melden("werdegang.text muss %s genau einmal enthalten", l)
		}
		rest = strings.ReplaceAll(rest, l, "")
	}
	if strings.ContainsAny(rest, "{}") {
		melden("werdegang.text enthält eine unbekannte Lücke")
	}
	if len(b.Werdegang.TechnikErlaubt) == 0 {
		melden("werdegang.technik_erlaubt ist leer")
	}
	for i, t := range b.Werdegang.TechnikErlaubt {
		if leer(t) {
			melden("werdegang.technik_erlaubt[%d] ist leer", i)
		}
	}
	if leer(b.Schluss.Du) {
		melden("schluss.du fehlt")
	}
	if leer(b.Schluss.Sie) {
		melden("schluss.sie fehlt")
	}
	if leer(b.Gruss) {
		melden("gruss fehlt")
	}
	return ungueltig(f...)
}

// pruefenFoto: ein echtes PNG. Die Masse kommen vor dem Dekodieren dran, sonst füllt ein kleines Bild den Speicher.
func pruefenFoto(roh []byte) error {
	if len(roh) > maxFoto {
		return ungueltig(DateiFoto + ": grösser als 2.5 MB")
	}
	k, err := png.DecodeConfig(bytes.NewReader(roh))
	if err != nil {
		return ungueltig(DateiFoto + ": kein lesbares PNG")
	}
	if k.Width > maxKante || k.Height > maxKante {
		return ungueltig(fmt.Sprintf("%s: höchstens %d × %d Pixel", DateiFoto, maxKante, maxKante))
	}
	if _, err := png.Decode(bytes.NewReader(roh)); err != nil {
		return ungueltig(DateiFoto + ": kein lesbares PNG")
	}
	return nil
}

func leer(s string) bool { return strings.TrimSpace(s) == "" }
