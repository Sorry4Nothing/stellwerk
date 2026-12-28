package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

type testAblage struct{ weg bool }

func (testAblage) Stand(context.Context) (model.AblageStand, error) {
	return model.AblageStand{Eingerichtet: true, Erreichbar: true, Offen: 2}, nil
}
func (a testAblage) Beilagen() ([]model.Beilage, error) {
	if a.weg {
		return nil, ablage.ErrNichtErreichbar
	}
	return []model.Beilage{{Name: "Zeugnis.pdf", Typ: "pdf", Groesse: 9}}, nil
}
func (a testAblage) BeilagenPruefen(namen []string) (string, error) {
	if a.weg {
		return "", ablage.ErrNichtErreichbar
	}
	if namen[0] != "Zeugnis.pdf" {
		return "Eine gewählte Beilage liegt nicht in der Ablage", nil
	}
	return "", nil
}
func (testAblage) Wahl(context.Context, int64) (model.BeilagenWahl, error) {
	return model.BeilagenWahl{Namen: []string{}, Herkunft: model.BeilagenKeine}, nil
}

// Wählen und Zusammenfügen darf nur das Dashboard: auf dem API-Port kommt trotz gültigem Token 403.
func TestBewerbungNurImDashboard(t *testing.T) {
	deps := func(d *Deps) { d.Ablage, d.Dossier = testAblage{}, &testDossier{} }
	u := neueUmgebung(t, deps)
	q, err := u.store.QuelleAnlegen(context.Background(), "Q", model.ArtPortal, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := u.store.StelleSpeichern(context.Background(), model.NeueStelle{QuelleID: q.ID, Titel: "Entwickler", Firma: "Muster AG", URL: "https://muster.example/1"}); err != nil {
		t.Fatal(err)
	}
	d := Deps{Store: u.store, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	deps(&d)
	dashboard, err := HandlerOhneAnmeldung(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct{ m, p, body string }{
		{"PUT", "/api/v1/jobs/1/beilagen", `{"namen":["Zeugnis.pdf"]}`},
		{"POST", "/api/v1/jobs/1/bewerbung", `{"version":1}`},
		{"PATCH", "/api/v1/settings", `{"beilagen_standard":["Zeugnis.pdf"]}`},
	} {
		if rec := u.anfrage(f.m, f.p, f.body); rec.Code != http.StatusForbidden {
			t.Errorf("API-Port %s %s: erwartet 403, bekam %d", f.m, f.p, rec.Code)
		}
		for herkunft, erwartet := range map[string]int{"": 200, "same-origin": 200, "cross-site": 403} {
			if f.m == "PATCH" && herkunft == "cross-site" {
				continue // PATCH mit JSON löst eine fremde Seite nicht ohne Vorabfrage aus; ohne CORS-Freigabe scheitert sie
			}
			r := httptest.NewRequest(f.m, f.p, strings.NewReader(f.body))
			if herkunft != "" {
				r.Header.Set("Sec-Fetch-Site", herkunft)
			}
			rec := httptest.NewRecorder()
			dashboard.ServeHTTP(rec, r)
			if rec.Code != erwartet {
				t.Errorf("Dashboard %s %s (%q): erwartet %d, bekam %d %s", f.m, f.p, herkunft, erwartet, rec.Code, rec.Body)
			}
		}
	}
	if rec := u.anfrage("GET", "/api/v1/jobs/1/dossier/1/bewerbung-pdf", ""); rec.Code != http.StatusForbidden {
		t.Errorf("bewerbung-pdf auf dem API-Port: %d", rec.Code)
	}
	// Lesen darf der MCP-Server.
	if rec := u.anfrage("GET", "/api/v1/ablage", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Zeugnis.pdf") {
		t.Errorf("Ablage lesen: %d %s", rec.Code, rec.Body)
	}
}

func TestAblageFehlerfaelle(t *testing.T) {
	setzen := func(d Deps, body string) *httptest.ResponseRecorder {
		u := neueUmgebung(t, nil)
		d.Store, d.Log = u.store, slog.New(slog.NewTextHandler(io.Discard, nil))
		h, err := HandlerOhneAnmeldung(d)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("PUT", "/api/v1/jobs/1/beilagen", strings.NewReader(body)))
		return rec
	}
	for name, f := range map[string]struct {
		d    Deps
		body string
		code int
	}{
		"nicht eingerichtet": {Deps{}, `{"namen":["Zeugnis.pdf"]}`, http.StatusNotImplemented},
		"nicht erreichbar":   {Deps{Ablage: testAblage{weg: true}}, `{"namen":["Zeugnis.pdf"]}`, http.StatusServiceUnavailable},
		"unbekannte Datei":   {Deps{Ablage: testAblage{}}, `{"namen":["../x.pdf"]}`, http.StatusUnprocessableEntity},
		"unbekannte Stelle":  {Deps{Ablage: testAblage{}}, `{"namen":["Zeugnis.pdf"]}`, http.StatusNotFound},
	} {
		if rec := setzen(f.d, f.body); rec.Code != f.code {
			t.Errorf("%s: erwartet %d, bekam %d %s", name, f.code, rec.Code, rec.Body)
		}
	}
	u := neueUmgebung(t, func(d *Deps) { d.Ablage = testAblage{weg: true} })
	if got := lies[ablageAntwort](t, u.anfrage("GET", "/api/v1/ablage", "")); got.Erreichbar || !got.Eingerichtet || got.Beilagen == nil {
		t.Errorf("Ablage weg: %+v", got)
	}
}
