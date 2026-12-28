package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/entwurf"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// AnschreibenDienst verwaltet die Angaben des Nutzers und die Anschreiben. Umgesetzt in Paket entwurf.
type AnschreibenDienst interface {
	AngabenLesen() (angaben.Angaben, error)
	AngabenFoto(version int) ([]byte, error)
	AngabenSpeichern(ctx context.Context, basis int, neu angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error)

	Liste(ctx context.Context) (model.AnschreibenUebersicht, error)
	Detail(ctx context.Context, jobID int64) (model.AnschreibenDetail, error)
	Schreiben(ctx context.Context, jobID int64, teil string) error
	Aendern(ctx context.Context, jobID int64, e model.AnschreibenAenderung) error
	TeileSetzen(ctx context.Context, jobID int64, einstieg, firmensatz *model.BriefTeil) error
	Freigeben(ctx context.Context, jobID int64, pruefsumme string) error
	Verwerfen(ctx context.Context, jobID int64) error
	InseratText(ctx context.Context, jobID int64, text string) error
}

// maxAngaben: drei Dateien oder ein ZIP. Die genauen Grenzen prüft das Paket angaben.
const maxAngaben = 9 << 20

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
	var u angaben.Ungueltig
	switch {
	case errors.As(err, &ab) && ab.Konflikt:
		fehler(w, http.StatusConflict, ab.Grund)
	case errors.As(err, &ab):
		fehler(w, http.StatusUnprocessableEntity, ab.Grund)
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

// --- Angaben ---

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
	g, err := a.Anschreiben.AngabenLesen()
	if err != nil {
		a.anschreibenFehler(w, r, err)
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
		a.anschreibenFehler(w, r, err)
		return
	}
	a.angabenSpeichern(w, r, -1, neu) // wer eine Datei hochlädt, will sie ersetzen
}

func (a *API) angabenSpeichern(w http.ResponseWriter, r *http.Request, basis int, neu angaben.Angaben) {
	g, seiten, err := a.Anschreiben.AngabenSpeichern(context.WithoutCancel(r.Context()), basis, neu)
	if err != nil {
		a.anschreibenFehler(w, r, err)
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
	foto, err := a.Anschreiben.AngabenFoto(version)
	if err != nil {
		a.anschreibenFehler(w, r, err)
		return
	}
	if len(foto) == 0 {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(foto))
}

// --- Anschreiben ---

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
