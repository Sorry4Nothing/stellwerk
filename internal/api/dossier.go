package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	endung, bekannt := dossierFormate[format]
	if !ok || err != nil || version < 1 || !bekannt {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	if format == "bewerbung-pdf" && !a.dashboard {
		fehler(w, http.StatusForbidden, nurImDashboard) // enthält die Beilagen (Zeugnisse): nicht für den MCP-Server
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
	if endung == "docx" {
		typ = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	}
	// «docx» und «pdf» heissen wie bisher; die Einzeldateien tragen ihre Art im Namen.
	name := "Dossier_" + strconv.FormatInt(id, 10) + "_v" + strconv.Itoa(version)
	if art, _, hat := strings.Cut(format, "-"); hat {
		name += "_" + art
	}
	name += "." + endung
	w.Header().Set("Content-Type", typ)
	art := "attachment"
	if endung == "pdf" && r.URL.Query().Get("ansicht") == "1" { // im Rahmen auf der Seite «Zur Freigabe», nur dort
		art = "inline"
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	}
	w.Header().Set("Content-Disposition", art+`; filename="`+filepath.Base(name)+`"`)
	http.ServeContent(w, r, name, a.Jetzt(), f)
}

// dossierFormate sind die erlaubten Werte für {format} mit der Dateiendung.
var dossierFormate = map[string]string{
	"docx": "docx", "pdf": "pdf", // Kurzform für anschreiben-docx und gesamt-pdf
	"anschreiben-docx": "docx", "anschreiben-pdf": "pdf",
	"lebenslauf-docx": "docx", "lebenslauf-pdf": "pdf",
	"gesamt-pdf": "pdf", "bewerbung-pdf": "pdf", "einspaltig-pdf": "pdf",
}

func (a *API) dossierFehler(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, model.ErrUngueltig) {
		fehler(w, http.StatusUnprocessableEntity, "Dossier-Text ungültig")
		return
	}
	var g *model.DossierGescheitert
	if errors.As(err, &g) {
		// Der Nutzer sieht nur den fachlichen Grund, das Log die technische Ursache.
		a.Log.Warn("Dossier gescheitert", "pfad", r.URL.Path, "grund", g.Grund, "ursache", g.Ursache)
		fehler(w, http.StatusUnprocessableEntity, g.Error())
		return
	}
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
