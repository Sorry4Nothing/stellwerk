package api

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"os"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/versand"
)

// VersandDienst prüft, plant und verschickt Bewerbungen. Umgesetzt in Paket versand.
type VersandDienst interface {
	NachweisDienst
	Kurz(ctx context.Context, jobs []model.Job) (map[int64]model.VersandKurz, error)
	Detail(ctx context.Context, jobID int64) (model.VersandDetail, error)
	Monat(ctx context.Context) (model.VersandMonat, error)
	Datei(ctx context.Context, jobID int64) (pfad, name string, err error)
	Geprueft(ctx context.Context, jobID int64, empfaenger, betreff, text string) error
	Freigeben(ctx context.Context, liste []model.Freigabe, datum, zeit string) ([]model.FreigabeErgebnis, error)
	Abbrechen(ctx context.Context, jobID int64) error
	Klaeren(ctx context.Context, jobID int64, verschickt bool) error
	FormularPruefen(ctx context.Context, jobID int64, e model.FormularEingabe) error
	FormularGeprueft(ctx context.Context, jobID int64, pruefsumme string) error
	FormularBild(ctx context.Context, jobID int64, name string) (pfad string, err error)
}

const maxFreigaben = 50

// mitVersand gibt h die Stelle aus dem Pfad oder antwortet selbst.
func (a *API) mitVersand(h func(w http.ResponseWriter, r *http.Request, id int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idAusPfad(r)
		if !ok {
			fehler(w, http.StatusNotFound, "Nicht gefunden")
			return
		}
		if a.Versand == nil {
			fehler(w, http.StatusNotImplemented, "Versand ist nicht eingerichtet")
			return
		}
		h(w, r, id)
	}
}

func (a *API) versandFehler(w http.ResponseWriter, r *http.Request, err error) {
	var ab *versand.Abgelehnt
	if errors.As(err, &ab) {
		status := http.StatusUnprocessableEntity
		if ab.Konflikt {
			status = http.StatusConflict
		}
		fehler(w, status, ab.Grund)
		return
	}
	a.dossierFehler(w, r, err) // auch «Nicht gefunden» und alles Unerwartete
}

func (a *API) versandDetail(w http.ResponseWriter, r *http.Request, id int64) {
	d, err := a.Versand.Detail(r.Context(), id)
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	if !a.dashboard && d.Formular != nil {
		// Der MCP-Server liest den Stand. Angaben, Antworten und Bilder aus dem Formular braucht er nicht.
		d.Formular.Felder, d.Formular.Bilder, d.Formular.Belege = []model.FormularFeldAnzeige{}, []string{}, []string{}
	}
	json200(w, http.StatusOK, d)
}

func (a *API) versandMonat(w http.ResponseWriter, r *http.Request) {
	if a.Versand == nil {
		fehler(w, http.StatusNotImplemented, "Versand ist nicht eingerichtet")
		return
	}
	m, err := a.Versand.Monat(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, m)
}

type versandEingabe struct {
	Empfaenger string `json:"empfaenger"`
	Betreff    string `json:"betreff"`
	Text       string `json:"text"`
}

func (a *API) versandGeprueft(w http.ResponseWriter, r *http.Request, id int64) {
	var e versandEingabe
	if !lesen(w, r, &e) {
		return
	}
	if err := a.Versand.Geprueft(r.Context(), id, e.Empfaenger, e.Betreff, e.Text); err != nil {
		a.versandFehler(w, r, err)
		return
	}
	a.versandDetail(w, r, id)
}

// versandDatei liefert die eingefrorene PDF. Sie enthält die Beilagen und geht darum nie an den API-Port.
func (a *API) versandDatei(w http.ResponseWriter, r *http.Request, id int64) {
	pfad, name, err := a.Versand.Datei(r.Context(), id)
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	f, err := os.Open(pfad)
	if err != nil {
		a.Log.Error("Geprüfte Datei fehlt", "stelle", id, "fehler", err)
		fehler(w, http.StatusNotFound, "Datei nicht gefunden")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	http.ServeContent(w, r, name, a.Jetzt(), f)
}

type freigabeEingabe struct {
	Eintraege []model.Freigabe `json:"eintraege"`
	Datum     *string          `json:"datum"` // JJJJ-MM-TT, null = sofort
	Zeit      *string          `json:"zeit"`  // HH:MM
}

func (a *API) versandFreigeben(w http.ResponseWriter, r *http.Request) {
	if a.Versand == nil {
		fehler(w, http.StatusNotImplemented, "Versand ist nicht eingerichtet")
		return
	}
	var e freigabeEingabe
	if !lesen(w, r, &e) {
		return
	}
	if len(e.Eintraege) == 0 || len(e.Eintraege) > maxFreigaben {
		fehler(w, http.StatusUnprocessableEntity, "Wähl zwischen 1 und 50 Bewerbungen")
		return
	}
	var datum, zeit string
	if (e.Datum == nil) != (e.Zeit == nil) {
		fehler(w, http.StatusUnprocessableEntity, "Datum und Uhrzeit gehören zusammen")
		return
	}
	if e.Datum != nil {
		// Leere Angaben dürfen nie als «sofort» gelten.
		if datum, zeit = *e.Datum, *e.Zeit; datum == "" || zeit == "" {
			fehler(w, http.StatusUnprocessableEntity, "Datum und Uhrzeit fehlen")
			return
		}
	}
	erg, err := a.Versand.Freigeben(r.Context(), e.Eintraege, datum, zeit)
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	json200(w, http.StatusOK, map[string]any{"ergebnisse": erg})
}

func (a *API) versandAbbrechen(w http.ResponseWriter, r *http.Request, id int64) {
	if err := a.Versand.Abbrechen(r.Context(), id); err != nil {
		a.versandFehler(w, r, err)
		return
	}
	a.versandDetail(w, r, id)
}

type klaerenEingabe struct {
	Verschickt *bool `json:"verschickt"`
}

func (a *API) versandKlaeren(w http.ResponseWriter, r *http.Request, id int64) {
	var e klaerenEingabe
	if !lesen(w, r, &e) {
		return
	}
	if e.Verschickt == nil {
		fehler(w, http.StatusUnprocessableEntity, "Die Angabe «verschickt» fehlt")
		return
	}
	if err := a.Versand.Klaeren(r.Context(), id, *e.Verschickt); err != nil {
		a.versandFehler(w, r, err)
		return
	}
	a.versandDetail(w, r, id)
}

// formularPruefen startet das Ausfüllen im Hintergrund, das Ergebnis steht danach im Stand des Versands.
func (a *API) formularPruefen(w http.ResponseWriter, r *http.Request, id int64) {
	var e model.FormularEingabe
	if !lesen(w, r, &e) {
		return
	}
	if err := a.Versand.FormularPruefen(r.Context(), id, e); err != nil {
		a.versandFehler(w, r, err)
		return
	}
	a.versandDetail(w, r, id)
}

func (a *API) formularGeprueft(w http.ResponseWriter, r *http.Request, id int64) {
	var e struct {
		Pruefsumme string `json:"pruefsumme"`
	}
	if !lesen(w, r, &e) {
		return
	}
	if err := a.Versand.FormularGeprueft(r.Context(), id, e.Pruefsumme); err != nil {
		a.versandFehler(w, r, err)
		return
	}
	a.versandDetail(w, r, id)
}

// formularBild liefert ein Bild des ausgefüllten Formulars oder der Bestätigung. Es zeigt persönliche Angaben.
func (a *API) formularBild(w http.ResponseWriter, r *http.Request, id int64) {
	pfad, err := a.Versand.FormularBild(r.Context(), id, r.PathValue("name"))
	if err != nil {
		a.versandFehler(w, r, err)
		return
	}
	f, err := os.Open(pfad)
	if err != nil {
		a.Log.Error("Bild des Formulars fehlt", "stelle", id, "fehler", err)
		fehler(w, http.StatusNotFound, "Bild nicht gefunden")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store") // nach neuem Ausfüllen gleicher Name, anderes Bild
	http.ServeContent(w, r, "", a.Jetzt(), f)
}
