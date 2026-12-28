package vorlage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// fall liest einen Ordner mit lebenslauf.json, brief_fertig.json (darf fehlen) und foto.png.
func fall(t *testing.T, ordner string) (l angaben.Lebenslauf, brief *model.BriefFertig, foto []byte) {
	t.Helper()
	for name, ziel := range map[string]any{"lebenslauf.json": &l, "brief_fertig.json": &brief} {
		b, err := os.ReadFile(filepath.Join(ordner, name))
		if os.IsNotExist(err) && name == "brief_fertig.json" {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, ziel); err != nil {
			t.Fatal(name, err)
		}
	}
	foto, err := os.ReadFile(filepath.Join(ordner, "foto.png"))
	if err != nil {
		t.Fatal(err)
	}
	return l, brief, foto
}

func beispiel(t *testing.T) (angaben.Lebenslauf, *model.BriefFertig, []byte) {
	return fall(t, filepath.Join("referenz", "beispiel"))
}

// TestHTMLAusgeben ist der Helfer für den Bildvergleich in browser/test_vorlage.py:
// Je Unterordner von VORLAGE_FAELLE schreibt er das HTML der Dokumente dorthin.
func TestHTMLAusgeben(t *testing.T) {
	wurzel := os.Getenv("VORLAGE_FAELLE")
	if wurzel == "" {
		t.Skip("nur für den Bildvergleich")
	}
	ordner, err := filepath.Glob(filepath.Join(wurzel, "*"))
	if err != nil || len(ordner) == 0 {
		t.Fatal("keine Fälle", err)
	}
	for _, o := range ordner {
		s, err := htmlBauen(fall(t, o))
		if err != nil {
			t.Fatal(o, err)
		}
		for name, b := range map[string][]byte{"Anschreiben": s.anschreiben, "Lebenslauf": s.lebenslauf, "Bewerbung": s.bewerbung, "Lebenslauf_einspaltig": s.einspaltig} {
			if b != nil {
				if err := os.WriteFile(filepath.Join(o, name+".html"), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// fuellen setzt jeden Text auf wert und gibt leeren Listen zwei Einträge.
func fuellen(v reflect.Value, wert string) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(wert)
	case reflect.Struct:
		for i := range v.NumField() {
			fuellen(v.Field(i), wert)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		fallthrough
	case reflect.Array:
		for i := range v.Len() {
			fuellen(v.Index(i), wert)
		}
	}
}

func TestJederTextIstEscaped(t *testing.T) {
	_, _, foto := beispiel(t)
	var l angaben.Lebenslauf
	var brief model.BriefFertig
	const boese = `"'></style></a><script>alert(1)</script><img src=x onerror=alert(1)>`
	fuellen(reflect.ValueOf(&l).Elem(), boese)
	fuellen(reflect.ValueOf(&brief).Elem(), boese)
	s, err := htmlBauen(l, &brief, foto)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"anschreiben": s.anschreiben, "lebenslauf": s.lebenslauf, "bewerbung": s.bewerbung, "einspaltig": s.einspaltig} {
		h := string(b)
		if strings.Contains(h, "<script") || strings.Contains(h, "<img src=x") || strings.Count(h, "</style>") != 1 {
			t.Errorf("%s: Text ist nicht escaped", name)
		}
		if !strings.Contains(h, "&lt;script&gt;") {
			t.Errorf("%s: Text fehlt", name)
		}
	}
}

func TestNurEingebetteteInhalte(t *testing.T) {
	l, brief, foto := beispiel(t)
	verweis := regexp.MustCompile(`(?:src|href)="([^"]*)"|url\(([^)]*)\)`)
	for _, web := range []string{"example.org/erika", "https://example.org/erika"} {
		l.Person.Web = web
		s, err := htmlBauen(l, brief, foto)
		if err != nil {
			t.Fatal(err)
		}
		for name, f := range map[string]struct {
			html                    []byte
			schriften, fotos, links int
		}{"bewerbung": {s.bewerbung, 4, 2, 2}, "einspaltig": {s.einspaltig, 2, 0, 0}} {
			var schriften, fotos, links int
			for _, m := range verweis.FindAllStringSubmatch(string(f.html), -1) {
				switch u := m[1] + m[2]; {
				case strings.HasPrefix(u, "data:font/woff2;base64,"):
					schriften++
				case strings.HasPrefix(u, "data:image/png;base64,"):
					fotos++
				case u == "https://example.org/erika":
					links++
				default:
					t.Errorf("%s: fremder Verweis %.60s", name, u)
				}
			}
			if schriften != f.schriften || fotos != f.fotos || links != f.links {
				t.Errorf("%s: %d Schriften, %d Fotos, %d Links", name, schriften, fotos, links)
			}
		}
	}
	l.Person.Web = "javascript:alert(1)"
	s, err := htmlBauen(l, brief, foto)
	if err != nil || strings.Contains(string(s.bewerbung), `href="javascript`) {
		t.Error("Link ist nicht https", err)
	}
}

func TestOhneBriefUndFalschesFoto(t *testing.T) {
	l, _, foto := beispiel(t)
	s, err := htmlBauen(l, nil, foto)
	if err != nil || s.anschreiben != nil || s.bewerbung != nil || s.lebenslauf == nil || s.einspaltig == nil {
		t.Error("ohne Brief gibt es nur den Lebenslauf", err)
	}
	if _, err := htmlBauen(l, nil, []byte("<svg onload=alert(1)>")); err == nil {
		t.Error("nur PNG ist erlaubt")
	}
}
