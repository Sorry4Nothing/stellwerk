package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// AngabenDienst verwaltet die Angaben des Nutzers für Anschreiben und Lebenslauf. Umgesetzt in Paket entwurf.
type AngabenDienst interface {
	AngabenLesen() (angaben.Angaben, error)
	AngabenFoto(version int) ([]byte, error)
	AngabenSpeichern(ctx context.Context, basis int, neu angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error)
}

// maxAngaben: drei Dateien oder ein ZIP. Die genauen Grenzen prüft das Paket angaben.
const maxAngaben = 9 << 20

func (a *API) mitAngaben(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.Angaben == nil {
			fehler(w, http.StatusNotImplemented, "Eigene Angaben sind nicht eingerichtet")
			return
		}
		h(w, r)
	}
}

func (a *API) angabenFehler(w http.ResponseWriter, r *http.Request, err error) {
	var u angaben.Ungueltig
	switch {
	case errors.As(err, &u):
		fehler(w, http.StatusUnprocessableEntity, u.Error()) // nennt Felder, nie Inhalte
	case errors.Is(err, angaben.ErrVeraltet):
		fehler(w, http.StatusConflict, "Die Angaben wurden inzwischen geändert. Lade die Seite neu.")
	case errors.Is(err, angaben.ErrNichtGefunden):
		fehler(w, http.StatusNotFound, "Nicht gefunden")
	default:
		a.intern(w, r, err)
	}
}

type angabenStand struct {
	Version      int                   `json:"version"`
	Aktualisiert *time.Time            `json:"aktualisiert"`
	Lebenslauf   *angaben.Lebenslauf   `json:"lebenslauf"`
	Brief        *angaben.Brief        `json:"brief"`
	Foto         bool                  `json:"foto"`
	Vollstaendig bool                  `json:"vollstaendig"`
	Seiten       *model.SeitenPruefung `json:"seiten"`
}

func standAus(g angaben.Angaben, s *model.SeitenPruefung) angabenStand {
	out := angabenStand{Version: g.Version, Lebenslauf: g.Lebenslauf, Brief: g.Brief, Foto: len(g.Foto) > 0, Vollstaendig: g.Vollstaendig(), Seiten: s}
	if g.Version > 0 {
		out.Aktualisiert = &g.Erstellt
	}
	return out
}

func (a *API) angabenLesen(w http.ResponseWriter, r *http.Request) {
	g, err := a.Angaben.AngabenLesen()
	if err != nil {
		a.angabenFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, standAus(g, nil))
}

func (a *API) angabenHochladen(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAngaben)
	mr, err := r.MultipartReader()
	if err != nil {
		fehler(w, http.StatusBadRequest, "Ungültige Eingabe")
		return
	}
	var dateien []angaben.Datei
	for {
		teil, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var inhalt []byte
		if err == nil {
			inhalt, err = io.ReadAll(teil)
		}
		var zuGross *http.MaxBytesError
		if errors.As(err, &zuGross) {
			fehler(w, http.StatusRequestEntityTooLarge, "Die Dateien sind zusammen zu gross (höchstens 8 MB)")
			return
		}
		if err != nil || teil.FormName() != "datei" || len(dateien) == 3 {
			fehler(w, http.StatusBadRequest, "Ungültige Eingabe")
			return
		}
		dateien = append(dateien, angaben.Datei{Name: teil.FileName(), Inhalt: inhalt})
	}
	neu, err := angaben.Einlesen(dateien)
	if err != nil {
		a.angabenFehler(w, r, err)
		return
	}
	a.angabenSpeichern(w, r, -1, neu) // wer eine Datei hochlädt, will sie ersetzen
}

func (a *API) angabenSpeichern(w http.ResponseWriter, r *http.Request, basis int, neu angaben.Angaben) {
	g, seiten, err := a.Angaben.AngabenSpeichern(context.WithoutCancel(r.Context()), basis, neu)
	if err != nil {
		a.angabenFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, standAus(g, &seiten))
}

func (a *API) angabenLebenslauf(w http.ResponseWriter, r *http.Request) {
	var e struct {
		Version    int                 `json:"version"`
		Lebenslauf *angaben.Lebenslauf `json:"lebenslauf"`
	}
	if !lesen(w, r, &e) {
		return
	}
	if e.Lebenslauf == nil || e.Version < 0 {
		fehler(w, http.StatusUnprocessableEntity, "lebenslauf fehlt")
		return
	}
	a.angabenSpeichern(w, r, e.Version, angaben.Angaben{Lebenslauf: e.Lebenslauf})
}

func (a *API) angabenBrief(w http.ResponseWriter, r *http.Request) {
	var e struct {
		Version int            `json:"version"`
		Brief   *angaben.Brief `json:"brief"`
	}
	if !lesen(w, r, &e) {
		return
	}
	if e.Brief == nil || e.Version < 0 {
		fehler(w, http.StatusUnprocessableEntity, "brief fehlt")
		return
	}
	a.angabenSpeichern(w, r, e.Version, angaben.Angaben{Brief: e.Brief})
}

func (a *API) angabenFoto(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.Atoi(r.URL.Query().Get("v"))
	if err != nil || version < 1 {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	foto, err := a.Angaben.AngabenFoto(version)
	if err != nil {
		a.angabenFehler(w, r, err)
		return
	}
	if len(foto) == 0 {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(foto))
}

// nochNicht hält die Routen für die Anschreiben frei: Vertrag und Schutz des API-Ports stehen, die Umsetzung folgt.
func (a *API) nochNicht(w http.ResponseWriter, _ *http.Request) {
	fehler(w, http.StatusNotImplemented, "Anschreiben sind nicht eingerichtet")
}
