package api

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/entwurf"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

type testAnschreiben struct {
	aufrufe []string
	fehler  error
}

func (d *testAnschreiben) merken(s string) error {
	d.aufrufe = append(d.aufrufe, s)
	return d.fehler
}
func (d *testAnschreiben) AngabenLesen() (angaben.Angaben, error) {
	return angaben.Angaben{Version: 2}, d.merken("angaben")
}
func (d *testAnschreiben) AngabenFoto(int) ([]byte, error) { return []byte("\x89PNG"), d.merken("foto") }
func (d *testAnschreiben) AngabenSpeichern(_ context.Context, _ int, a angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error) {
	return a, model.SeitenPruefung{ZuLang: []string{}}, d.merken("speichern")
}
func (d *testAnschreiben) Liste(context.Context) (model.AnschreibenUebersicht, error) {
	return model.AnschreibenUebersicht{}, nil
}
func (d *testAnschreiben) Detail(context.Context, int64) (model.AnschreibenDetail, error) {
	return model.AnschreibenDetail{}, nil
}
func (d *testAnschreiben) Schreiben(context.Context, int64, string) error { return d.merken("schreiben") }
func (d *testAnschreiben) Aendern(context.Context, int64, model.AnschreibenAenderung) error {
	return d.merken("aendern")
}
func (d *testAnschreiben) TeileSetzen(_ context.Context, _ int64, e, f *model.BriefTeil) error {
	if e == nil || f != nil {
		return d.merken("falsche teile")
	}
	return d.merken("teile " + e.Text + e.Beleg)
}
func (d *testAnschreiben) Freigeben(context.Context, int64, string) error { return d.merken("freigeben") }
func (d *testAnschreiben) Verwerfen(context.Context, int64) error         { return d.merken("verwerfen") }
func (d *testAnschreiben) InseratText(context.Context, int64, string) error {
	return d.merken("inserat")
}

// Angaben, Texte und Freigabe gehören dem Menschen im Dashboard. Der MCP-Server darf lesen und Teile vorschlagen.
func TestAnschreibenNurImDashboard(t *testing.T) {
	d := &testAnschreiben{}
	u := neueUmgebung(t, func(deps *Deps) { deps.Anschreiben = d })
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Anschreiben: d, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	routen := []struct{ m, p, body string }{
		{"GET", "/api/v1/angaben", ""},
		{"GET", "/api/v1/angaben/foto?v=1", ""},
		{"PUT", "/api/v1/angaben/lebenslauf", `{"version":1,"lebenslauf":{}}`},
		{"PUT", "/api/v1/angaben/brief", `{"version":1,"brief":{}}`},
		{"PUT", "/api/v1/jobs/1/anschreiben", `{"betreff":"B"}`},
		{"POST", "/api/v1/jobs/1/anschreiben/schreiben", `{"teil":""}`},
		{"POST", "/api/v1/jobs/1/anschreiben/freigeben", `{"pruefsumme":"x"}`},
		{"POST", "/api/v1/jobs/1/anschreiben/verwerfen", `{}`},
		{"PUT", "/api/v1/jobs/1/inserat-text", `{"text":"T"}`},
		{"PATCH", "/api/v1/settings", `{"dossiers_ab_match":80}`},
		{"PATCH", "/api/v1/settings", `{"sperrwoerter":[]}`},
	}
	for _, r := range append(routen, struct{ m, p, body string }{"POST", "/api/v1/angaben/hochladen", ""}) {
		if rec := u.anfrage(r.m, r.p, r.body); rec.Code != http.StatusForbidden {
			t.Errorf("API-Port %s %s: erwartet 403, bekam %d", r.m, r.p, rec.Code)
		}
	}
	if len(d.aufrufe) > 0 {
		t.Fatalf("trotz 403 ausgeführt: %v", d.aufrufe)
	}
	for _, p := range []string{"/api/v1/anschreiben", "/api/v1/jobs/1/anschreiben"} {
		if rec := u.anfrage("GET", p, ""); rec.Code != 200 {
			t.Errorf("lesen über den API-Port: %s %d", p, rec.Code)
		}
	}
	if rec := u.anfrage("PUT", "/api/v1/jobs/1/anschreiben/teile", `{"einstieg":{"text":"a","beleg":"b"}}`); rec.Code != 200 || d.aufrufe[0] != "teile ab" {
		t.Errorf("Teile über den API-Port: %d %v", rec.Code, d.aufrufe)
	}
	for _, r := range routen {
		req := httptest.NewRequest(r.m, r.p, strings.NewReader(r.body))
		rec := httptest.NewRecorder()
		dashboard.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("Dashboard %s %s: %d %s", r.m, r.p, rec.Code, rec.Body)
		}
		// Eine fremde Webseite im selben Browser darf nichts auslösen.
		req = httptest.NewRequest(r.m, r.p, strings.NewReader(r.body))
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec = httptest.NewRecorder()
		if dashboard.ServeHTTP(rec, req); r.m != "GET" && !strings.HasSuffix(r.p, "settings") && rec.Code != http.StatusForbidden {
			t.Errorf("fremde Herkunft %s %s: %d", r.m, r.p, rec.Code)
		}
	}
}

func TestAnschreibenFehlerAlsStatus(t *testing.T) {
	d := &testAnschreiben{}
	u := neueUmgebung(t, func(deps *Deps) { deps.Anschreiben = d })
	for _, f := range []struct {
		err    error
		status int
	}{
		{&entwurf.Abgelehnt{Grund: "G"}, 422}, {&entwurf.Abgelehnt{Grund: "G", Konflikt: true}, 409}, {angaben.ErrVeraltet, 409}, {io.ErrUnexpectedEOF, 500},
	} {
		d.fehler = f.err
		if rec := u.anfrage("PUT", "/api/v1/jobs/1/anschreiben/teile", `{"einstieg":{"text":"a","beleg":"b"}}`); rec.Code != f.status {
			t.Errorf("%v: %d statt %d", f.err, rec.Code, f.status)
		}
	}
}

func TestAngabenHochladen(t *testing.T) {
	d := &testAnschreiben{}
	u := neueUmgebung(t, nil)
	h, err := HandlerOhneAnmeldung(Deps{Store: u.store, Anschreiben: d, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	hochladen := func(name string, inhalt []byte) *httptest.ResponseRecorder {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		w, _ := m.CreateFormFile("datei", name)
		_, _ = w.Write(inhalt)
		m.Close()
		r := httptest.NewRequest("POST", "/api/v1/angaben/hochladen", &b)
		r.Header.Set("Content-Type", m.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, f := range []struct {
		name   string
		inhalt []byte
		status int
	}{
		{"fremd.txt", []byte("x"), 422}, {"angaben.zip", []byte("PK\x03\x04kaputt"), 422}, {"brief.json", []byte("{"), 422}, {"foto.png", make([]byte, maxAngaben), 413},
	} {
		if rec := hochladen(f.name, f.inhalt); rec.Code != f.status {
			t.Errorf("%s: %d statt %d, %s", f.name, rec.Code, f.status, rec.Body)
		}
	}
	if len(d.aufrufe) > 0 {
		t.Errorf("trotz Fehler gespeichert: %v", d.aufrufe)
	}
}
