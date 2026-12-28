package vorlage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
)

const testToken = "testtesttesttest"

// testPDF baut ein lesbares PDF mit n leeren Seiten.
func testPDF(n int) []byte {
	var b bytes.Buffer
	var stellen []int
	objekt := func(s string) {
		stellen = append(stellen, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(stellen), s)
	}
	b.WriteString("%PDF-1.4\n")
	objekt("<</Type/Catalog/Pages 2 0 R>>")
	objekt(fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", n, strings.Repeat("3 0 R ", n)))
	objekt("<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(stellen)+1)
	for _, s := range stellen {
		fmt.Fprintf(&b, "%010d 00000 n \n", s)
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(stellen)+1, xref)
	return b.Bytes()
}

func pdfAntwort(n int) string {
	return `{"pdf":"` + base64.StdEncoding.EncodeToString(testPDF(n)) + `"}`
}

// art erkennt das Dokument am HTML.
func art(html string) string {
	switch {
	case strings.Contains(html, "seite s0") && strings.Contains(html, "seite s1"):
		return "bewerbung"
	case strings.Contains(html, "seite s0"):
		return "anschreiben"
	case strings.Contains(html, "seite s1"):
		return "lebenslauf"
	}
	return "einspaltig"
}

func richtig() map[string]string {
	return map[string]string{"anschreiben": pdfAntwort(1), "lebenslauf": pdfAntwort(2), "bewerbung": pdfAntwort(3), "einspaltig": pdfAntwort(1)}
}

// attrappe antwortet je Dokument mit dem Text aus antworten und merkt sich die Reihenfolge.
func attrappe(t *testing.T, antworten map[string]string) (*Drucker, *[]string) {
	t.Helper()
	var gedruckt []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a struct{ HTML string }
		if json.NewDecoder(r.Body).Decode(&a) != nil || r.Method != "POST" || r.URL.Path != "/pdf" || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Error("falsche Anfrage")
		}
		gedruckt = append(gedruckt, art(a.HTML))
		fmt.Fprint(w, antworten[art(a.HTML)])
	}))
	t.Cleanup(s.Close)
	return NeuerDrucker(config.Browser{URL: s.URL + "/", Token: testToken}), &gedruckt
}

func TestErzeugen(t *testing.T) {
	if NeuerDrucker(config.Browser{}) != nil {
		t.Error("ohne Adresse gibt es keinen Drucker")
	}
	l, brief, foto := beispiel(t)
	d, gedruckt := attrappe(t, richtig())
	out, err := d.Erzeugen(t.Context(), l, brief, foto)
	if err != nil {
		t.Fatal(err)
	}
	if seitenZahl(out.Anschreiben) != 1 || seitenZahl(out.Lebenslauf) != 2 || seitenZahl(out.Bewerbung) != 3 || seitenZahl(out.Einspaltig) != 1 {
		t.Error("PDF vertauscht")
	}
	if len(*gedruckt) != 4 {
		t.Error("je Dokument eine Anfrage:", *gedruckt)
	}
	out, err = d.Erzeugen(t.Context(), l, nil, foto)
	if err != nil || out.Anschreiben != nil || out.Bewerbung != nil || out.Lebenslauf == nil || out.Einspaltig == nil {
		t.Error("ohne Brief nur der Lebenslauf", err)
	}
}

func TestZuLang(t *testing.T) {
	l, brief, foto := beispiel(t)
	a := richtig()
	a["anschreiben"] = `{"zu_lang":[{"seite":1,"teil":"brief"}]}`
	a["lebenslauf"] = `{"zu_lang":[{"seite":1,"teil":"rand"},{"seite":2,"teil":"haupt"}]}`
	d, gedruckt := attrappe(t, a)
	out, err := d.Erzeugen(t.Context(), l, brief, foto)
	var lang *ZuLang
	soll := []string{"Anschreiben: Der Brief ist zu lang", "Lebenslauf, Seite 1: Die Randspalte ist zu lang", "Lebenslauf, Seite 2: Der Hauptteil ist zu lang"}
	if !errors.As(err, &lang) || !slices.Equal(lang.Saetze, soll) {
		t.Errorf("Sätze: %v", err)
	}
	if out.Einspaltig != nil || slices.Contains(*gedruckt, "bewerbung") {
		t.Error("bei zu langem Text gibt es keine Dateien")
	}
	// In der Bewerbung zählt der Dienst das Anschreiben als Seite 1.
	a = richtig()
	a["bewerbung"] = `{"zu_lang":[{"seite":3,"teil":"rand"}]}`
	d, _ = attrappe(t, a)
	if _, err = d.Erzeugen(t.Context(), l, brief, foto); !errors.As(err, &lang) || lang.Saetze[0] != "Lebenslauf, Seite 2: Die Randspalte ist zu lang" {
		t.Errorf("Seite in der Bewerbung: %v", err)
	}
}

func TestUnbrauchbareAntwort(t *testing.T) {
	l, brief, foto := beispiel(t)
	for name, antwort := range map[string]string{
		"leer": "", "kein JSON": "<html>", "kein PDF": `{"pdf":"QUJD"}`, "nichts": `{}`, "falsche Seitenzahl": pdfAntwort(1),
		"kaputtes PDF": `{"pdf":"` + base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 kaputt")) + `"}`,
	} {
		a := richtig()
		a["lebenslauf"] = antwort
		d, _ := attrappe(t, a)
		out, err := d.Erzeugen(t.Context(), l, brief, foto)
		if err == nil || out.Anschreiben != nil {
			t.Errorf("%s: kein Fehler", name)
		}
	}
}

func TestDienstLehntAb(t *testing.T) {
	l, brief, foto := beispiel(t)
	for status, weg := range map[int]bool{401: true, 404: true, 409: true, 504: true, 302: false, 400: false, 413: false, 422: false, 500: false} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/pdf" {
				t.Error("Umleitung verfolgt")
			}
			_, _ = io.Copy(io.Discard, r.Body) // wie der Dienst: sonst bricht die Verbindung vor der Antwort ab
			w.Header().Set("Location", "/anderswo")
			w.WriteHeader(status)
			fmt.Fprint(w, `{"fehler":"INTERN"}`)
		}))
		_, err := NeuerDrucker(config.Browser{URL: s.URL, Token: testToken}).Erzeugen(t.Context(), l, brief, foto)
		s.Close()
		var ne *NichtErreichbar
		if err == nil || errors.As(err, &ne) != weg || strings.Contains(err.Error(), "INTERN") {
			t.Errorf("Status %d: %v", status, err)
		}
	}
}

func TestDienstWegOderLangsam(t *testing.T) {
	l, brief, foto := beispiel(t)
	fertig := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-fertig }))
	d := NeuerDrucker(config.Browser{URL: s.URL, Token: testToken})
	var ne *NichtErreichbar

	ctx, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if _, err := d.Erzeugen(ctx, l, brief, foto); !errors.As(err, &ne) || !strings.Contains(ne.Grund, "zu lange") {
		t.Errorf("Zeitlimit: %v", err)
	}
	ctx, abbrechen := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, abbrechen)
	if _, err := d.Erzeugen(ctx, l, brief, foto); !errors.Is(err, context.Canceled) {
		t.Errorf("Abbruch: %v", err)
	}
	close(fertig)
	s.Close()
	if _, err := d.Erzeugen(t.Context(), l, brief, foto); !errors.As(err, &ne) || strings.Contains(ne.Grund, "127.0.0.1") {
		t.Errorf("Dienst weg: %v", err)
	}
}

func TestZuGrossesFoto(t *testing.T) {
	l, brief, foto := beispiel(t)
	d, gedruckt := attrappe(t, richtig())
	if _, err := d.Erzeugen(t.Context(), l, brief, append(foto, make([]byte, maxAnfrage)...)); err == nil || len(*gedruckt) != 0 {
		t.Error("zu grosses Dokument geht nicht an den Dienst", err)
	}
}
