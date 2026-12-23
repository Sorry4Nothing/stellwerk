package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// quelleMitTakt ist eine Quelle in der Liste, dazu ihr Takt (wöchentlich: keine passenden Stellen) und der Zeitpunkt des nächsten Laufs.
type quelleMitTakt struct {
	model.Quelle
	Takt          string     `json:"takt"`
	NaechsterLauf *time.Time `json:"naechster_lauf,omitempty"`
}

func (a *API) quellenListe(w http.ResponseWriter, r *http.Request) {
	q, err := a.Store.Quellen(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	takt, err := a.Store.QuellenTakt(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	out := make([]quelleMitTakt, len(q))
	for i, x := range q {
		out[i] = quelleMitTakt{Quelle: x, Takt: store.TaktNormal}
		if t, ok := takt[x.ID]; ok {
			out[i].Takt, out[i].NaechsterLauf = t.Takt, t.Naechster
		}
	}
	json200(w, http.StatusOK, out)
}

type quelleEingabe struct {
	Name    string `json:"name"`
	Art     string `json:"art"`
	Adresse string `json:"adresse"`
}

func (a *API) quelleAnlegen(w http.ResponseWriter, r *http.Request) {
	var e quelleEingabe
	if !lesen(w, r, &e) {
		return
	}
	e.Name = strings.TrimSpace(e.Name)
	switch {
	case e.Name == "" || utf8.RuneCountInString(e.Name) > 200:
		fehler(w, http.StatusUnprocessableEntity, "Name ungültig")
		return
	case e.Art != model.ArtPortal && e.Art != model.ArtFirma && e.Art != model.ArtMail:
		fehler(w, http.StatusUnprocessableEntity, "Art ungültig")
		return
	case e.Adresse != "" && e.Art != model.ArtMail && !httpURL(e.Adresse):
		fehler(w, http.StatusUnprocessableEntity, "Adresse muss mit http:// oder https:// beginnen")
		return
	}
	q, err := a.Store.QuelleAnlegen(r.Context(), e.Name, e.Art, e.Adresse)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusCreated, q)
}

type quellePatch struct {
	Aktiv *bool `json:"aktiv"`
}

func (a *API) quelleAendern(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var p quellePatch
	if !lesen(w, r, &p) {
		return
	}
	if p.Aktiv != nil {
		if err := a.Store.QuelleAktivSetzen(r.Context(), id, *p.Aktiv); err != nil {
			a.intern(w, r, err)
			return
		}
	}
	q, err := a.Store.Quelle(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, q)
}

// quelleFortsetzen hebt einen Stopp (z. B. nach 429) auf. Das ist eine
// bewusste Handlung des Nutzers, der Crawler tut es nie von selbst.
func (a *API) quelleFortsetzen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	if err := a.Store.QuelleZustandSetzen(r.Context(), id, model.ZustandOK, ""); err != nil {
		a.intern(w, r, err)
		return
	}
	q, err := a.Store.Quelle(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, q)
}

func (a *API) quelleLaeufe(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	l, err := a.Store.Laeufe(r.Context(), id, limit)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, l)
}

type laufEingabe struct {
	QuelleID int64 `json:"quelle_id"` // 0 oder weglassen = alle aktiven Quellen
}

// laufStarten ist der Knopf «Jetzt suchen».
// laufStatus meldet, ob gerade gesucht wird. Ohne eingerichtete Suche gilt: nein.
func (a *API) laufStatus(w http.ResponseWriter, _ *http.Request) {
	json200(w, http.StatusOK, map[string]bool{"laeuft": a.Laeufe != nil && a.Laeufe.Laeuft()})
}

func (a *API) laufStarten(w http.ResponseWriter, r *http.Request) {
	if a.Laeufe == nil {
		fehler(w, http.StatusNotImplemented, "Suche ist nicht eingerichtet")
		return
	}
	var e laufEingabe
	if r.ContentLength != 0 && !lesen(w, r, &e) {
		return
	}
	if e.QuelleID < 0 {
		fehler(w, http.StatusUnprocessableEntity, "quelle_id ungültig")
		return
	}
	if err := a.Laeufe.Starten(r.Context(), e.QuelleID); err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusAccepted, map[string]string{"status": "gestartet"})
}
