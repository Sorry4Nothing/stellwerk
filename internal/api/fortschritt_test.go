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
	if len(f.Quellen) != 2 || f.Quellen[0].Art != model.ArtAdzuna || f.Quellen[1].Art != model.ArtWebsuche {
		t.Fatalf("beide Quellen mit Schlüssel müssen erscheinen: %+v", f.Quellen)
	}
	for _, q := range f.Quellen {
		if q.Eingerichtet || q.Verbraucht != nil {
			t.Fatalf("ohne Schlüssel nicht eingerichtet: %+v", q)
		}
	}
}

func TestFirmenFortschrittZeigtVerbrauchDerWebsuche(t *testing.T) {
	u := neueUmgebung(t, func(d *Deps) {
		d.WebsucheVerbrauch = func(context.Context) (int, int, error) { return 120, 900, nil }
	})
	ctx := context.Background()
	u.store.QuelleAnlegen(ctx, "Websuche", model.ArtWebsuche, "")
	adz, _ := u.store.QuelleAnlegen(ctx, "Adzuna", model.ArtAdzuna, "")
	u.store.QuelleZustandSetzen(ctx, adz.ID, model.ZustandFehler, keinSchluesselGrund)

	f := lies[fortschritt](t, u.anfrage("GET", "/api/v1/firmen/fortschritt", ""))
	adzuna, web := f.Quellen[0], f.Quellen[1]
	if adzuna.Eingerichtet {
		t.Fatalf("Adzuna ohne Schlüssel gilt als eingerichtet: %+v", adzuna)
	}
	if !web.Eingerichtet || web.Verbraucht == nil || *web.Verbraucht != 120 || *web.Grenze != 900 {
		t.Fatalf("Websuche: %+v", web)
	}
}
