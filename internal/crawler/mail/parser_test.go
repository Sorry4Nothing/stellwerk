package mail

import (
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func eml(t *testing.T, datei string) Mail {
	t.Helper()
	roh, err := os.ReadFile(filepath.Join("testdata", datei))
	if err != nil {
		t.Fatal(err)
	}
	m, err := neu(config.Mail{}, nil, Optionen{}).lesenMail(roh)
	if err != nil {
		t.Fatalf("%s: %v", datei, err)
	}
	return m
}

func TestLesenMailDekodiert(t *testing.T) {
	m := eml(t, "alert_qp.eml")
	if m.Absender != "alerts@example.com" || m.MessageID != "alert-qp-1@example.com" {
		t.Errorf("Kopfzeilen: %+v", m)
	}
	if m.Text == "" || m.HTML == "" {
		t.Errorf("beide Teile müssen da sein: text=%d html=%d", len(m.Text), len(m.HTML))
	}
	// Zeichensatz ISO-8859-1 und Quoted-Printable sind aufgelöst.
	if want := "Systemtechniker Büro"; !strings.Contains(m.HTML, want) || !strings.Contains(m.Text, want) {
		t.Errorf("Umlaut nicht dekodiert: %q", m.HTML)
	}
	b := eml(t, "alert_base64.eml")
	if b.Absender != "alerts@example.com" || !strings.Contains(b.HTML, "Zürich") {
		t.Errorf("Base64/UTF-8: %+v", b)
	}
}

func TestLinkParser(t *testing.T) {
	stellen := (LinkParser{}).Lesen(eml(t, "alert_qp.eml"))
	if len(stellen) != 2 {
		t.Fatalf("erwartet 2 Stellen (ohne «Alle Jobs» und «Alert verwalten»), bekam %+v", stellen)
	}
	if stellen[1].Titel != "Applikationsentwickler Java" || stellen[1].PensumMin != 100 || stellen[1].PensumMax != 100 {
		t.Errorf("zweite Stelle: %+v", stellen[1])
	}
	for _, s := range stellen {
		if s.Firma != "" || s.Ort != "" {
			t.Errorf("Firma und Ort dürfen nicht geraten werden: %+v", s)
		}
	}
	if got := (LinkParser{}).Lesen(eml(t, "nur_text.eml")); got != nil {
		t.Errorf("ohne HTML keine Stellen: %+v", got)
	}
	// Der Link mit javascript: wird verworfen, der gute bleibt.
	if got := (LinkParser{}).Lesen(eml(t, "alert_base64.eml")); len(got) != 1 || got[0].PensumMin != 0 {
		t.Errorf("Base64-Mail: %+v", got)
	}
}

func TestLinkParserEdgeFaelle(t *testing.T) {
	lesen := func(html string) int { return len((LinkParser{}).Lesen(Mail{HTML: html})) }
	if n := lesen(`<a href="https://jobs.example.com/job/1">A</a><a href="https://jobs.example.com/job/1?utm_x=1">Zwei Mal</a><a href="https://jobs.example.com/job/1">Beispiel Job</a>`); n != 1 {
		t.Errorf("gleicher Link (auch mit anderem Tracking) zählt einmal, kurzer Titel nicht: %d", n)
	}
	if n := lesen(`<a href="https://jobs.example.com/job/">Ohne Kennung</a><a href="ftp://jobs.example.com/job/1">ftp Stelle</a><a href="/job/1">relativ Stelle</a>`); n != 0 {
		t.Errorf("unbrauchbare Links: %d", n)
	}
	// Zwei Prozentangaben im Block: nicht eindeutig, also kein Pensum.
	s := (LinkParser{}).Lesen(Mail{HTML: `<table><tr><td><a href="https://jobs.example.com/job/7">Sachbearbeiter Support</a> 60 % oder 80 %</td></tr></table>`})
	if len(s) != 1 || s[0].PensumMin != 0 {
		t.Errorf("mehrdeutiges Pensum: %+v", s)
	}
	// Eine einzige Stelle im ganzen Mail: der Text ausserhalb von body-Kindern zählt nicht als Block.
	s = (LinkParser{}).Lesen(Mail{HTML: `<html><body><a href="https://jobs.example.com/job/8">Sachbearbeiter Support</a> Rabatt 100 %</body></html>`})
	if len(s) != 1 || s[0].PensumMin != 0 {
		t.Errorf("Pensum aus dem ganzen Text: %+v", s)
	}
}
