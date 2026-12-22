package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/profil"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Das strukturierte Profil (Kenntnisse, Erfahrung, Angaben) liegt in der
// Datenbank, jede Änderung als neue Version. Das Suchprofil (Markdown-Datei
// aus der Konfiguration, GET /profile) bleibt die Quelle für K.-o.-Kriterien.
// Ein Lebenslauf überschreibt nichts: er liefert nur Unterschiede, die der
// Nutzer übernimmt. Inhalte von Lebensläufen und Profil gehören nie in Logs.

// Textleser macht aus einem geprüften Lebenslauf Text. Umgesetzt von profil.Leser.
type Textleser interface {
	Text(ctx context.Context, typ string, daten []byte, pfad string) (string, error)
}

const (
	lebenslaufOrdner = "lebenslauf" // unter DatenOrdner, nie unter einem Ordner, den der Webserver ausliefert
	maxMultipart     = profil.MaxDatei + 64<<10
)

// einLeser lässt nur einen Upload zugleich zu: PDF starten einen Prozess.
var einLeser = make(chan struct{}, 1)

type lebenslaufInfo struct {
	Typ         string    `json:"typ"`
	Groesse     int       `json:"groesse"`
	Hochgeladen time.Time `json:"hochgeladen"`
}

type profilStandAntwort struct {
	Profil       profil.Profil        `json:"profil"`
	Version      int64                `json:"version"` // 0 = noch nichts gespeichert
	Aktualisiert *time.Time           `json:"aktualisiert"`
	Lebenslauf   *lebenslaufInfo      `json:"lebenslauf"`
	UploadID     int64                `json:"upload_id"` // 0 = keine offene Entscheidung
	Unterschiede []profil.Unterschied `json:"unterschiede"`
}

func (a *API) textleser() Textleser {
	if a.Textleser != nil {
		return a.Textleser
	}
	return profil.NeuerLeser()
}

// aktuellesProfil liest den neuesten Stand, ein leeres Profil bei Version 0.
func (a *API) aktuellesProfil(ctx context.Context) (profil.Profil, store.ProfilVersion, error) {
	v, err := a.Store.ProfilAktuell(ctx)
	if errors.Is(err, store.ErrNichtGefunden) {
		return profil.Leer(), v, nil
	}
	if err != nil {
		return profil.Leer(), v, err
	}
	var p profil.Profil
	if err := json.Unmarshal([]byte(v.JSON), &p); err != nil {
		return profil.Leer(), v, err
	}
	if p.Kenntnisse == nil {
		p.Kenntnisse = []profil.Kenntnis{}
	}
	if p.Erfahrung == nil {
		p.Erfahrung = []profil.Station{}
	}
	return p, v, nil
}

func (a *API) stand(ctx context.Context) (profilStandAntwort, error) {
	p, v, err := a.aktuellesProfil(ctx)
	if err != nil {
		return profilStandAntwort{}, err
	}
	s := profilStandAntwort{Profil: p, Version: v.ID, Unterschiede: []profil.Unterschied{}}
	if v.ID != 0 {
		t := v.Erstellt
		s.Aktualisiert = &t
	}
	l, err := a.Store.LebenslaufNeuester(ctx)
	if errors.Is(err, store.ErrNichtGefunden) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.Lebenslauf = &lebenslaufInfo{Typ: l.Typ, Groesse: l.Groesse, Hochgeladen: l.Erstellt}
	if l.Offen {
		var kandidat profil.Profil
		if err := json.Unmarshal([]byte(l.Kandidat), &kandidat); err != nil {
			return s, err
		}
		s.UploadID = l.ID
		s.Unterschiede = profil.Unterschiede(p, kandidat)
	}
	return s, nil
}

func (a *API) standSenden(w http.ResponseWriter, r *http.Request) {
	s, err := a.stand(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, s)
}

func (a *API) profilStand(w http.ResponseWriter, r *http.Request) { a.standSenden(w, r) }

// profilSpeichern ersetzt das Profil durch den geprüften Body (neue Version).
func (a *API) profilSpeichern(w http.ResponseWriter, r *http.Request) {
	var p profil.Profil
	if !lesen(w, r, &p) {
		return
	}
	sauber, err := profil.Pruefen(p)
	if err != nil {
		fehler(w, http.StatusUnprocessableEntity, profil.Meldung(err))
		return
	}
	roh, _ := json.Marshal(sauber)
	if _, err := a.Store.ProfilSpeichern(r.Context(), "manuell", string(roh)); err != nil {
		a.intern(w, r, err)
		return
	}
	a.standSenden(w, r)
}

type uebernehmenEingabe struct {
	UploadID int64    `json:"upload_id"`
	IDs      []string `json:"ids"`
}

// lebenslaufUebernehmen übernimmt gewählte Unterschiede (ids) als neue Version.
// Leere ids heissen «nichts übernehmen»: die Entscheidung ist trotzdem abgeschlossen.
func (a *API) lebenslaufUebernehmen(w http.ResponseWriter, r *http.Request) {
	var e uebernehmenEingabe
	if !lesen(w, r, &e) {
		return
	}
	if e.UploadID < 1 || len(e.IDs) > 1000 {
		fehler(w, http.StatusBadRequest, "Ungültige Eingabe")
		return
	}
	ctx := r.Context()
	l, err := a.Store.LebenslaufNeuester(ctx)
	if err != nil || l.ID != e.UploadID || !l.Offen {
		// Ein anderer Lebenslauf ist inzwischen neuer, oder die Entscheidung ist schon gefallen.
		fehler(w, http.StatusConflict, "Dieser Lebenslauf ist nicht mehr aktuell. Lade die Seite neu.")
		return
	}
	var kandidat profil.Profil
	if err := json.Unmarshal([]byte(l.Kandidat), &kandidat); err != nil {
		a.intern(w, r, err)
		return
	}
	aktuell, _, err := a.aktuellesProfil(ctx)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	roh := ""
	if len(e.IDs) > 0 {
		neu, err := profil.Uebernehmen(aktuell, kandidat, e.IDs)
		if err != nil {
			fehler(w, http.StatusUnprocessableEntity, profil.Meldung(err))
			return
		}
		b, _ := json.Marshal(neu)
		roh = string(b)
	}
	if err := a.Store.LebenslaufErledigen(ctx, l.ID, roh); err != nil {
		if errors.Is(err, store.ErrNichtGefunden) {
			fehler(w, http.StatusConflict, "Dieser Lebenslauf ist nicht mehr aktuell. Lade die Seite neu.")
			return
		}
		a.intern(w, r, err)
		return
	}
	a.standSenden(w, r)
}

// lebenslaufHochladen nimmt eine Datei als multipart/form-data im Feld «datei» an.
func (a *API) lebenslaufHochladen(w http.ResponseWriter, r *http.Request) {
	if a.DatenOrdner == "" {
		fehler(w, http.StatusNotImplemented, "Lebenslauf hochladen ist nicht eingerichtet")
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "multipart/form-data" {
		fehler(w, http.StatusUnsupportedMediaType, "Erwartet wird eine Datei im Feld «datei»")
		return
	}
	daten, endung, status, meldung := dateiLesen(w, r)
	if status != 0 {
		fehler(w, status, meldung)
		return
	}
	typ, err := profil.Erkennen(daten, endung)
	if err != nil {
		a.uploadFehler(w, err)
		return
	}

	// Der Server vergibt den Namen; vom Nutzer übernehmen wir nichts davon.
	zufall := make([]byte, 16)
	if _, err := rand.Read(zufall); err != nil {
		a.intern(w, r, err)
		return
	}
	rel := path.Join(lebenslaufOrdner, "lebenslauf-"+hex.EncodeToString(zufall)+"."+typ)
	voll := filepath.Join(a.DatenOrdner, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(voll), 0o700); err != nil {
		a.intern(w, r, err)
		return
	}
	f, err := os.OpenFile(voll, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	_, werr := f.Write(daten)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(voll)
		a.intern(w, r, werr)
		return
	}
	behalten := false
	defer func() {
		if !behalten {
			os.Remove(voll)
		}
	}()

	select {
	case einLeser <- struct{}{}:
		defer func() { <-einLeser }()
	default:
		fehler(w, http.StatusTooManyRequests, "Ein Lebenslauf wird gerade gelesen. Versuch es gleich nochmals.")
		return
	}
	text, err := a.textleser().Text(r.Context(), typ, daten, voll)
	if err != nil {
		a.uploadFehler(w, err)
		return
	}
	kandidat := profil.Lesen(text)
	if kandidat.Name == "" && len(kandidat.Kenntnisse) == 0 && len(kandidat.Erfahrung) == 0 && kandidat.Angaben == (profil.Angaben{}) {
		fehler(w, http.StatusUnprocessableEntity, "Im Lebenslauf wurde nichts erkannt. Achte auf Überschriften wie «Kenntnisse» und «Berufserfahrung».")
		return
	}
	aktuell, _, err := a.aktuellesProfil(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	roh, _ := json.Marshal(kandidat)
	offen := len(profil.Unterschiede(aktuell, kandidat)) > 0
	if _, err := a.Store.LebenslaufAnlegen(r.Context(), typ, len(daten), rel, string(roh), offen); err != nil {
		a.intern(w, r, err)
		return
	}
	behalten = true
	a.standSenden(w, r)
}

// dateiLesen liest das Feld «datei» aus dem Body, nie mehr als MaxDatei Bytes.
// status != 0 heisst: abgelehnt, mit Text für den Nutzer.
func dateiLesen(w http.ResponseWriter, r *http.Request) (daten []byte, endung string, status int, meldung string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipart)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, "", http.StatusBadRequest, "Ungültige Eingabe"
	}
	for i := 0; i < 4; i++ { // mehr Teile sind kein Lebenslauf-Upload
		teil, err := mr.NextPart()
		if err != nil {
			break
		}
		if teil.FormName() != "datei" || teil.FileName() == "" {
			continue
		}
		daten, err = io.ReadAll(io.LimitReader(teil, profil.MaxDatei+1))
		var gross *http.MaxBytesError
		switch {
		case errors.As(err, &gross), len(daten) > profil.MaxDatei:
			return nil, "", http.StatusRequestEntityTooLarge, "Die Datei ist grösser als 2 MB."
		case err != nil:
			return nil, "", http.StatusBadRequest, "Die Datei kam nicht vollständig an."
		}
		// Nur die Endung, und nur zum Prüfen: der Name selbst wird nie verwendet.
		return daten, path.Ext(teil.FileName()), 0, ""
	}
	return nil, "", http.StatusBadRequest, "Im Feld «datei» fehlt die Datei."
}

func (a *API) uploadFehler(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, profil.ErrTyp):
		fehler(w, http.StatusUnsupportedMediaType, "Diese Datei geht nicht. Nimm ein PDF, Word-Dokument (.docx), Markdown oder Text.")
	default:
		// Auch ein Absturz des PDF-Lesers landet hier: die Ursache nennen wir dem Nutzer nicht.
		fehler(w, http.StatusUnprocessableEntity, "Datei nicht lesbar. Nimm ein PDF oder Word mit Text.")
	}
}

var lebenslaufTypen = map[string]string{
	profil.TypPDF:  "application/pdf",
	profil.TypDocx: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	profil.TypMD:   "text/plain; charset=utf-8",
	profil.TypTxt:  "text/plain; charset=utf-8",
}

// lebenslaufDatei liefert den zuletzt hochgeladenen Lebenslauf als Download.
func (a *API) lebenslaufDatei(w http.ResponseWriter, r *http.Request) {
	l, err := a.Store.LebenslaufNeuester(r.Context())
	if err != nil || a.DatenOrdner == "" {
		fehler(w, http.StatusNotFound, "Noch kein Lebenslauf hochgeladen")
		return
	}
	// Der Pfad steht in der Datenbank, die der Server selbst schreibt; trotzdem nie aus dem Ordner heraus (SR-24).
	basis := filepath.Join(a.DatenOrdner, lebenslaufOrdner)
	voll := filepath.Join(a.DatenOrdner, filepath.FromSlash(l.Datei))
	if rel, err := filepath.Rel(basis, voll); err != nil || strings.HasPrefix(rel, "..") {
		fehler(w, http.StatusNotFound, "Datei nicht gefunden")
		return
	}
	f, err := os.Open(voll)
	if err != nil {
		a.Log.Error("Lebenslauf-Datei fehlt", "fehler", err)
		fehler(w, http.StatusNotFound, "Datei nicht gefunden")
		return
	}
	defer f.Close()
	name := "Lebenslauf." + l.Typ
	w.Header().Set("Content-Type", lebenslaufTypen[l.Typ])
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, l.Erstellt, f)
}
