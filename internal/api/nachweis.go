package api

import (
	"context"
	"net/http"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// NachweisDienst führt den Nachweis der Arbeitsbemühungen. Umgesetzt in Paket versand.
type NachweisDienst interface {
	NachweisMonat(ctx context.Context, monat string) (model.NachweisMonat, error)
	NachweisVonHand(ctx context.Context, jobID int64, datum, form string) error
	NachweisErgaenzen(ctx context.Context, jobID int64, a model.NachweisAngaben) error
	NachweisZustand(ctx context.Context, jobID int64, zustand, grund string) error
}

func (a *API) nachweisLesen(w http.ResponseWriter, r *http.Request) {
	if a.Versand == nil {
		fehler(w, http.StatusNotImplemented, "Versand ist nicht eingerichtet")
		return
	}
	m, err := a.Versand.NachweisMonat(r.Context(), r.URL.Query().Get("monat"))
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, m)
}

// nachweisAntwort meldet nur Erfolg oder Grund: die Oberfläche lädt den Monat danach neu, weil sich die Zahlen ändern.
func (a *API) nachweisAntwort(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) nachweisVonHand(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Datum string `json:"datum"`
		Form  string `json:"form"`
	}
	if lesen(w, r, &e) {
		a.nachweisAntwort(w, r, a.Versand.NachweisVonHand(r.Context(), id, e.Datum, e.Form))
	}
}

func (a *API) nachweisErgaenzen(w http.ResponseWriter, r *http.Request, id int64) {
	var e model.NachweisAngaben
	if lesen(w, r, &e) {
		a.nachweisAntwort(w, r, a.Versand.NachweisErgaenzen(r.Context(), id, e))
	}
}

func (a *API) nachweisZustand(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Zustand string `json:"zustand"`
		Grund   string `json:"grund"`
	}
	if lesen(w, r, &e) {
		a.nachweisAntwort(w, r, a.Versand.NachweisZustand(r.Context(), id, e.Zustand, e.Grund))
	}
}
