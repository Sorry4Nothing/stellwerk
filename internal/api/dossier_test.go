package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// testDossier ist ein DossierDienst mit festen Antworten.
type testDossier struct {
	fehler error
	pfade  map[string]string
}

func (d *testDossier) TextAblegen(context.Context, int64, string) (model.Dossier, error) {
	return model.Dossier{}, d.fehler
}
func (d *testDossier) Erzeugen(context.Context, int64, int) (model.Dossier, error) {
	return model.Dossier{}, d.fehler
}
func (d *testDossier) Bewerbung(_ context.Context, _ int64, version int) (model.BewerbungPDF, error) {
	return model.BewerbungPDF{Version: version, Groesse: 5, Beilagen: []string{}}, d.fehler
}
func (d *testDossier) Datei(_ context.Context, _ int64, _ int, format string) (string, error) {
	if d.fehler != nil {
		return "", d.fehler
	}
	return d.pfade[format], nil
}

func TestDossierFehlerAbbildung(t *testing.T) {
	ts := &testDossier{}
	u := neueUmgebung(t, func(d *Deps) { d.Dossier = ts })
	for _, f := range []struct {
		name     string
		err      error
		status   int
		enthaelt string
		nicht    string
	}{
		{"ungültig", wrap(model.ErrUngueltig, "person.name fehlt"), 422, "Dossier-Text ungültig", "person"},
		{"gescheitert", &model.DossierGescheitert{Grund: "Anschreiben hat 2 Seiten", Ursache: errors.New("exit 1: /srv/daten/1/tmp-5/stelle.json")}, 422, "Dossier gescheitert: Anschreiben hat 2 Seiten", "/srv"},
	} {
		ts.fehler = f.err
		for _, r := range []struct{ methode, pfad, body string }{
			{"PUT", "/api/v1/jobs/1/dossier-text", `{"json":"{}"}`},
			{"POST", "/api/v1/jobs/1/dossier", `{"version":1}`},
		} {
			rec := u.anfrage(r.methode, r.pfad, r.body)
			text := rec.Body.String()
			if rec.Code != f.status || !strings.Contains(text, f.enthaelt) || (f.nicht != "" && strings.Contains(text, f.nicht)) {
				t.Errorf("%s %s: %d %s", f.name, r.pfad, rec.Code, text)
			}
		}
	}
}

// wrap hängt Text an einen Fehler, wie es der Dienst mit fmt.Errorf("%w: ...") tut.
func wrap(err error, text string) error { return &gewickelt{err, text} }

type gewickelt struct {
	err  error
	text string
}

func (g *gewickelt) Error() string { return g.err.Error() + ": " + g.text }
func (g *gewickelt) Unwrap() error { return g.err }

func TestDossierDateiFormate(t *testing.T) {
	ordner := t.TempDir()
	ts := &testDossier{pfade: map[string]string{}}
	erwartet := map[string]struct{ typ, name string }{
		"docx":             {"wordprocessingml", "Dossier_1_v2.docx"},
		"pdf":              {"application/pdf", "Dossier_1_v2.pdf"},
		"anschreiben-docx": {"wordprocessingml", "Dossier_1_v2_anschreiben.docx"},
		"anschreiben-pdf":  {"application/pdf", "Dossier_1_v2_anschreiben.pdf"},
		"lebenslauf-docx":  {"wordprocessingml", "Dossier_1_v2_lebenslauf.docx"},
		"lebenslauf-pdf":   {"application/pdf", "Dossier_1_v2_lebenslauf.pdf"},
		"gesamt-pdf":       {"application/pdf", "Dossier_1_v2_gesamt.pdf"},
	}
	for format := range erwartet {
		pfad := filepath.Join(ordner, strings.ReplaceAll(format, "-", "_")+".datei")
		if err := os.WriteFile(pfad, []byte("inhalt "+format), 0o600); err != nil {
			t.Fatal(err)
		}
		ts.pfade[format] = pfad
	}
	u := neueUmgebung(t, func(d *Deps) { d.Dossier = ts })

	for format, w := range erwartet {
		rec := u.anfrage("GET", "/api/v1/jobs/1/dossier/2/"+format, "")
		if rec.Code != http.StatusOK || rec.Body.String() != "inhalt "+format {
			t.Errorf("%s: %d %q", format, rec.Code, rec.Body.String())
			continue
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), w.typ) {
			t.Errorf("%s: Content-Type %q", format, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), `filename="`+w.name+`"`) {
			t.Errorf("%s: Content-Disposition %q, erwartet %s", format, rec.Header().Get("Content-Disposition"), w.name)
		}
	}
	for _, format := range []string{"zip", "lebenslauf", "gesamt-docx", "ANSCHREIBEN-PDF"} {
		if rec := u.anfrage("GET", "/api/v1/jobs/1/dossier/2/"+format, ""); rec.Code != http.StatusNotFound {
			t.Errorf("Format %q: %d, erwartet 404", format, rec.Code)
		}
	}
	ts.fehler = model.ErrNichtErzeugt
	if rec := u.anfrage("GET", "/api/v1/jobs/1/dossier/2/gesamt-pdf", ""); rec.Code != http.StatusNotFound {
		t.Errorf("nicht erzeugt: %d", rec.Code)
	}
}
