package firmen

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func htmlSeite(adresse, body string) *crawler.Antwort {
	return &crawler.Antwort{URL: adresse, Status: 200, ContentType: "text/html; charset=utf-8", Body: []byte("<html><body><main>" + body + "</main></body></html>")}
}

func inseratSeite(adresse, titel string) *crawler.Antwort {
	return htmlSeite(adresse, "<h1>"+titel+"</h1><p>Werde Teil unseres Teams.</p><h2>Deine Aufgaben</h2><p>Du baust Webanwendungen.</p><h2>Dein Profil</h2><p>Du kennst Go.</p>")
}

// Alle Firmen und Seiten sind erfunden.
func sucheAuf(t *testing.T, seiten ...*crawler.Antwort) ([]model.NeueStelle, []Einladung) {
	t.Helper()
	h := &attrappe{antworten: map[string]*crawler.Antwort{}}
	for _, s := range seiten {
		h.antworten[s.URL] = s
	}
	var einladungen []Einladung
	a := testAdapter()
	a.Melden = func(_ context.Context, e Einladung) { einladungen = append(einladungen, e) }
	stellen, err := a.suchen(context.Background(), h, model.Quelle{Name: "Muster AG", Adresse: seiten[0].URL})
	if err != nil {
		t.Fatal(err)
	}
	return stellen, einladungen
}

func TestJobseiteOhneStelleIstInitiativ(t *testing.T) {
	// «Profil …» und «Bewerbung» sehen wie Abschnitte eines Inserats aus, die Bereiche wie Stellen.
	stellen, ein := sucheAuf(t, htmlSeite(basis+"/jobs", `<h1>Werde Teil unseres Teams</h1><h2>Offene Stellen</h2><p>Zurzeit ist keine Stelle ausgeschrieben.</p>
		<p>Wir freuen uns über deine Initiativbewerbung!</p><p>jobs@beispiel.example</p><h2>Bewerbung</h2><p>Profil anzeigen</p>
		<ul><li><a href="/jobs/frontend-engineer">Frontend Engineer</a></li><li><a href="/jobs/projektleiter">Projektleiter:in</a></li></ul>`),
		htmlSeite(basis+"/jobs/frontend-engineer", "<h1>Frontend Engineer</h1><p>So arbeiten unsere Leute.</p>"))
	if len(stellen) != 0 {
		t.Errorf("Stellen = %q, erwartet keine", titel(stellen))
	}
	if len(ein) != 1 || !ein[0].Entwickler || ein[0].Firma != "Muster AG" || ein[0].Kontakt != "jobs@beispiel.example" || ein[0].Karriereseite != basis+"/jobs" {
		t.Errorf("Einladung = %+v", ein)
	}
}

func TestJobseiteMitZweiInseraten(t *testing.T) {
	seite := func(zusatz string) *crawler.Antwort {
		return htmlSeite(basis+"/jobs", `<h1>Werde Teil unseres Teams</h1><h2>Aufgaben</h2><p>x</p><h2>Profil</h2><p>y</p>`+zusatz+`
		<a href="/jobs/a">Softwareentwickler</a><a href="/jobs/b">System Engineer (m/w/d)</a>
		<a href="/jobs/quer">Jobs für Quereinsteigende</a><a href="/jobs/kultur">So sind wir</a><a href="/jobs/initiativ">Zur Initiativbewerbung</a>`)
	}
	// Auch wenn ein Teilbereich nichts frei hat, zählen die echten Stellen daneben.
	for _, zusatz := range []string{"", "<h2>Lernende</h2><p>Aktuell sind keine Stellen frei.</p>"} {
		s := seite(zusatz)
		if zusatz != "" { // ohne eigene Abschnitte, damit nur die Links zählen
			s.Body = []byte(strings.Replace(string(s.Body), "<h2>Aufgaben</h2>", "", 1))
		}
		stellen, _ := sucheAuf(t, s, inseratSeite(basis+"/jobs/a", "Softwareentwickler"), inseratSeite(basis+"/jobs/b", "System Engineer (m/w/d)"))
		if got := titel(stellen); !slices.Equal(got, []string{"Softwareentwickler", "System Engineer (m/w/d)"}) {
			t.Errorf("zusatz %q: Stellen = %q", zusatz, got)
		}
		for _, s := range stellen {
			if s.Text == "" {
				t.Errorf("%s ohne Text", s.Titel)
			}
		}
	}
}

func TestFrueherGesuchtesZaehltNicht(t *testing.T) {
	h := &attrappe{seiten: map[string]string{basis + "/k": "keine-stellen.html"}}
	stellen, err := testAdapter().suchen(context.Background(), h, model.Quelle{Name: "Muster AG", Adresse: basis + "/k"})
	if err != nil || len(stellen) != 0 {
		t.Errorf("Stellen = %q, %v", titel(stellen), err)
	}
}

// Englische Abschnitte und «Location:» mit dem Wert auf der nächsten Zeile.
func TestDetailEnglischeAbschnitte(t *testing.T) {
	adresse := basis + "/careers/job/1"
	h := &attrappe{antworten: map[string]*crawler.Antwort{adresse: htmlSeite(adresse,
		"<h1><span>Platform Engineer (Hybrid; 100%)</span></h1><p>Location:</p><p>Musterstadt, CH</p><h3>About the Role</h3><p>You run it.</p><h3>Key Responsibilities:</h3><p>Things.</p><h3>About You</h3><p>Go.</p>")}}
	s, err := Detail(context.Background(), h, model.Quelle{Name: "Muster AG"}, adresse)
	if err != nil || len(s) != 1 || s[0].Ort != "Musterstadt, CH" || !strings.Contains(s[0].Text, "You run it.") {
		t.Fatalf("Detail = %+v, %v", s, err)
	}
}

// Mehr Stellen als Abrufe: zuerst passende Titel ohne Text, bekannte bleiben ohne Abruf erhalten.
func TestAbrufeZuerstFuerFehlendeTexte(t *testing.T) {
	h := &attrappe{antworten: map[string]*crawler.Antwort{}}
	var liste strings.Builder
	for i := range 70 {
		titel, adresse := fmt.Sprintf("Fachperson %d (m/w/d)", i), fmt.Sprintf("%s/jobs/%d", basis, i)
		if i == 69 {
			titel = "Softwareentwickler (m/w/d)"
		}
		fmt.Fprintf(&liste, `<li><a href="%s">%s</a></li>`, adresse, titel)
		h.antworten[adresse] = inseratSeite(adresse, titel)
	}
	h.antworten[basis+"/jobs"] = htmlSeite(basis+"/jobs", "<h1>Offene Stellen</h1><ul>"+liste.String()+"</ul>")
	a := testAdapter()
	a.Passt = func(titel string) bool { return strings.HasPrefix(titel, "Software") }
	a.Bekannt = func(_ context.Context, adresse string) []model.NeueStelle { // die ersten 40 sind schon gespeichert
		var i int
		if fmt.Sscanf(adresse, basis+"/jobs/%d", &i); i < 40 {
			return []model.NeueStelle{{Titel: "Gespeichert", URL: adresse}}
		}
		return nil
	}
	stellen, err := a.suchen(context.Background(), h, model.Quelle{Name: "Muster AG", Adresse: basis + "/jobs"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.abgerufen) != 1+maxDetailseiten || h.abgerufen[1] != basis+"/jobs/69" {
		t.Errorf("%d Abrufe, zuerst %q", len(h.abgerufen), h.abgerufen[1])
	}
	mitText, gespeichert := 0, 0
	for _, s := range stellen {
		if s.Text != "" {
			mitText++
		}
		if s.Titel == "Gespeichert" {
			gespeichert++
		}
	}
	if len(stellen) != 70 || mitText != maxDetailseiten || gespeichert != 40 {
		t.Errorf("%d Stellen, %d mit Text, %d gespeicherte; erwartet 70, 30, 40", len(stellen), mitText, gespeichert)
	}
}
