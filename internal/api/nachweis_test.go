package api

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func (v *testVersand) NachweisMonat(context.Context, string) (model.NachweisMonat, error) {
	return model.NachweisMonat{}, v.fehler
}
func (v *testVersand) NachweisVonHand(context.Context, int64, string, string) error {
	v.aufrufe = append(v.aufrufe, "von hand")
	return v.fehler
}
func (v *testVersand) NachweisErgaenzen(context.Context, int64, model.NachweisAngaben) error {
	v.aufrufe = append(v.aufrufe, "angaben")
	return v.fehler
}
func (v *testVersand) NachweisZustand(context.Context, int64, string, string) error {
	v.aufrufe = append(v.aufrufe, "zustand")
	return v.fehler
}

// Eintragen, ergänzen, abhaken und einschalten geht nur im Dashboard. Lesen darf der MCP-Server.
func TestNachweisNurImDashboard(t *testing.T) {
	v := &testVersand{}
	u := neueUmgebung(t, func(d *Deps) { d.Versand = v })
	dashboard, err := HandlerOhneAnmeldung(Deps{Store: u.store, Versand: v, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	routen := [][3]string{
		{"PUT", "/api/v1/jobs/1/nachweis/von-hand", `{"datum":"2026-12-03","form":"brieflich"}`},
		{"PUT", "/api/v1/jobs/1/nachweis/angaben", `{"strasse":"Beispielweg 1"}`},
		{"PUT", "/api/v1/jobs/1/nachweis/zustand", `{"zustand":"uebertragen"}`},
		{"PATCH", "/api/v1/settings", `{"nachweis":true}`},
	}
	for _, r := range routen {
		if rec := u.anfrage(r[0], r[1], r[2]); rec.Code != 403 {
			t.Errorf("API-Port %s: %d", r[1], rec.Code)
		}
	}
	if len(v.aufrufe) != 0 {
		t.Fatalf("über den API-Port ausgeführt: %v", v.aufrufe)
	}
	if rec := u.anfrage("GET", "/api/v1/nachweis?monat=2026-12", ""); rec.Code != 200 {
		t.Errorf("lesen: %d", rec.Code)
	}
	for _, r := range routen {
		for herkunft, soll := range map[string]int{"same-origin": 200, "cross-site": 403} {
			if r[0] == "PATCH" && herkunft == "cross-site" {
				continue // die Einstellungen prüfen die Herkunft nicht, wie bisher
			}
			req := httptest.NewRequest(r[0], r[1], strings.NewReader(r[2]))
			req.Header.Set("Sec-Fetch-Site", herkunft)
			rec := httptest.NewRecorder()
			dashboard.ServeHTTP(rec, req)
			if rec.Code != soll {
				t.Errorf("Dashboard %s (%s): %d %s", r[1], herkunft, rec.Code, rec.Body)
			}
		}
	}
	if len(v.aufrufe) != 3 {
		t.Errorf("Aufrufe: %v", v.aufrufe)
	}
	if rec := u.anfrage("GET", "/api/v1/settings", ""); !strings.Contains(rec.Body.String(), `"nachweis":true`) {
		t.Errorf("nicht gespeichert: %s", rec.Body)
	}
}
