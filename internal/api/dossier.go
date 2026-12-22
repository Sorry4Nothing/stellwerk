package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

type dossierTextEingabe struct {
	JSON string `json:"json"` // der Inhalt für Anschreiben und Lebenslauf, als JSON-Text
}

func (a *API) dossierText(w http.ResponseWriter, r *http.Request) {
	if a.Dossier == nil {
		fehler(w, http.StatusNotImplemented, "Dossier ist nicht eingerichtet")
		return
	}
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var e dossierTextEingabe
	if !lesen(w, r, &e) {
		return
	}
	if e.JSON == "" || utf8.RuneCountInString(e.JSON) > 200_000 {
		fehler(w, http.StatusUnprocessableEntity, "json ungültig")
		return
	}
	d, err := a.Dossier.TextAblegen(r.Context(), id, e.JSON)
	if err != nil {
		a.dossierFehler(w, r, err)
		return
	}
	json200(w, http.StatusCreated, d)
}

type dossierErzeugenEingabe struct {
	Version int `json:"version"` // 0 = neueste
}

func (a *API) dossierErzeugen(w http.ResponseWriter, r *http.Request) {
	if a.Dossier == nil {
		fehler(w, http.StatusNotImplemented, "Dossier ist nicht eingerichtet")
		return
	}
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var e dossierErzeugenEingabe
	if r.ContentLength != 0 && !lesen(w, r, &e) {
		return
	}
	if e.Version == 0 {
		alle, err := a.Store.Dossiers(r.Context(), id)
		if err != nil || len(alle) == 0 {
			fehler(w, http.StatusNotFound, "Noch kein Dossier-Text abgelegt")
			return
		}
		e.Version = alle[0].Version
	}
	d, err := a.Dossier.Erzeugen(r.Context(), id, e.Version)
	if err != nil {
		a.dossierFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, d)
}

func (a *API) dossierDatei(w http.ResponseWriter, r *http.Request) {
	if a.Dossier == nil {
		fehler(w, http.StatusNotImplemented, "Dossier ist nicht eingerichtet")
		return
	}
	id, ok := idAusPfad(r)
	version, err := strconv.Atoi(r.PathValue("version"))
	format := r.PathValue("format")
	if !ok || err != nil || version < 1 || (format != "docx" && format != "pdf") {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	pfad, err := a.Dossier.Datei(r.Context(), id, version, format)
	if err != nil {
		a.dossierFehler(w, r, err)
		return
	}
	f, err := os.Open(pfad) // Pfad stammt aus der Datenbank, die der Server selbst schreibt
	if err != nil {
		a.Log.Error("Dossier-Datei fehlt", "pfad", pfad, "fehler", err)
		fehler(w, http.StatusNotFound, "Datei nicht gefunden")
		return
	}
	defer f.Close()
	typ := "application/pdf"
	if format == "docx" {
		typ = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	}
	name := "Dossier_" + strconv.FormatInt(id, 10) + "_v" + strconv.Itoa(version) + "." + format
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(name)+`"`)
	http.ServeContent(w, r, name, a.Jetzt(), f)
}

func (a *API) dossierFehler(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, model.ErrNichtErzeugt) {
		fehler(w, http.StatusNotFound, "Datei noch nicht erzeugt")
		return
	}
	if errors.Is(err, store.ErrNichtGefunden) {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	a.intern(w, r, err)
}
