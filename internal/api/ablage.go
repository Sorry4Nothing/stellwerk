package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// AblageDienst ist der eingebundene Ordner für Kopien und Beilagen. Umgesetzt in Paket ablage.
type AblageDienst interface {
	Stand(ctx context.Context) (model.AblageStand, error)
	Beilagen() ([]model.Beilage, error)
	// BeilagenPruefen nennt den Grund, wenn die Auswahl nicht geht; leer = gut.
	BeilagenPruefen(namen []string) (string, error)
	Wahl(ctx context.Context, jobID int64) (model.BeilagenWahl, error)
}

type ablageAntwort struct {
	model.AblageStand
	Beilagen []model.Beilage `json:"beilagen"`
}

func (a *API) ablageLesen(w http.ResponseWriter, r *http.Request) {
	out := ablageAntwort{Beilagen: []model.Beilage{}}
	if a.Ablage == nil {
		json200(w, http.StatusOK, out)
		return
	}
	var err error
	if out.AblageStand, err = a.Ablage.Stand(r.Context()); err != nil {
		a.intern(w, r, err)
		return
	}
	if out.Eingerichtet {
		// Die Liste zeigt den Zustand von jetzt, nicht den des letzten Abgleichs.
		liste, err := a.Ablage.Beilagen()
		switch {
		case err == nil:
			out.Erreichbar, out.Beilagen = true, liste
		case errors.Is(err, ablage.ErrNichtErreichbar):
			out.Erreichbar = false
		default:
			a.intern(w, r, err)
			return
		}
	}
	json200(w, http.StatusOK, out)
}

func (a *API) beilagenLesen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	if a.Ablage == nil {
		fehler(w, http.StatusNotImplemented, "Ablage ist nicht eingerichtet")
		return
	}
	wahl, err := a.Ablage.Wahl(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, wahl)
}

type beilagenEingabe struct {
	Namen *[]string `json:"namen"` // null = zurück zum Standard
}

func (a *API) beilagenSetzen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var e beilagenEingabe
	if !lesen(w, r, &e) {
		return
	}
	var namen []string
	if e.Namen != nil {
		namen = append([]string{}, *e.Namen...)
		if len(namen) > 0 && !a.beilagenGueltig(w, r, namen) {
			return
		}
	}
	if err := a.Store.BeilagenSetzen(r.Context(), id, namen); err != nil {
		a.intern(w, r, err)
		return
	}
	a.beilagenLesen(w, r)
}

// beilagenGueltig antwortet selbst, wenn die Auswahl nicht geht.
func (a *API) beilagenGueltig(w http.ResponseWriter, r *http.Request, namen []string) bool {
	if a.Ablage == nil {
		fehler(w, http.StatusNotImplemented, "Ablage ist nicht eingerichtet")
		return false
	}
	grund, err := a.Ablage.BeilagenPruefen(namen)
	switch {
	case errors.Is(err, ablage.ErrNichtErreichbar):
		fehler(w, http.StatusServiceUnavailable, "Die Ablage ist nicht erreichbar")
	case err != nil:
		a.intern(w, r, err)
	case grund != "":
		fehler(w, http.StatusUnprocessableEntity, grund)
	default:
		return true
	}
	return false
}

// bewerbungBauen erzeugt die PDF aus Anschreiben, Lebenslauf und Beilagen. Geladen wird
// sie danach über /jobs/{id}/dossier/{version}/bewerbung-pdf.
func (a *API) bewerbungBauen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	if a.Dossier == nil {
		fehler(w, http.StatusNotImplemented, "Dossier ist nicht eingerichtet")
		return
	}
	var e dossierErzeugenEingabe
	if !lesen(w, r, &e) {
		return
	}
	b, err := a.Dossier.Bewerbung(r.Context(), id, e.Version)
	if err != nil {
		a.dossierFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, b)
}
