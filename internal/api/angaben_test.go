package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Angaben und Freigabe gehören dem Menschen im Dashboard, auch bevor dahinter etwas umgesetzt ist.
func TestAngabenUndFreigabeNurImDashboard(t *testing.T) {
	u := neueUmgebung(t, nil)
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		m, p string
		api  int
	}{
		{"GET", "angaben", 403}, {"POST", "angaben/hochladen", 403}, {"PUT", "angaben/lebenslauf", 403}, {"PUT", "angaben/brief", 403},
		{"GET", "angaben/foto?v=1", 403}, {"PUT", "jobs/1/anschreiben", 403}, {"POST", "jobs/1/anschreiben/schreiben", 403},
		{"POST", "jobs/1/anschreiben/freigeben", 403}, {"POST", "jobs/1/anschreiben/verwerfen", 403}, {"PUT", "jobs/1/inserat-text", 403},
		{"GET", "anschreiben", 501}, {"GET", "jobs/1/anschreiben", 501}, {"PUT", "jobs/1/anschreiben/teile", 501},
	} {
		if rec := u.anfrage(r.m, "/api/v1/"+r.p, "{}"); rec.Code != r.api {
			t.Errorf("API-Port %s %s: %d statt %d", r.m, r.p, rec.Code, r.api)
		}
		rec := httptest.NewRecorder()
		if dashboard.ServeHTTP(rec, httptest.NewRequest(r.m, "/api/v1/"+r.p, strings.NewReader("{}"))); rec.Code != http.StatusNotImplemented {
			t.Errorf("Dashboard %s %s: %d", r.m, r.p, rec.Code)
		}
	}
	for _, body := range []string{`{"dossiers_ab_match":80}`, `{"floskeln":[]}`, `{"sperrwoerter":[]}`} {
		if rec := u.anfrage("PATCH", "/api/v1/settings", body); rec.Code != http.StatusForbidden {
			t.Errorf("API-Port %s: %d", body, rec.Code)
		}
	}
}
