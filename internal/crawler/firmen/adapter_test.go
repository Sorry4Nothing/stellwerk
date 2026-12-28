package firmen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const basis = "https://www.beispiel.example"

// attrappe ersetzt den Client: sie liefert gespeicherte Seiten oder Fehler und
// merkt sich, was abgerufen wurde.
type attrappe struct {
	seiten    map[string]string           // Adresse -> Datei in testdata
	fehler    map[string]error            // Adresse -> Fehler
	antworten map[string]*crawler.Antwort // fertige Antworten (z. B. PDF), gehen vor
	abgerufen []string
}

func (a *attrappe) Holen(_ context.Context, adresse string) (*crawler.Antwort, error) {
	a.abgerufen = append(a.abgerufen, adresse)
	if err := a.fehler[adresse]; err != nil {
		return nil, err
	}
	if r, ok := a.antworten[adresse]; ok {
		return r, nil
	}
	datei, ok := a.seiten[adresse]
	if !ok {
		return &crawler.Antwort{URL: adresse, Status: 404}, nil
	}
	body, err := os.ReadFile(filepath.Join("testdata", datei))
	if err != nil {
		return nil, err
	}
	return &crawler.Antwort{URL: adresse, Status: 200, Body: body}, nil
}

func testAdapter() *adapter {
	jetzt := func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	return &adapter{jetzt: jetzt, leser: StandardLeser{Jetzt: jetzt}}
}

func titel(stellen []model.NeueStelle) []string {
	var t []string
	for _, s := range stellen {
		t = append(t, s.Titel)
	}
	return t
}

func TestSuchen(t *testing.T) {
	gesperrt := fmt.Errorf("HTTP 429: %w", crawler.ErrGesperrt)
	tests := []struct {
		name       string
		a          attrappe
		adresse    string
		wantTitel  []string
		wantFehler error
		wantCalls  []string
	}{
		{
			name:      "einzelnes JobPosting",
			a:         attrappe{seiten: map[string]string{basis + "/job": "einzeln.html"}},
			adresse:   basis + "/job",
			wantTitel: []string{"Applikationsentwickler/in"},
			wantCalls: []string{basis + "/job"},
		},
		{
			name:      "@graph mit Nebenobjekten",
			a:         attrappe{seiten: map[string]string{basis + "/g": "graph.html"}},
			adresse:   basis + "/g",
			wantTitel: []string{"ICT Supporter", "Systemtechniker 100%"},
		},
		{
			name:      "Array, @type als Liste, verschachtelt",
			a:         attrappe{seiten: map[string]string{basis + "/a": "array.html"}},
			adresse:   basis + "/a",
			wantTitel: []string{"Informatiker EFZ", "Webentwickler", "Praktikant ICT"},
		},
		{
			name: "Übersicht folgt Links, kaputte Detailseite bleibt als Listeneintrag",
			a: attrappe{seiten: map[string]string{
				basis + "/jobs":                   "uebersicht.html",
				basis + "/jobs/entwickler":        "detail-entwickler.html",
				basis + "/jobs/support?ref=a&b=1": "detail-support.html",
			}},
			adresse:   basis + "/jobs",
			wantTitel: []string{"Softwareentwickler", "Supporter 60-80%", "Kaputte Seite"},
			wantCalls: []string{basis + "/jobs", basis + "/jobs/entwickler", basis + "/jobs/support?ref=a&b=1", basis + "/jobs/kaputt"},
		},
		{
			name: "Detailseite mit Netzfehler: Listeneintrag bleibt",
			a: attrappe{
				seiten: map[string]string{
					basis + "/jobs":                   "uebersicht.html",
					basis + "/jobs/support?ref=a&b=1": "detail-support.html",
				},
				fehler: map[string]error{basis + "/jobs/entwickler": errors.New("Zeitüberschreitung")},
			},
			adresse:   basis + "/jobs",
			wantTitel: []string{"Entwickler", "Supporter 60-80%", "Kaputte Seite"},
		},
		{
			name:      "abgelaufene Stellen fallen weg, heute gültige bleiben",
			a:         attrappe{seiten: map[string]string{basis + "/x": "abgelaufen.html"}},
			adresse:   basis + "/x",
			wantTitel: []string{"Heute noch gültig"},
		},
		{
			name:      "kaputtes JSON-LD wird übersprungen",
			a:         attrappe{seiten: map[string]string{basis + "/k": "kaputt.html"}},
			adresse:   basis + "/k",
			wantTitel: []string{"Heile Stelle"},
		},
		{
			name: "Sperre mitten im Lauf: Teilergebnis bleibt",
			a: attrappe{
				seiten: map[string]string{
					basis + "/jobs":            "uebersicht.html",
					basis + "/jobs/entwickler": "detail-entwickler.html",
				},
				fehler: map[string]error{basis + "/jobs/support?ref=a&b=1": gesperrt},
			},
			adresse:    basis + "/jobs",
			wantTitel:  []string{"Softwareentwickler", "Support", "Kaputte Seite"},
			wantFehler: crawler.ErrGesperrt,
			wantCalls:  []string{basis + "/jobs", basis + "/jobs/entwickler", basis + "/jobs/support?ref=a&b=1"},
		},
		{
			name:       "robots.txt verbietet die Übersicht",
			a:          attrappe{fehler: map[string]error{basis + "/jobs": fmt.Errorf("%w: /jobs", crawler.ErrNichtErlaubt)}},
			adresse:    basis + "/jobs",
			wantFehler: crawler.ErrNichtErlaubt,
		},
		{
			name:       "Sperre auf der Übersicht",
			a:          attrappe{fehler: map[string]error{basis + "/jobs": gesperrt}},
			adresse:    basis + "/jobs",
			wantFehler: crawler.ErrGesperrt,
		},
		{
			name:       "Übersicht antwortet mit 404",
			a:          attrappe{},
			adresse:    basis + "/weg",
			wantFehler: errors.New("egal"), // nur: es gibt einen Fehler
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stellen, err := testAdapter().suchen(context.Background(), &tt.a, model.Quelle{ID: 7, Name: "Testquelle", Adresse: tt.adresse})
			switch {
			case tt.wantFehler == nil && err != nil:
				t.Fatalf("unerwarteter Fehler: %v", err)
			case tt.wantFehler != nil && err == nil:
				t.Fatal("Fehler erwartet")
			case tt.wantFehler == crawler.ErrGesperrt || tt.wantFehler == crawler.ErrNichtErlaubt:
				if !errors.Is(err, tt.wantFehler) {
					t.Fatalf("Fehler %v enthält nicht %v", err, tt.wantFehler)
				}
			}
			if got := titel(stellen); !reflect.DeepEqual(got, tt.wantTitel) {
				t.Errorf("Titel = %q, erwartet %q", got, tt.wantTitel)
			}
			if tt.wantCalls != nil && !reflect.DeepEqual(tt.a.abgerufen, tt.wantCalls) {
				t.Errorf("Abrufe = %q, erwartet %q", tt.a.abgerufen, tt.wantCalls)
			}
			for _, s := range stellen {
				if s.QuelleID != 7 || s.IstVermittler {
					t.Errorf("QuelleID/IstVermittler falsch: %+v", s)
				}
			}
		})
	}
}

func TestFelderEinzelnesJobPosting(t *testing.T) {
	a := attrappe{seiten: map[string]string{basis + "/job": "einzeln.html"}}
	stellen, err := testAdapter().suchen(context.Background(), &a, model.Quelle{ID: 3, Name: "Quelle", Adresse: basis + "/job"})
	if err != nil || len(stellen) != 1 {
		t.Fatalf("stellen=%v err=%v", stellen, err)
	}
	want := model.NeueStelle{
		Titel:         "Applikationsentwickler/in",
		Firma:         "Muster Software GmbH",
		Ort:           "Musterstadt",
		PensumMin:     80,
		PensumMax:     100,
		Text:          "Du entwickelst Software für Kunden & Partner.\nGo\nSQL\nWir bieten 80 – 100 % Pensum.\nStart nach Vereinbarung.",
		Kontakt:       "jobs@muster-software.example",
		Bewerbungsweg: "direkt über die Webseite",
		Weg:           model.Bewerbungsweg{Art: model.WegMail, Adresse: "jobs@muster-software.example", Fundstelle: basis + "/job", AusInserat: true},
		URL:           basis + "/jobs/applikationsentwickler",
		QuelleID:      3,
	}
	if stellen[0] != want {
		t.Errorf("Stelle =\n%+v\nerwartet\n%+v", stellen[0], want)
	}
}

func TestFirmaOrtUndPensumAusGraph(t *testing.T) {
	a := attrappe{seiten: map[string]string{basis + "/g": "graph.html"}}
	stellen, _ := testAdapter().suchen(context.Background(), &a, model.Quelle{ID: 1, Name: "Quelle", Adresse: basis + "/g"})
	if len(stellen) != 2 {
		t.Fatalf("stellen=%v", stellen)
	}
	if s := stellen[0]; s.Firma != "Beispiel AG" || s.Ort != "Musterstadt, Beispieldorf" || s.URL != basis+"/g" {
		t.Errorf("erste Stelle: %+v", s)
	}
	// Ohne hiringOrganization gilt der Name der Quelle; Pensum steht im Titel.
	if s := stellen[1]; s.Firma != "Quelle" || s.PensumMin != 100 || s.PensumMax != 100 {
		t.Errorf("zweite Stelle: %+v", s)
	}
}

func TestPensum(t *testing.T) {
	tests := []struct {
		in       string
		min, max int
	}{
		{"80-100%", 80, 100},
		{"80 – 100 %", 80, 100},
		{"80% - 100%", 80, 100},
		{"Pensum 60 bis 80%", 60, 80},
		{"100%", 100, 100},
		{"Teilzeit 50 %", 50, 50},
		{"100-80%", 80, 100},
		{"kein Pensum angegeben", 0, 0},
		{"150%", 0, 0},
		{"0%", 0, 0},
		{"", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if min, max := pensum([]string{tt.in}); min != tt.min || max != tt.max {
				t.Errorf("pensum(%q) = %d, %d; erwartet %d, %d", tt.in, min, max, tt.min, tt.max)
			}
		})
	}
	// Die erste Quelle mit Treffer gewinnt.
	if min, max := pensum([]string{"", "Titel 60%", "Text 100%"}); min != 60 || max != 60 {
		t.Errorf("Reihenfolge: %d, %d", min, max)
	}
}

func TestReinerText(t *testing.T) {
	tests := []struct{ in, want string }{
		{"<p>Eins</p><p>Zwei</p>", "Eins\nZwei"},
		{"A<br/>B<br>C", "A\nB\nC"},
		{"Tom &amp; Jerry &lt;3", "Tom & Jerry <3"},
		{"&lt;p&gt;Maskiert&lt;/p&gt;&lt;p&gt;Text&lt;/p&gt;", "Maskiert\nText"},
		{"  viel   Platz \n\n\n\n da ", "viel Platz\nda"},
		{"<script>x</script>Text", "xText"}, // shortcut: Tags fallen weg, Inhalt bleibt; der Text wird nie als HTML ausgegeben
	}
	for _, tt := range tests {
		if got := reinerText(tt.in); got != tt.want {
			t.Errorf("reinerText(%q) = %q, erwartet %q", tt.in, got, tt.want)
		}
	}
}

func TestDetailLinks(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&sb, `<a href="/stellen/%d">x</a><a href="/stellen/%d">dup</a>`, i, i)
	}
	sb.WriteString(`<a href="/kontakt">k</a><a href="/karriere/">Übersicht</a><a href="/karriere/team">t</a>`)
	links := detailLinks(&crawler.Antwort{URL: basis + "/stellen", Body: []byte(sb.String())})
	if len(links) != 51 { // alle 50 Stellen und /karriere/team; die Obergrenze gilt erst beim Abrufen
		t.Fatalf("Links = %d, erwartet 51", len(links))
	}
	if links[0] != basis+"/stellen/0" || links[29] != basis+"/stellen/29" {
		t.Errorf("Reihenfolge: %q ... %q", links[0], links[29])
	}

	// Unter karriere/ zählt nur, was unterhalb liegt.
	links = detailLinks(&crawler.Antwort{URL: basis + "/start", Body: []byte(`<a href="/kontakt">k</a><a href="/karriere/">a</a><a href="/karriere/team">t</a>`)})
	if !reflect.DeepEqual(links, []string{basis + "/karriere/team"}) {
		t.Errorf("Links = %q", links)
	}
}

func TestArtUndNeu(t *testing.T) {
	if Neu().Art() != model.ArtFirma {
		t.Error("Art ist nicht firma")
	}
}
