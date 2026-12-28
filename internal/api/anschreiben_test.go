package api

import (
	"context"
	"io"
	"log/slog"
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
func (d *testAnschreiben) Liste(context.Context) (model.AnschreibenUebersicht, error) {
	return model.AnschreibenUebersicht{}, nil
}
func (d *testAnschreiben) Detail(context.Context, int64) (model.AnschreibenDetail, error) {
	return model.AnschreibenDetail{}, nil
}
func (d *testAnschreiben) Schreiben(context.Context, int64, string) error {
	return d.merken("schreiben")
}
func (d *testAnschreiben) Aendern(context.Context, int64, model.AnschreibenAenderung) error {
	return d.merken("aendern")
}
func (d *testAnschreiben) TeileSetzen(_ context.Context, _ int64, e, f *model.BriefTeil) error {
	if e == nil || f != nil {
		return d.merken("falsche teile")
	}
	return d.merken("teile " + e.Text + e.Beleg)
}
func (d *testAnschreiben) Freigeben(context.Context, int64, string) error {
	return d.merken("freigeben")
}
func (d *testAnschreiben) Verwerfen(context.Context, int64) error { return d.merken("verwerfen") }
func (d *testAnschreiben) InseratText(context.Context, int64, string) error {
	return d.merken("inserat")
}

// Texte und Freigabe gehören dem Menschen im Dashboard. Der MCP-Server darf lesen und Teile vorschlagen.
func TestAnschreibenNurImDashboard(t *testing.T) {
	d := &testAnschreiben{}
	u := neueUmgebung(t, func(deps *Deps) { deps.Anschreiben = d })
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Anschreiben: d, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	routen := []struct{ m, p, body string }{
		{"PUT", "/api/v1/jobs/1/anschreiben", `{"betreff":"B"}`},
		{"POST", "/api/v1/jobs/1/anschreiben/schreiben", `{"teil":""}`},
		{"POST", "/api/v1/jobs/1/anschreiben/freigeben", `{"pruefsumme":"x"}`},
		{"POST", "/api/v1/jobs/1/anschreiben/verwerfen", `{}`},
		{"PUT", "/api/v1/jobs/1/inserat-text", `{"text":"T"}`},
		{"PATCH", "/api/v1/settings", `{"dossiers_ab_match":80}`},
		{"PATCH", "/api/v1/settings", `{"sperrwoerter":[]}`},
	}
	for _, r := range routen {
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
