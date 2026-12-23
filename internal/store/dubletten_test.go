package store

import (
	"context"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func speichern(t *testing.T, s *Store, n model.NeueStelle) (model.Job, bool) {
	t.Helper()
	j, neu, err := s.StelleSpeichern(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	return j, neu
}

func TestDublettenAusVerschiedenenQuellen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	adzuna, _ := s.QuelleAnlegen(ctx, "Adzuna", model.ArtAdzuna, "")
	suche, _ := s.QuelleAnlegen(ctx, "Suchmaschine", model.ArtPortal, "")
	firma, _ := s.QuelleAnlegen(ctx, "Muster", model.ArtFirma, "")

	a, neu := speichern(t, s, model.NeueStelle{Titel: "Webentwickler (m/w/d) 100%", Firma: "Muster AG Schweiz", Ort: "8000 Zürich",
		URL: "https://adzuna.example/land/ad/1?utm_source=x", QuelleID: adzuna.ID})
	if !neu {
		t.Fatal("erste Stelle muss neu sein")
	}
	// Portal: Firma ohne Zusatz, Titel ohne Pensum, Ort ohne Postleitzahl, leerer Text wird später gefüllt.
	b, neu := speichern(t, s, model.NeueStelle{Titel: "Webentwickler", Firma: "Muster AG", Ort: "Zürich",
		URL: "https://muster.example/jobs/web", Text: "Du baust Webanwendungen.", Kontakt: "jobs@muster.example", QuelleID: suche.ID})
	if neu || b.ID != a.ID {
		t.Fatalf("Firma/Ort mit Zusatz: neu=%v, ids %d/%d", neu, a.ID, b.ID)
	}
	if b.Text == "" || b.Kontakt == "" {
		t.Fatal("leere Felder müssen aus dem neuen Fund gefüllt werden")
	}
	// Firmenseite: gleiche Adresse wie das Portal, aber mit Tracking, Fragment, Schrägstrich und anderem Ort.
	c, neu := speichern(t, s, model.NeueStelle{Titel: "Webentwickler 100%", Firma: "Muster AG (CH)", Ort: "Winterthur",
		URL: "https://MUSTER.example/jobs/web/?utm_campaign=y&gclid=1#bewerben", QuelleID: firma.ID})
	if neu || c.ID != a.ID {
		t.Fatalf("gleiche Adresse: neu=%v, ids %d/%d", neu, a.ID, c.ID)
	}
	if len(c.Fundorte) != 2 {
		t.Fatalf("erwartet 2 Fundorte (die dritte Adresse ist dieselbe wie die zweite), bekam %d", len(c.Fundorte))
	}
	n := 0
	s.db.QueryRow(`SELECT COUNT(*) FROM job`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d Stellen statt 1", n)
	}
}

func TestZweiEchteStellenBleibenGetrennt(t *testing.T) {
	s := neuerStore(t)
	faelle := []struct{ a, b model.NeueStelle }{
		{model.NeueStelle{Titel: "Software Engineer Backend", Firma: "Muster AG", Ort: "Zürich", URL: "https://muster.example/jobs/1"},
			model.NeueStelle{Titel: "Software Engineer Frontend", Firma: "Muster AG", Ort: "Zürich", URL: "https://muster.example/jobs/2"}},
		{model.NeueStelle{Titel: "Senior Entwickler", Firma: "Muster AG", Ort: "Zürich", URL: "https://muster.example/jobs/3"},
			model.NeueStelle{Titel: "Junior Entwickler", Firma: "Muster AG", Ort: "Zürich", URL: "https://muster.example/jobs/4"}},
		{model.NeueStelle{Titel: "ICT Supporter", Firma: "Beispiel AG", Ort: "Zürich", URL: "https://beispiel.example/jobs/5"},
			model.NeueStelle{Titel: "ICT Supporter", Firma: "Beispiel AG", Ort: "Bern", URL: "https://beispiel.example/jobs/6"}},
		// Beide Stellen nur über die Startseite der Karriereseite gefunden: dieselbe Adresse, aber keine Stellenadresse.
		{model.NeueStelle{Titel: "Schreiner", Firma: "Holz AG", Ort: "Luzern", URL: "https://holz.example/"},
			model.NeueStelle{Titel: "Zeichner", Firma: "Holz AG", Ort: "Luzern", URL: "https://holz.example/"}},
		// Listenseite mit eigener Adresse, die für zwei Stellen als Fundort dient.
		{model.NeueStelle{Titel: "Software Engineer Backend", Firma: "Liste AG", Ort: "Bern", URL: "https://liste.example/karriere"},
			model.NeueStelle{Titel: "Software Engineer Frontend", Firma: "Liste AG", Ort: "Bern", URL: "https://liste.example/karriere/"}},
		// Leere Firma gegen leere Firma bei ähnlichem, aber anders geschriebenem Titel.
		{model.NeueStelle{Titel: "Sachbearbeiter Buchhaltung", Ort: "Zürich", URL: "https://a.example/1"},
			model.NeueStelle{Titel: "Buchhaltung Sachbearbeiter 80%", Ort: "Zürich", URL: "https://b.example/2"}},
		// Andere Firma, gleicher Titel und Ort.
		{model.NeueStelle{Titel: "Koch", Firma: "Alpha AG", Ort: "Bern"}, model.NeueStelle{Titel: "Koch", Firma: "Beta AG", Ort: "Bern"}},
	}
	for i, f := range faelle {
		a, _ := speichern(t, s, f.a)
		b, neu := speichern(t, s, f.b)
		if !neu || a.ID == b.ID {
			t.Errorf("Fall %d (%s / %s): zusammengelegt", i, f.a.Titel, f.b.Titel)
		}
	}
}

func TestFundortOhneTrackingIstKeinZweiterFundort(t *testing.T) {
	s := neuerStore(t)
	a := model.NeueStelle{Titel: "Koch", Firma: "Alpha AG", Ort: "Bern", URL: "https://alpha.example/jobs/9"}
	speichern(t, s, a)
	a.URL = "https://alpha.example/jobs/9/?utm_source=newsletter"
	j, neu := speichern(t, s, a)
	if neu || len(j.Fundorte) != 1 {
		t.Fatalf("neu=%v, %d Fundorte", neu, len(j.Fundorte))
	}
}

func TestDublettenAufDemWeg(t *testing.T) {
	// Eine bereits beworbene Stelle nimmt einen späteren Fund aus anderer Quelle auf, ohne den Stand zu ändern.
	ctx := context.Background()
	s := neuerStore(t)
	j, _ := speichern(t, s, model.NeueStelle{Titel: "Koch", Firma: "Alpha AG", Ort: "Bern", URL: "https://alpha.example/jobs/9"})
	if err := s.StatusSetzen(ctx, j.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	k, neu := speichern(t, s, model.NeueStelle{Titel: "Koch (m/w/d)", Firma: "Alpha AG Schweiz", Ort: "3000 Bern", URL: "https://adzuna.example/ad/5"})
	if neu || k.ID != j.ID || k.Status != model.StatusBeworben || len(k.Fundorte) != 2 {
		t.Fatalf("neu=%v status=%s fundorte=%d", neu, k.Status, len(k.Fundorte))
	}
}

func TestUmlauteSindDieselbeStelle(t *testing.T) {
	s := neuerStore(t)
	a, neu := speichern(t, s, model.NeueStelle{Titel: "iOS Entwickler", Firma: "Müller Software AG", Ort: "Zürich", URL: "https://mueller.example/jobs/1"})
	if !neu {
		t.Fatal("erste Stelle muss neu sein")
	}
	// Anderer Link und andere Schreibweise: gleicher Schlüssel allein genügt.
	b, neu := speichern(t, s, model.NeueStelle{Titel: "iOS Entwickler", Firma: "Mueller Software AG", Ort: "Zuerich", URL: "https://portal.example/ad/9"})
	if neu || b.ID != a.ID {
		t.Fatalf("Zürich/Zuerich: neu=%v, ids %d/%d", neu, a.ID, b.ID)
	}
	if len(b.Fundorte) != 2 {
		t.Fatalf("%d Fundorte statt 2", len(b.Fundorte))
	}
}
