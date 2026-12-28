package entdecken

import (
	"context"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func (u *textUmgebung) weg(t *testing.T, id int64) model.Bewerbungsweg {
	t.Helper()
	w, err := u.st.BewerbungswegLesen(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// firmaOffen legt eine Firma an, deren Webseite noch nicht geprüft ist.
func (u *textUmgebung) firmaOffen(t *testing.T, liste ...store.Kandidat) {
	t.Helper()
	if err := u.st.FirmenErsetzen(context.Background(), liste); err != nil {
		t.Fatal(err)
	}
}

const (
	startseite = "https://beispiel.example/"
	inseratA   = `<main><h1>Sachbearbeiter Buchhaltung (m/w/d)</h1><p>Arbeitsort: Musterstadt</p><h2>Aufgaben</h2><p>Buchen</p><h2>Profil</h2><p>Genau</p>
		<a href="/bewerben/1">Jetzt bewerben</a></main>`
)

var beispielAG = store.Kandidat{Host: "beispiel.example", Name: "Beispiel AG", Ort: "Musterstadt", Website: startseite}

func TestWegKlarerTreffer(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		startseite:                          `<a href="/karriere">Karriere</a>`,
		"https://beispiel.example/karriere": `<a href="/karriere/buchhaltung">Sachbearbeiter Buchhaltung (m/w/d)</a><a href="/karriere/bau">Projektleiter Bau (m/w/d)</a>`,
		"https://beispiel.example/karriere/buchhaltung": inseratA,
	}}
	u := neueTextUmgebung(t, a)
	u.firmaOffen(t, beispielAG)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
	if j.TextSuche != model.TextSucheLaeuft {
		t.Errorf("vor der Suche: %q", j.TextSuche)
	}

	u.e.Ergaenzen(context.Background())

	got := u.job(t, j.ID)
	if !strings.Contains(got.Text, "Buchen") || got.TextRang != model.TextRangFirmenseite || got.TextSuche != "" {
		t.Fatalf("Stelle: %+v", got)
	}
	want := model.Bewerbungsweg{Art: model.WegFormular, Adresse: "https://beispiel.example/bewerben/1",
		Fundstelle: "https://beispiel.example/karriere/buchhaltung", AusInserat: true}
	if w := u.weg(t, j.ID); w != want {
		t.Errorf("Weg = %+v", w)
	}
	for _, adr := range a.abgerufen {
		if !strings.HasPrefix(adr, startseite) || strings.HasSuffix(adr, "/bau") {
			t.Errorf("unnötiger Abruf %s", adr)
		}
	}
}

func TestWegZweiAehnlicheStellen(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		seiteBeispiel: seiteMit(
			posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text A an a@beispiel.example", "https://karriere.beispiel.example/stelle/5"),
			posting("Sachbearbeiter Buchhaltung", "Musterstadt", "Text B an b@beispiel.example", "https://karriere.beispiel.example/stelle/6")),
	}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")

	u.e.Ergaenzen(context.Background())

	got := u.job(t, j.ID)
	if got.Text != "" || got.TextSuche != model.TextSucheNichtGefunden || len(got.Fundorte) != 1 {
		t.Errorf("Stelle verändert: %+v", got)
	}
	if w := u.weg(t, j.ID); w.Art != model.WegKeiner || w.Adresse != "" {
		t.Errorf("Weg = %+v", w)
	}
}

func TestWegAllgemeineAdresse(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		seiteBeispiel:                      seiteMit(posting("Elektroinstallateur", "Musterstadt", "x", "https://karriere.beispiel.example/stelle/2")),
		startseite:                         `<a href="/kontakt">Kontakt</a>`,
		"https://beispiel.example/kontakt": `<p>Schreib an info@beispiel.example</p>`,
	}}
	u := neueTextUmgebung(t, a)
	u.firma(t, "beispiel.example", "Beispiel AG", seiteBeispiel)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
	j2 := u.mailStelle(t, "Beispiel AG", "Projektleiter Bau", "")

	u.e.Ergaenzen(context.Background())

	want := model.Bewerbungsweg{Art: model.WegMail, Adresse: "info@beispiel.example", Fundstelle: "https://beispiel.example/kontakt"}
	if w, w2 := u.weg(t, j.ID), u.weg(t, j2.ID); w != want || w2 != want {
		t.Errorf("Wege = %+v, %+v", w, w2)
	}
	if got := u.job(t, j.ID); got.Text != "" || got.TextSuche != model.TextSucheNichtGefunden {
		t.Errorf("Stelle: %+v", got)
	}
	// Zwei Stellen derselben Firma: jede Seite wird im Durchgang nur einmal geholt.
	if len(a.abgerufen) != 3 {
		t.Errorf("Abrufe %v", a.abgerufen)
	}
}

func TestWegNichtsGefundenUndPortalLinkUnberuehrt(t *testing.T) {
	ctx := context.Background()
	a := &attrappe{}
	u := neueTextUmgebung(t, a)
	const link = "https://www.jobs.ch/de/stellenangebote/detail/1/"
	j, _, err := u.st.StelleSpeichern(ctx, model.NeueStelle{Titel: "Sachbearbeiter", Firma: "Unbekannt GmbH", Ort: "Musterstadt", URL: link})
	if err != nil {
		t.Fatal(err)
	}
	// Auch eine Firma, deren Webseite angeblich auf dem Portal liegt, führt zu keinem Abruf.
	u.firmaOffen(t, store.Kandidat{Host: "linkedin.com", Name: "Portal AG", Ort: "Musterstadt", Website: "https://www.linkedin.com/company/x"})
	j2 := u.mailStelle(t, "Portal AG", "Sachbearbeiter", "")

	u.e.Ergaenzen(ctx)

	if w := u.weg(t, j.ID); w != (model.Bewerbungsweg{Art: model.WegKeiner, Fundstelle: link}) {
		t.Errorf("Weg = %+v", w)
	}
	if w := u.weg(t, j2.ID); w.Art != model.WegKeiner {
		t.Errorf("Weg = %+v", w)
	}
	if u.job(t, j.ID).TextSuche != model.TextSucheNichtGefunden || len(a.abgerufen) != 0 {
		t.Errorf("Abrufe %v", a.abgerufen)
	}
}

func TestWegSperreUndVerbotHaltenAn(t *testing.T) {
	for name, fehler := range map[string]error{"403": crawler.ErrGesperrt, "robots": crawler.ErrNichtErlaubt} {
		t.Run(name, func(t *testing.T) {
			a := &attrappe{fehler: map[string]error{startseite: fehler}}
			u := neueTextUmgebung(t, a)
			u.firmaOffen(t, beispielAG)
			j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
			u.mailStelle(t, "Beispiel AG", "Projektleiter Bau", "")
			u.e.Ergaenzen(context.Background())
			if w := u.weg(t, j.ID); w.Art != model.WegKeiner || len(a.abgerufen) != 1 {
				t.Errorf("Weg %+v, Abrufe %v", w, a.abgerufen)
			}
			if z, _ := u.st.FirmenZaehlen(context.Background()); z.Verboten+z.Gesperrt != 1 {
				t.Errorf("Zahlen %+v", z)
			}
		})
	}
	// Sperre erst auf der Kontaktseite: kein weiterer Abruf, kein Vorschlag.
	a := &attrappe{seiten: map[string]string{startseite: `<a href="/kontakt">Kontakt</a><a href="/impressum">Impressum</a>`},
		fehler: map[string]error{"https://beispiel.example/kontakt": crawler.ErrGesperrt}}
	u := neueTextUmgebung(t, a)
	u.firmaOffen(t, beispielAG)
	j := u.mailStelle(t, "Beispiel AG", "Sachbearbeiter Buchhaltung", "")
	u.e.Ergaenzen(context.Background())
	if w := u.weg(t, j.ID); w.Art != model.WegKeiner || len(a.abgerufen) != 2 {
		t.Errorf("Weg %+v, Abrufe %v", w, a.abgerufen)
	}
}

func TestWegGleicherNameZweiFirmen(t *testing.T) {
	a := &attrappe{seiten: map[string]string{"https://a.example/": "info@a.example", "https://b.example/": "info@b.example"}}
	u := neueTextUmgebung(t, a)
	u.firmaOffen(t, store.Kandidat{Host: "a.example", Name: "Muster AG", Ort: "Andernorts", Website: "https://a.example/"},
		store.Kandidat{Host: "b.example", Name: "Muster GmbH", Ort: "Musterstadt", Website: "https://b.example/"})
	j := u.mailStelle(t, "Muster AG", "Sachbearbeiter", "")
	j2, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: "Projektleiter", Firma: "Muster AG", Ort: "Dritthausen"})
	if err != nil {
		t.Fatal(err)
	}
	u.e.Ergaenzen(context.Background())
	if w := u.weg(t, j.ID); w.Adresse != "info@b.example" {
		t.Errorf("Weg = %+v", w)
	}
	if w := u.weg(t, j2.ID); w.Art != model.WegKeiner {
		t.Errorf("mehrdeutig: %+v", w)
	}
}
