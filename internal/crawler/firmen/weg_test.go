package firmen

import (
	"context"
	"errors"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func html200(adresse, body string) *crawler.Antwort {
	return &crawler.Antwort{URL: adresse, Status: 200, ContentType: "text/html; charset=utf-8", Body: []byte(body)}
}

func TestWegAufDerStellenseite(t *testing.T) {
	const adresse = basis + "/jobs/1"
	inserat := func(rest string) string {
		return `<header><a href="mailto:info@beispiel.example">Mail</a></header><main><h1>Supporter</h1><h2>Aufgaben</h2><p>x</p><h2>Profil</h2><p>y</p>` +
			rest + `</main><footer>zentrale@beispiel.example</footer>`
	}
	posting := func(felder, rest string) string {
		return `<script type="application/ld+json">{"@type":"JobPosting","title":"Supporter","description":"Hilfe"` + felder + `}</script><main>` + rest + `</main>`
	}
	mail := func(a string) model.Bewerbungsweg {
		return model.Bewerbungsweg{Art: model.WegMail, Adresse: a, Fundstelle: adresse, AusInserat: true}
	}
	formular := func(a string) model.Bewerbungsweg {
		return model.Bewerbungsweg{Art: model.WegFormular, Adresse: a, Fundstelle: adresse, AusInserat: true}
	}
	nichts := model.Bewerbungsweg{}
	for name, f := range map[string]struct {
		body string
		want model.Bewerbungsweg
	}{
		"Kopf und Fuss zählen nicht":   {inserat(``), nichts},
		"mailto":                       {inserat(`<a href="mailto:anna@beispiel.example?subject=x">Anna</a>`), mail("anna@beispiel.example")},
		"mailto als Bewerbungsknopf":   {inserat(`<p>beat@beispiel.example</p><a href="mailto:anna@beispiel.example">Jetzt bewerben</a>`), mail("anna@beispiel.example")},
		"Formular gleicher Host":       {inserat(`<a href="/bewerben?job=1">Jetzt bewerben</a>`), formular(basis + "/bewerben?job=1")},
		"Formular vor Kontaktperson":   {inserat(`<p>Fragen: anna@beispiel.example</p><a href="/bewerben">Jetzt bewerben</a>`), formular(basis + "/bewerben")},
		"Bewerbungssystem":             {inserat(`<a href="https://muster.jobs.personio.de/job/1">Online bewerben</a>`), formular("https://muster.jobs.personio.de/job/1")},
		"fremder Host":                 {inserat(`<a href="https://anderswo.example/x">Jetzt bewerben</a>`), nichts},
		"gesperrtes Portal":            {inserat(`<a href="https://www.jobs.ch/x">Jetzt bewerben</a>`), nichts},
		"ohne https":                   {inserat(`<a href="http://www.beispiel.example/bewerben">Jetzt bewerben</a>`), nichts},
		"zwei Formulare":               {inserat(`<a href="/bewerben/1">Bewerben</a><a href="/bewerben/2">Bewerben</a>`), nichts},
		"Sprungmarke auf Formular":     {inserat(`<a href="#f">Jetzt bewerben</a><form id="f"><input type="file"></form>`), formular(adresse)},
		"Sprungmarke ohne Formular":    {inserat(`<a href="#f">Jetzt bewerben</a>`), nichts},
		"JSON-LD applicationContact":   {posting(`,"applicationContact":{"email":"anna@beispiel.example"}`, ``), mail("anna@beispiel.example")},
		"JSON-LD directApply":          {posting(`,"directApply":true`, ``), formular(adresse)},
		"JSON-LD mit Knopf":            {posting(`,"directApply":true`, `<a href="/bewerben">Jetzt bewerben</a>`), formular(basis + "/bewerben")},
		"JSON-LD zwei Adressen":        {posting(`,"applicationContact":{"email":"anna@beispiel.example"}`, `beat@beispiel.example`), nichts},
		"JSON-LD Stelle anderswo":      {posting(`,"url":"/jobs/2"`, `<a href="/bewerben">Jetzt bewerben</a>`), nichts},
		"JSON-LD directApply auswärts": {posting(`,"directApply":true,"url":"https://www.jobs.ch/x"`, ``), nichts},
	} {
		t.Run(name, func(t *testing.T) {
			s := StandardLeser{}.Lesen(html200(adresse, f.body), model.Quelle{})
			if len(s) != 1 {
				t.Fatalf("Stellen: %+v", s)
			}
			if s[0].Weg != f.want {
				t.Errorf("Weg = %+v, erwartet %+v", s[0].Weg, f.want)
			}
		})
	}
}

func TestAllgemeineMail(t *testing.T) {
	for name, f := range map[string]struct {
		body    string
		einzeln bool
		want    string
	}{
		"Fusszeile":             {`<footer>info@beispiel.example</footer>`, false, "info@beispiel.example"},
		"Bewerbung vor info":    {`info@beispiel.example <a href="mailto:jobs@beispiel.example">x</a>`, false, "jobs@beispiel.example"},
		"zwei allgemeine":       {`info@beispiel.example kontakt@beispiel.example`, true, ""},
		"fremde Domain":         {`info@beispiel.example info@webagentur.example`, false, "info@beispiel.example"},
		"Person nur einzeln":    {`anna@beispiel.example`, false, ""},
		"einzige Adresse":       {`muster@anbieter.example`, true, "muster@anbieter.example"},
		"im Skript zählt nicht": {`<script>var a="info@beispiel.example"</script>`, true, ""},
	} {
		if got := AllgemeineMail(html200(basis+"/", f.body), "beispiel.example", f.einzeln); got != f.want {
			t.Errorf("%s: %q, erwartet %q", name, got, f.want)
		}
	}
}

// Gesperrte Portale lehnt Abrufen ab, bevor eine Anfrage entsteht, für jeden Einstieg.
func TestGesperrtePortaleWerdenNieAbgerufen(t *testing.T) {
	for _, adresse := range []string{"https://www.jobs.ch/x", "https://jobscout24.ch/x", "https://swissdevjobs.ch/x", "https://ch.linkedin.com/x"} {
		a := &attrappe{}
		_, err1 := HatStellen(context.Background(), a, adresse)
		_, err2 := Stellen(context.Background(), a, model.Quelle{Name: "x", Adresse: adresse}, nil)
		if !errors.Is(err1, crawler.ErrNichtErlaubt) || !errors.Is(err2, crawler.ErrNichtErlaubt) || len(a.abgerufen) != 0 {
			t.Errorf("%s: %v, %v, Abrufe %v", adresse, err1, err2, a.abgerufen)
		}
	}
	// Eine Antwort, die nach einer Umleitung von einem gesperrten Portal kommt, wird verworfen.
	a := &attrappe{antworten: map[string]*crawler.Antwort{basis + "/jobs": html200("https://www.jobs.ch/x", "geheim")}}
	if r, err := Abrufen(context.Background(), a, basis+"/jobs"); r != nil || !errors.Is(err, crawler.ErrNichtErlaubt) {
		t.Errorf("Umleitung: %v, %v", r, err)
	}
}
