package api

import (
	"net/http"

	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// statistik liefert die Kennzahlen für die Statistikseite.
// ?zeitraum=monat|30|90|alle (Standard 30); alles andere ist ein 400.
func (a *API) statistik(w http.ResponseWriter, r *http.Request) {
	zeitraum := r.URL.Query().Get("zeitraum")
	if zeitraum == "" {
		zeitraum = store.Zeitraum30
	}
	if !store.ZeitraumGueltig(zeitraum) {
		fehler(w, http.StatusBadRequest, "Zeitraum muss monat, 30, 90 oder alle sein")
		return
	}
	st, err := a.Store.Statistik(r.Context(), zeitraum, a.Jetzt())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, st)
}
