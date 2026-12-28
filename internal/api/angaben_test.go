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
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

type testAngaben struct {
	aufrufe []string
	fehler  error
}

func (d *testAngaben) merken(s string) error {
	d.aufrufe = append(d.aufrufe, s)
	return d.fehler
}
func (d *testAngaben) AngabenLesen() (angaben.Angaben, error) {
	return angaben.Angaben{Version: 2}, d.merken("angaben")
}
func (d *testAngaben) AngabenFoto(int) ([]byte, error) {
	return []byte("\x89PNG"), d.merken("foto")
}
func (d *testAngaben) AngabenSpeichern(_ context.Context, _ int, a angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error) {
	return a, model.SeitenPruefung{ZuLang: []string{}}, d.merken("speichern")
}

// Die eigenen Angaben sind persönlich: der MCP-Server darf sie weder lesen noch ändern.
func TestAngabenNurImDashboard(t *testing.T) {
	d := &testAngaben{}
	u := neueUmgebung(t, func(deps *Deps) { deps.Angaben = d })
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Angaben: d, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	routen := []struct{ m, p, body string }{
		{"GET", "/api/v1/angaben", ""},
		{"GET", "/api/v1/angaben/foto?v=1", ""},
		{"PUT", "/api/v1/angaben/lebenslauf", `{"version":1,"lebenslauf":{}}`},
		{"PUT", "/api/v1/angaben/brief", `{"version":1,"brief":{}}`},
	}
	for _, r := range append(routen, struct{ m, p, body string }{"POST", "/api/v1/angaben/hochladen", ""}) {
		if rec := u.anfrage(r.m, r.p, r.body); rec.Code != http.StatusForbidden {
			t.Errorf("API-Port %s %s: erwartet 403, bekam %d", r.m, r.p, rec.Code)
		}
	}
	if len(d.aufrufe) > 0 {
		t.Fatalf("trotz 403 ausgeführt: %v", d.aufrufe)
	}
	for _, r := range routen {
		rec := httptest.NewRecorder()
		if dashboard.ServeHTTP(rec, httptest.NewRequest(r.m, r.p, strings.NewReader(r.body))); rec.Code != 200 {
			t.Errorf("Dashboard %s %s: %d %s", r.m, r.p, rec.Code, rec.Body)
		}
	}
	d.fehler = angaben.ErrVeraltet
	rec := httptest.NewRecorder()
	if dashboard.ServeHTTP(rec, httptest.NewRequest("PUT", "/api/v1/angaben/brief", strings.NewReader(`{"version":1,"brief":{}}`))); rec.Code != http.StatusConflict {
		t.Errorf("inzwischen geändert: %d", rec.Code)
	}
}

func TestAngabenHochladen(t *testing.T) {
	d := &testAngaben{}
	u := neueUmgebung(t, nil)
	h, err := HandlerOhneAnmeldung(Deps{Store: u.store, Angaben: d, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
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
