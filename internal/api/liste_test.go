package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestListeZahlenUndInitiativ(t *testing.T) {
	ctx := context.Background()
	u := neueUmgebung(t, nil)
	for i, titel := range []string{"Maurer", "Florist", "Bäcker"} {
		j, _, err := u.store.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: "Muster AG", Text: "Inserat"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := u.store.MatchSetzen(ctx, j.ID, 90, "", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	rec := u.anfrage("GET", "/api/v1/jobs?bewertet=nein&limit=1", "")
	if l := lies[[]model.Job](t, rec); len(l) != 1 || rec.Header().Get("X-Gesamt") != "2" {
		t.Errorf("Liste: %d Stellen, X-Gesamt %q", len(l), rec.Header().Get("X-Gesamt"))
	}
	type zahlen struct {
		Bewertet, Wartet, Gespeichert, Neu int
		Firmen                             []string
		Stand                              time.Time
	}
	z := lies[zahlen](t, u.anfrage("GET", "/api/v1/jobs/zahlen?bewertet=ja&seit=2020-01-01T00:00:00Z", ""))
	if z.Bewertet != 1 || z.Wartet != 2 || z.Gespeichert != 3 || z.Neu != 1 || len(z.Firmen) != 1 || z.Stand.IsZero() {
		t.Errorf("Zahlen: %+v", z)
	}
	if rec := u.anfrage("GET", "/api/v1/initiativ", ""); rec.Code != 200 || rec.Body.String()[0] != '[' {
		t.Errorf("initiativ: %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{"jobs?bewertet=x", "jobs?vermittler=1", "jobs?pensum=200", "jobs?vorbehalt=x", "jobs/zahlen?seit=gestern", "jobs/zahlen?status=x"} {
		if rec := u.anfrage("GET", "/api/v1/"+p, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, erwartet 400", p, rec.Code)
		}
	}
	for _, p := range []string{"jobs/zahlen", "initiativ"} {
		rec := httptest.NewRecorder()
		u.h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/"+p, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s ohne Token: %d", p, rec.Code)
		}
	}
}
