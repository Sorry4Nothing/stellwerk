package firmen

import (
	"bytes"
	"context"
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

func lesen(t *testing.T, datei, adresse string) []model.NeueStelle {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", datei))
	if err != nil {
		t.Fatal(err)
	}
	return testLeser().Lesen(&crawler.Antwort{URL: adresse, Status: 200, ContentType: "text/html", Body: body}, model.Quelle{ID: 5, Name: "Beispiel AG"})
}

func testLeser() Seitenleser {
	return StandardLeser{Jetzt: func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }}
}

func TestHTMLListe(t *testing.T) {
	stellen := lesen(t, "liste-ohne-jsonld.html", basis+"/stellen")
	want := []string{"Applikationsentwickler/in (m/w/d) 80-100%", "ICT Supporter", "Systemtechniker"}
	if got := titel(stellen); !reflect.DeepEqual(got, want) {
		t.Fatalf("Titel = %q, erwartet %q", got, want)
	}
	wantURL := []string{basis + "/stellen/applikationsentwickler", basis + "/stellen/support?ref=a&b=1", basis + "/stellen/systemtechniker"}
	for i, s := range stellen {
		if s.URL != wantURL[i] {
			t.Errorf("URL %d = %q, erwartet %q", i, s.URL, wantURL[i])
		}
		// Aus einer Liste kommt nur, was im Linktext steht; sonst bleibt alles leer.
		if s.Firma != "Beispiel AG" || s.QuelleID != 5 || s.Ort != "" || s.Text != "" || s.Kontakt != "" || s.IstVermittler {
			t.Errorf("Eintrag %d hat mehr, als im Linktext stand: %+v", i, s)
		}
	}
	if stellen[0].PensumMin != 80 || stellen[0].PensumMax != 100 || stellen[1].PensumMin != 0 {
		t.Errorf("Pensum: %+v / %+v", stellen[0], stellen[1])
	}
}

func TestHTMLInserat(t *testing.T) {
	stellen := lesen(t, "inserat-ohne-jsonld.html", basis+"/stellen/applikationsentwickler")
	if len(stellen) != 1 {
		t.Fatalf("Stellen = %d, erwartet 1: %+v", len(stellen), stellen)
	}
	s := stellen[0]
	if s.Titel != "Applikationsentwickler/in (m/w/d) 80-100%" || s.URL != basis+"/stellen/applikationsentwickler" ||
		s.Firma != "Beispiel AG" || s.Ort != "Musterstadt" || s.Kontakt != "personal@beispiel.example" ||
		s.PensumMin != 80 || s.PensumMax != 100 {
		t.Errorf("Stelle: %+v", s)
	}
	if !strings.Contains(s.Text, "Webanwendungen entwickeln") || strings.Contains(s.Text, "Impressum") {
		t.Errorf("Text: %q", s.Text)
	}
}

func TestHTMLInseratOhneAngaben(t *testing.T) {
	stellen := lesen(t, "inserat-ohne-angaben.html", basis+"/stellen/buchhaltung")
	if len(stellen) != 1 {
		t.Fatalf("Stellen = %d: %+v", len(stellen), stellen)
	}
	// «100%» und zwei Ortsnamen stehen im Text, aber nicht als Angabe zur Stelle.
	if s := stellen[0]; s.Ort != "" || s.PensumMin != 0 || s.PensumMax != 0 || s.Kontakt != "" {
		t.Errorf("geraten: %+v", s)
	}
}

func TestHTMLKeineStelle(t *testing.T) {
	for _, datei := range []string{"nur-navigation.html", "keine-stellen.html", "mehrdeutig.html"} {
		if s := lesen(t, datei, basis+"/stellen"); len(s) != 0 {
			t.Errorf("%s: %q, erwartet keine Stelle", datei, titel(s))
		}
	}
	// Ein Inserat mit nur einem Abschnitt reicht nicht.
	body := `<html><body><h1>Sachbearbeiter</h1><h2>Aufgaben</h2><p>Etwas.</p></body></html>`
	if s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/x", Body: []byte(body)}, model.Quelle{}); len(s) != 0 {
		t.Errorf("ein Abschnitt: %+v", s)
	}
	// Leere und kaputte Seiten.
	for _, body := range []string{"", "<", "<<<>>>&&&", strings.Repeat("<div>", 5000)} {
		if s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/x", Body: []byte(body)}, model.Quelle{}); len(s) != 0 {
			t.Errorf("%q: %+v", body, s)
		}
	}
}

func TestHTMLZeichensatz(t *testing.T) {
	body := "<html><body><h1>G\xe4rtner/in (m/w/d)</h1><h2>Aufgaben</h2><p>x</p><h2>Profil</h2><p>y</p></body></html>"
	s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/g", ContentType: "text/html; charset=iso-8859-1", Body: []byte(body)}, model.Quelle{})
	if len(s) != 1 || s[0].Titel != "Gärtner/in (m/w/d)" {
		t.Errorf("Stellen: %+v", s)
	}
}

func TestAbgelaufenesJSONLDWirdNichtAlsHTMLGelesen(t *testing.T) {
	// abgelaufen.html kennzeichnet Stellen; nur eine ist noch gültig. Der Rest
	// der Seite darf nicht als HTML-Stelle zurückkommen.
	s := lesen(t, "abgelaufen.html", basis+"/x")
	if got := titel(s); !reflect.DeepEqual(got, []string{"Heute noch gültig"}) {
		t.Errorf("Titel = %q", got)
	}
	body := `<html><head><script type="application/ld+json">{"@type":"JobPosting","title":"Alt","validThrough":"2020-01-01"}</script></head>
<body><h1>Alt</h1><h2>Aufgaben</h2><h2>Profil</h2></body></html>`
	if s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/y", Body: []byte(body)}, model.Quelle{}); len(s) != 0 {
		t.Errorf("abgelaufen, aber gelesen: %+v", s)
	}
}

// pdfBauen erzeugt ein minimales, gültiges PDF mit einer Seite. Jede Zeile
// steht in einem eigenen Textblock. Ohne Klammern und Backslash im Text.
func pdfBauen(zeilen ...string) []byte {
	var inhalt strings.Builder
	for i, z := range zeilen {
		fmt.Fprintf(&inhalt, "BT /F1 12 Tf 72 %d Td (%s) Tj ET\n", 780-i*20, z)
	}
	objekte := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", inhalt.Len(), inhalt.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objekte {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objekte)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objekte)+1, xref)
	return b.Bytes()
}

func TestPDFInserat(t *testing.T) {
	pdf := pdfBauen("Fachperson Betriebsinformatik (m/w/d) 60-80%", "Arbeitsort: Musterstadt", "Ihre Aufgaben",
		"Betrieb der Server", "Ihr Profil", "Abgeschlossene Ausbildung", "Kontakt: jobs@beispiel.example")
	// Erkennung nach %PDF- am Anfang und nach Content-Type, auch bei falscher Endung.
	for _, ct := range []string{"", "application/pdf", "Application/PDF; charset=binary"} {
		s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/stellen/inserat", ContentType: ct, Body: pdf}, model.Quelle{ID: 9, Name: "Beispiel AG"})
		if len(s) != 1 {
			t.Fatalf("%q: Stellen = %d", ct, len(s))
		}
		x := s[0]
		if x.Titel != "Fachperson Betriebsinformatik (m/w/d) 60-80%" || x.URL != basis+"/stellen/inserat" || x.Firma != "Beispiel AG" ||
			x.Ort != "Musterstadt" || x.Kontakt != "jobs@beispiel.example" || x.PensumMin != 60 || x.PensumMax != 80 || x.QuelleID != 9 {
			t.Errorf("%q: Stelle: %+v", ct, x)
		}
	}
}

func TestPDFKeineStelle(t *testing.T) {
	// Kein Inserat: Geschäftsbericht ohne die Abschnitte eines Inserats.
	pdf := pdfBauen("Jahresbericht 2025", "Der Umsatz stieg.", "Wir danken allen.")
	// Nur ein Abschnitt reicht nicht.
	pdf2 := pdfBauen("Sachbearbeiter", "Aufgaben", "Buchen")
	for _, p := range [][]byte{pdf, pdf2, pdfBauen()} {
		if s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/x.pdf", Body: p}, model.Quelle{}); len(s) != 0 {
			t.Errorf("Stellen: %+v", s)
		}
	}
}

func TestPDFDefektStuerztNieAb(t *testing.T) {
	gut := pdfBauen("Sachbearbeiter (m/w/d)", "Aufgaben", "Buchen", "Profil", "Zahlen")
	if len(testLeser().Lesen(&crawler.Antwort{URL: basis + "/ok.pdf", Body: gut}, model.Quelle{})) != 1 {
		t.Fatal("Ausgangs-PDF wird nicht gelesen")
	}
	// Abgeschnitten an vielen Stellen: nie ein Absturz, nie eine Stelle aus Resten.
	for i := 0; i < len(gut)-1; i += 7 {
		testLeser().Lesen(&crawler.Antwort{URL: basis + "/x.pdf", Body: gut[:i]}, model.Quelle{})
	}
	faelle := map[string][]byte{
		"leer":            nil,
		"nur Kopf":        []byte("%PDF-1.4\n"),
		"Müll":            []byte("%PDF-1.7\n\x00\x01\xff\xfe garbage \x00"),
		"abgeschnitten":   gut[:len(gut)/2],
		"ohne xref":       bytes.Replace(gut, []byte("xref"), []byte("xxxx"), -1),
		"Offsets kaputt":  bytes.Replace(gut, []byte("0000000"), []byte("9999999"), -1),
		"Inhalt zerstört": bytes.Replace(gut, []byte("BT /F1"), []byte("BT /F9 ((("), -1),
		"HTML als PDF":    []byte("<html><body>kein PDF</body></html>"),
	}
	for name, body := range faelle {
		for _, ct := range []string{"application/pdf", ""} {
			s := testLeser().Lesen(&crawler.Antwort{URL: basis + "/x.pdf", ContentType: ct, Body: body}, model.Quelle{})
			if name != "Offsets kaputt" && name != "ohne xref" && len(s) != 0 {
				t.Errorf("%s: Stellen: %+v", name, s)
			}
		}
	}
}

func TestHatStellenOhneJSONLD(t *testing.T) {
	pdf := pdfBauen("Sachbearbeiter (m/w/d)", "Aufgaben", "Buchen", "Profil", "Zahlen")
	tests := []struct {
		name string
		a    *attrappe
		url  string
		want bool
	}{
		{"Liste", &attrappe{seiten: map[string]string{basis + "/stellen": "liste-ohne-jsonld.html"}}, basis + "/stellen", true},
		{"Inserat", &attrappe{seiten: map[string]string{basis + "/j": "inserat-ohne-jsonld.html"}}, basis + "/j", true},
		{"PDF", &attrappe{antworten: map[string]*crawler.Antwort{basis + "/i.pdf": {URL: basis + "/i.pdf", Status: 200, ContentType: "application/pdf", Body: pdf}}}, basis + "/i.pdf", true},
		{"Navigation und Fusszeile", &attrappe{seiten: map[string]string{basis + "/": "nur-navigation.html"}}, basis + "/", false},
		{"keine offenen Stellen", &attrappe{seiten: map[string]string{basis + "/k": "keine-stellen.html"}}, basis + "/k", false},
	}
	for _, tt := range tests {
		got, err := HatStellen(context.Background(), tt.a, tt.url)
		if err != nil || got != tt.want {
			t.Errorf("%s: %v, %v; erwartet %v", tt.name, got, err, tt.want)
		}
	}
}

func TestSuchenOhneJSONLDLiestDetailseiten(t *testing.T) {
	a := &attrappe{seiten: map[string]string{
		basis + "/stellen":                        "liste-ohne-jsonld.html",
		basis + "/stellen/applikationsentwickler": "inserat-ohne-jsonld.html",
		basis + "/stellen/systemtechniker":        "nur-navigation.html", // gibt nichts her: Eintrag bleibt
	}}
	stellen, err := testAdapter().suchen(context.Background(), a, model.Quelle{ID: 2, Name: "Beispiel AG", Adresse: basis + "/stellen"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := titel(stellen), []string{"Applikationsentwickler/in (m/w/d) 80-100%", "ICT Supporter", "Systemtechniker"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Titel = %q, erwartet %q", got, want)
	}
	if stellen[0].Ort != "Musterstadt" || stellen[0].Text == "" || stellen[0].URL != basis+"/stellen/applikationsentwickler" {
		t.Errorf("Detailseite nicht übernommen: %+v", stellen[0])
	}
	if stellen[1].Ort != "" || stellen[1].Text != "" { // 404: bleibt, wie es auf der Liste stand
		t.Errorf("Eintrag verändert: %+v", stellen[1])
	}
	// Fremde Hosts und Links aus Menü, Kopf und Fuss werden nicht abgerufen.
	for _, u := range a.abgerufen {
		if !strings.HasPrefix(u, basis+"/stellen") {
			t.Errorf("unerwarteter Abruf: %s", u)
		}
	}
}

func TestSuchenPDFAlsDetailseite(t *testing.T) {
	pdf := pdfBauen("Sachbearbeiter (m/w/d)", "Aufgaben", "Buchen", "Profil", "Zahlen")
	liste := `<html><body><main><ul><li><a href="/stellen/buchhaltung.pdf">Sachbearbeiter (m/w/d)</a></li></ul></main></body></html>`
	a := &attrappe{antworten: map[string]*crawler.Antwort{
		basis + "/stellen":                 {URL: basis + "/stellen", Status: 200, Body: []byte(liste)},
		basis + "/stellen/buchhaltung.pdf": {URL: basis + "/stellen/buchhaltung.pdf", Status: 200, ContentType: "application/pdf", Body: pdf},
	}}
	stellen, err := testAdapter().suchen(context.Background(), a, model.Quelle{ID: 2, Name: "Beispiel AG", Adresse: basis + "/stellen"})
	if err != nil || len(stellen) != 1 || stellen[0].Text == "" || stellen[0].URL != basis+"/stellen/buchhaltung.pdf" {
		t.Errorf("Stellen: %+v, %v", stellen, err)
	}
}
