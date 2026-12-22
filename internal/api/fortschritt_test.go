package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func TestFirmenFortschrittOhneQuellenMitSchluessel(t *testing.T) {
	u := neueUmgebung(t, nil)
	rec := u.anfrage("GET", "/api/v1/firmen/fortschritt", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	f := lies[fortschritt](t, rec)
	if f.Firmen != (store.FirmenFortschritt{}) {
		t.Fatalf("leer erwartet: %+v", f.Firmen)
	}
	if len(f.Quellen) != 1 || f.Quellen[0].Art != model.ArtAdzuna {
		t.Fatalf("Adzuna muss erscheinen: %+v", f.Quellen)
	}
	for _, q := range f.Quellen {
		if q.Eingerichtet {
			t.Fatalf("ohne Schlüssel nicht eingerichtet: %+v", q)
		}
	}
}

func TestFirmenFortschrittZeigtAdzunaOhneSchluessel(t *testing.T) {
	u := neueUmgebung(t, nil)
	ctx := context.Background()
	adz, _ := u.store.QuelleAnlegen(ctx, "Adzuna", model.ArtAdzuna, "")
	u.store.QuelleZustandSetzen(ctx, adz.ID, model.ZustandFehler, keinSchluesselGrund)
	if f := lies[fortschritt](t, u.anfrage("GET", "/api/v1/firmen/fortschritt", "")); f.Quellen[0].Eingerichtet {
		t.Fatalf("Adzuna ohne Schlüssel gilt als eingerichtet: %+v", f.Quellen[0])
	}
	u.store.QuelleZustandSetzen(ctx, adz.ID, model.ZustandOK, "")
	if f := lies[fortschritt](t, u.anfrage("GET", "/api/v1/firmen/fortschritt", "")); !f.Quellen[0].Eingerichtet {
		t.Fatalf("Adzuna mit Schlüssel gilt als nicht eingerichtet: %+v", f.Quellen[0])
	}
}
