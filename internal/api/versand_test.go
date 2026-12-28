package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/versand"
)

// testVersand zählt, was wirklich bis zum Dienst kommt.
type testVersand struct {
	aufrufe []string
	sofort  bool
	fehler  error
}

func (v *testVersand) Kurz(_ context.Context, jobs []model.Job) (map[int64]model.VersandKurz, error) {
	out := map[int64]model.VersandKurz{}
	for _, j := range jobs {
		out[j.ID] = model.VersandKurz{Stand: model.VersandGeplant}
	}
	return out, nil
}
func (v *testVersand) Detail(context.Context, int64) (model.VersandDetail, error) {
	return model.VersandDetail{VersandKurz: model.VersandKurz{Stand: model.VersandBereit},
		Formular: &model.FormularAnzeige{Felder: []model.FormularFeldAnzeige{{FormularFeld: model.FormularFeld{Wert: "geheime Antwort"}}}, Bilder: []string{"bild-1.png"}}}, nil
}
func (v *testVersand) Monat(context.Context) (model.VersandMonat, error) {
	return model.VersandMonat{Monat: "2027-01"}, nil
}
func (v *testVersand) Datei(context.Context, int64) (string, string, error) {
	v.aufrufe = append(v.aufrufe, "datei")
	return "gibt-es-nicht.pdf", "x.pdf", nil
}
func (v *testVersand) Geprueft(context.Context, int64, string, string, string) error {
	v.aufrufe = append(v.aufrufe, "geprueft")
	return v.fehler
}
func (v *testVersand) Freigeben(_ context.Context, _ []model.Freigabe, datum, zeit string) ([]model.FreigabeErgebnis, error) {
	v.aufrufe, v.sofort = append(v.aufrufe, "freigeben"), datum == "" && zeit == ""
	return []model.FreigabeErgebnis{}, v.fehler
}
func (v *testVersand) Abbrechen(context.Context, int64) error {
	v.aufrufe = append(v.aufrufe, "abbrechen")
	return v.fehler
}
func (v *testVersand) Klaeren(context.Context, int64, bool) error {
	v.aufrufe = append(v.aufrufe, "klaeren")
	return v.fehler
}

func (v *testVersand) FormularPruefen(context.Context, int64, model.FormularEingabe) error {
	v.aufrufe = append(v.aufrufe, "formular")
	return v.fehler
}
func (v *testVersand) FormularGeprueft(context.Context, int64, string) error {
	v.aufrufe = append(v.aufrufe, "formular geprueft")
	return v.fehler
}
func (v *testVersand) FormularBild(context.Context, int64, string) (string, error) {
	v.aufrufe = append(v.aufrufe, "bild")
	return "gibt-es-nicht.png", nil
}

const freigabeJetzt = `{"eintraege":[{"job_id":1,"pruefsumme":"abc"}],"datum":null,"zeit":null}`

// Freigeben, planen, abbrechen und klären geht nur im Dashboard. Auf dem API-Port kommt trotz gültigem Token 403.
func TestVersandNurImDashboard(t *testing.T) {
	v := &testVersand{}
	u := neueUmgebung(t, func(d *Deps) { d.Versand = v })
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Versand: v, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	routen := []struct {
		m, p, body string
		status     int
	}{
		{"PUT", "/api/v1/jobs/1/versand", `{"empfaenger":"a@b.example","betreff":"B","text":"T"}`, 200},
		{"GET", "/api/v1/jobs/1/versand/datei", "", 404},
		{"POST", "/api/v1/versand/freigabe", freigabeJetzt, 200},
		{"POST", "/api/v1/jobs/1/versand/abbrechen", "", 200},
		{"POST", "/api/v1/jobs/1/versand/klaeren", `{"verschickt":true}`, 200},
		{"POST", "/api/v1/jobs/1/formular/pruefen", `{"antworten":{"a":"b"},"einwilligungen":{},"merken":[],"adresse_bestaetigt":false}`, 200},
		{"POST", "/api/v1/jobs/1/formular/geprueft", `{"pruefsumme":"abc"}`, 200},
		{"GET", "/api/v1/jobs/1/formular/bilder/bild-1.png", "", 404},
	}
	for _, r := range routen {
		if rec := u.anfrage(r.m, r.p, r.body); rec.Code != http.StatusForbidden {
			t.Errorf("API-Port %s %s: erwartet 403, bekam %d", r.m, r.p, rec.Code)
		}
	}
	if rec := u.anfrage("GET", "/api/v1/jobs/1/versand", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "geheime Antwort") {
		t.Errorf("der API-Port zeigt Angaben aus dem Formular: %d %s", rec.Code, rec.Body)
	}
	if len(v.aufrufe) != 0 {
		t.Fatalf("über den API-Port ausgeführt: %v", v.aufrufe)
	}
	for _, r := range routen {
		for herkunft, erwartet := range map[string]int{"same-origin": r.status, "cross-site": 403} {
			if r.m == "GET" && herkunft == "cross-site" {
				continue // lesen kann eine fremde Seite die Antwort ohne CORS-Freigabe nicht
			}
			req := httptest.NewRequest(r.m, r.p, strings.NewReader(r.body))
			req.Header.Set("Sec-Fetch-Site", herkunft)
			rec := httptest.NewRecorder()
			dashboard.ServeHTTP(rec, req)
			if rec.Code != erwartet {
				t.Errorf("Dashboard %s %s (%s): erwartet %d, bekam %d %s", r.m, r.p, herkunft, erwartet, rec.Code, rec.Body)
			}
		}
	}
	if len(v.aufrufe) != len(routen) {
		t.Errorf("Aufrufe: %v", v.aufrufe)
	}
	// Den Stand lesen darf der MCP-Server.
	for _, p := range []string{"/api/v1/versand", "/api/v1/jobs/1/versand"} {
		if rec := u.anfrage("GET", p, ""); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestFreigabeEingaben(t *testing.T) {
	v := &testVersand{}
	h, err := HandlerOhneAnmeldung(Deps{Store: neueUmgebung(t, nil).store, Versand: v, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	frei := func(body string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/versand/freigabe", strings.NewReader(body)))
		return rec.Code
	}
	// Eine halbe oder leere Zeitangabe darf nie als «sofort» durchgehen.
	for _, zeit := range []string{`"datum":"2027-01-05","zeit":null`, `"zeit":"08:00"`, `"datum":"","zeit":""`} {
		if c := frei(`{"eintraege":[{"job_id":1,"pruefsumme":"abc"}],` + zeit + `}`); c != 422 {
			t.Errorf("%s: %d", zeit, c)
		}
	}
	if c := frei(`{"eintraege":[]}`); c != 422 || len(v.aufrufe) != 0 {
		t.Errorf("leere Liste: %d %v", c, v.aufrufe)
	}
	if c := frei(freigabeJetzt); c != 200 || !v.sofort {
		t.Errorf("sofort: %d %v", c, v.sofort)
	}
	v.fehler = &versand.Abgelehnt{Grund: "aus", Konflikt: true}
	if c := frei(freigabeJetzt); c != 409 {
		t.Errorf("Konflikt: %d", c)
	}
}
