package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/entwurf"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// AnschreibenDienst führt Anschreiben von der Stelle bis zur Freigabe. Umgesetzt in Paket entwurf.
type AnschreibenDienst interface {
	Liste(ctx context.Context) (model.AnschreibenUebersicht, error)
	Detail(ctx context.Context, jobID int64) (model.AnschreibenDetail, error)
	Schreiben(ctx context.Context, jobID int64, teil string) error
	Aendern(ctx context.Context, jobID int64, e model.AnschreibenAenderung) error
	TeileSetzen(ctx context.Context, jobID int64, einstieg, firmensatz *model.BriefTeil) error
	Freigeben(ctx context.Context, jobID int64, pruefsumme string) error
	Verwerfen(ctx context.Context, jobID int64) error
	InseratText(ctx context.Context, jobID int64, text string) error
}

func (a *API) mitAnschreiben(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.Anschreiben == nil {
			fehler(w, http.StatusNotImplemented, "Anschreiben sind nicht eingerichtet")
			return
		}
		h(w, r)
	}
}

func (a *API) mitStelle(h func(w http.ResponseWriter, r *http.Request, id int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idAusPfad(r)
		if !ok {
			fehler(w, http.StatusNotFound, "Nicht gefunden")
			return
		}
		h(w, r, id)
	}
}

func (a *API) anschreibenFehler(w http.ResponseWriter, r *http.Request, err error) {
	var ab *entwurf.Abgelehnt
	if !errors.As(err, &ab) {
		a.angabenFehler(w, r, err)
		return
	}
	status := http.StatusUnprocessableEntity
	if ab.Konflikt {
		status = http.StatusConflict
	}
	fehler(w, status, ab.Grund)
}

func (a *API) anschreibenListe(w http.ResponseWriter, r *http.Request) {
	u, err := a.Anschreiben.Liste(r.Context())
	if err != nil {
		a.anschreibenFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, u)
}

func (a *API) anschreibenAntwort(w http.ResponseWriter, r *http.Request, id int64) {
	d, err := a.Anschreiben.Detail(r.Context(), id)
	if err != nil {
		a.anschreibenFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, d)
}

// danach antwortet mit dem neuen Stand oder dem Grund, warum es nicht ging.
func (a *API) danach(w http.ResponseWriter, r *http.Request, id int64, err error) {
	if err != nil {
		a.anschreibenFehler(w, r, err)
		return
	}
	a.anschreibenAntwort(w, r, id)
}

func (a *API) anschreibenTeile(w http.ResponseWriter, r *http.Request, id int64) {
	type teil struct {
		Text  string `json:"text"`
		Beleg string `json:"beleg"`
	}
	var e struct {
		Einstieg   *teil `json:"einstieg"`
		Firmensatz *teil `json:"firmensatz"`
	}
	if !lesen(w, r, &e) {
		return
	}
	brief := func(t *teil) *model.BriefTeil {
		if t == nil {
			return nil
		}
		return &model.BriefTeil{Text: t.Text, Beleg: t.Beleg}
	}
	a.danach(w, r, id, a.Anschreiben.TeileSetzen(r.Context(), id, brief(e.Einstieg), brief(e.Firmensatz)))
}

func (a *API) anschreibenAendern(w http.ResponseWriter, r *http.Request, id int64) {
	var e model.AnschreibenAenderung
	if lesen(w, r, &e) {
		a.danach(w, r, id, a.Anschreiben.Aendern(r.Context(), id, e))
	}
}

func (a *API) anschreibenSchreiben(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Teil string `json:"teil"`
	}
	if lesen(w, r, &e) {
		a.danach(w, r, id, a.Anschreiben.Schreiben(r.Context(), id, e.Teil))
	}
}

func (a *API) anschreibenFreigeben(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Pruefsumme string `json:"pruefsumme"`
	}
	if lesen(w, r, &e) {
		a.danach(w, r, id, a.Anschreiben.Freigeben(r.Context(), id, strings.TrimSpace(e.Pruefsumme)))
	}
}

func (a *API) anschreibenVerwerfen(w http.ResponseWriter, r *http.Request, id int64) {
	a.danach(w, r, id, a.Anschreiben.Verwerfen(r.Context(), id))
}

func (a *API) inseratText(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Text string `json:"text"`
	}
	if !lesen(w, r, &e) {
		return
	}
	err := a.Anschreiben.InseratText(r.Context(), id, e.Text)
	if err == nil && a.NeuPruefen != nil {
		a.NeuPruefen(context.WithoutCancel(r.Context()))
	}
	a.danach(w, r, id, err)
}
