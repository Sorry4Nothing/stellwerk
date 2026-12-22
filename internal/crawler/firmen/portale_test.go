package firmen

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestIstPortal(t *testing.T) {
	ja := []string{
		"muster.jobs.personio.de", "muster.jobs.personio.com", "jobs.personio.de", "join.com", "www.join.com",
		"recruitingapp-1234.umantis.com", "apply.refline.ch", "MUSTER.Jobs.Personio.DE", "join.com.",
	}
	nein := []string{
		"", "personio.de", "www.personio.de", "personio.com", "evil-join.com", "join.com.evil.example",
		"umantis.com.example", "xumantis.com", "refline.ch.example", "www.beispiel.example", "abacus.ch",
	}
	for _, h := range ja {
		if !IstPortal(h) {
			t.Errorf("IstPortal(%q) = false", h)
		}
	}
	for _, h := range nein {
		if IstPortal(h) {
			t.Errorf("IstPortal(%q) = true", h)
		}
	}
}

const portal = "https://muster.jobs.personio.de"

func portalQuelle() model.Quelle {
	return model.Quelle{ID: 4, Name: "Beispiel AG", Adresse: basis + "/karriere"}
}

func TestSuchenFolgtPortalLinks(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		basis + "/karriere":             "karriere-mit-portalen.html",
		portal + "/":                    "portal-liste.html",
		portal + "/job/101?language=de": "portal-job.html",
	}}
	stellen, err := testAdapter().suchen(context.Background(), a, portalQuelle())
	if err != nil {
		t.Fatal(err)
	}
	if got := titel(stellen); !reflect.DeepEqual(got, []string{"Elektroniker/in EFZ"}) {
		t.Fatalf("Titel = %q", got)
	}
	// Die Firma bleibt die der Karriereseite, auch wenn das JSON-LD des Systems
	// («Personio Muster GmbH») etwas anderes nennt.
	if s := stellen[0]; s.Firma != "Beispiel AG" || s.Ort != "Musterstadt" {
		t.Errorf("Stelle: %+v", s)
	}
	// Das Fremdsystem und andere Mandanten des Systems werden nie abgerufen.
	want := []string{basis + "/karriere", portal + "/", portal + "/job/101?language=de"}
	if !reflect.DeepEqual(a.abgerufen, want) {
		t.Errorf("Abrufe = %q, erwartet %q", a.abgerufen, want)
	}
}

func TestPortalFirmaBleibtDieDerKarriereseite(t *testing.T) {
	// Eine Liste im Bewerbungssystem ohne Detailseite: die Firma ist die der Karriereseite.
	a := &attrappe{seiten: map[string]string{
		basis + "/karriere": "karriere-mit-portalen.html",
		portal + "/":        "portal-liste.html",
	}}
	stellen, err := testAdapter().suchen(context.Background(), a, portalQuelle())
	if err != nil || len(stellen) != 1 {
		t.Fatalf("Stellen: %+v, %v", stellen, err)
	}
	if s := stellen[0]; s.Firma != "Beispiel AG" || s.URL != portal+"/job/101?language=de" || s.QuelleID != 4 {
		t.Errorf("Stelle: %+v", s)
	}
}

func TestPortalRobotsVerbietetOderSperrt(t *testing.T) {
	verboten := fmt.Errorf("%w: /", crawler.ErrNichtErlaubt)
	gesperrt := fmt.Errorf("HTTP 403: %w", crawler.ErrGesperrt)
	for _, tt := range []struct {
		name string
		err  error
	}{{"robots.txt verbietet", verboten}, {"403 stoppt", gesperrt}} {
		a := &attrappe{
			seiten: map[string]string{basis + "/karriere": "karriere-mit-portalen.html"},
			fehler: map[string]error{portal + "/": tt.err},
		}
		stellen, err := testAdapter().suchen(context.Background(), a, portalQuelle())
		if !errors.Is(err, tt.err) || len(stellen) != 0 {
			t.Errorf("%s: %v, %+v", tt.name, err, stellen)
		}
		// Nach dem Fehler kein weiterer Abruf (kein Umgehen, kein zweiter Versuch).
		if want := []string{basis + "/karriere", portal + "/"}; !reflect.DeepEqual(a.abgerufen, want) {
			t.Errorf("%s: Abrufe = %q", tt.name, a.abgerufen)
		}
	}
}

func TestDetailLinksMitPortalen(t *testing.T) {
	seite := &crawler.Antwort{URL: basis + "/karriere", Body: []byte(`
		<a href="https://muster.jobs.personio.de/">Stellen</a>
		<a href="https://www.personio.de/">Personio</a>
		<a href="https://fremd.example/jobs/x">Fremd</a>
		<a href="/stellen/a">A</a>`)}
	want := []string{"https://muster.jobs.personio.de/", basis + "/stellen/a"}
	if got := detailLinks(seite); !reflect.DeepEqual(got, want) {
		t.Errorf("detailLinks = %q, erwartet %q", got, want)
	}
	// Von einem Bewerbungssystem aus geht es nicht zu einem anderen.
	seite = &crawler.Antwort{URL: portal + "/", Body: []byte(`<a href="https://join.com/companies/x">x</a><a href="/job/1">y</a>`)}
	if got := detailLinks(seite); !reflect.DeepEqual(got, []string{portal + "/job/1"}) {
		t.Errorf("detailLinks im System = %q", got)
	}
}

func TestHatStellenUeberPortal(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		basis + "/karriere": "karriere-mit-portalen.html",
		portal + "/":        "portal-liste.html",
	}}
	if ok, err := HatStellen(context.Background(), a, basis+"/karriere"); !ok || err != nil {
		t.Errorf("HatStellen = %v, %v", ok, err)
	}
}
