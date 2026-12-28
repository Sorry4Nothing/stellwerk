// Paket vorlage druckt Anschreiben und Lebenslauf: Angaben und Brief in die eigene HTML-Vorlage,
// das PDF macht der Browser-Dienst. Referenz für das Aussehen: referenz/erzeugen.py.
package vorlage

import (
	"bytes"
	"embed"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"path"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

//go:embed bewerbung.html einspaltig.html bewerbung.css schriften
var dateien embed.FS

var (
	bewerbungHTML  = laden("bewerbung.html", "bewerbung.css")
	einspaltigHTML = laden("einspaltig.html")
)

// laden liest Vorlagen und setzt die Schriften als data: ein. Der erste Name ist die Hauptvorlage.
func laden(namen ...string) *template.Template {
	schriften, err := dateien.ReadDir("schriften")
	if err != nil {
		panic(err) // eingebettet: kann nur beim Bauen fehlen
	}
	var ersetzen []string
	for _, s := range schriften {
		pfad := path.Join("schriften", s.Name())
		if path.Ext(pfad) == ".woff2" {
			ersetzen = append(ersetzen, pfad, dataURL("font/woff2", lesen(pfad)))
		}
	}
	schrift := strings.NewReplacer(ersetzen...)
	t := template.New("")
	for _, n := range namen {
		template.Must(t.New(n).Parse(schrift.Replace(string(lesen(n)))))
	}
	return t.Lookup(namen[0])
}

func lesen(pfad string) []byte {
	b, err := dateien.ReadFile(pfad)
	if err != nil {
		panic(err)
	}
	return b
}

func dataURL(typ string, b []byte) string {
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b)
}

type daten struct {
	Person     angaben.Person
	Link       string
	Lebenslauf *angaben.Inhalt // nil: nur das Anschreiben
	Brief      *model.BriefFertig
	Foto       template.URL
}

type seiten struct{ anschreiben, lebenslauf, bewerbung, einspaltig []byte } // HTML; anschreiben und bewerbung nil ohne Brief

func htmlBauen(l angaben.Lebenslauf, brief *model.BriefFertig, foto []byte) (seiten, error) {
	var s seiten
	if http.DetectContentType(foto) != "image/png" {
		return s, errors.New("Das Foto ist kein PNG.")
	}
	d := daten{Person: l.Person, Link: "https://" + strings.TrimPrefix(l.Person.Web, "https://"),
		Lebenslauf: &l.Lebenslauf, Foto: template.URL(dataURL("image/png", foto))} // Typ fest, Inhalt Base64
	var fehler error
	bauen := func(t *template.Template, d daten) []byte {
		var b bytes.Buffer
		if t.Execute(&b, d) != nil {
			fehler = errors.New("Die Vorlage lässt sich nicht füllen.") // ohne Ursache: sie könnte Angaben zeigen
		}
		return b.Bytes()
	}
	s.lebenslauf = bauen(bewerbungHTML, d)
	s.einspaltig = bauen(einspaltigHTML, d)
	if brief != nil {
		d.Brief = brief
		s.bewerbung = bauen(bewerbungHTML, d)
		d.Lebenslauf = nil
		s.anschreiben = bauen(bewerbungHTML, d)
	}
	return s, fehler
}
