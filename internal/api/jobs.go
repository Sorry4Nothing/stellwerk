package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// jobDetail ist die Stelle samt Verlauf und Dossier-Versionen.
type jobDetail struct {
	model.Job
	Verlauf  []model.Verlauf `json:"verlauf"`
	Dossiers []model.Dossier `json:"dossiers"`
}

func idAusPfad(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// jobFilterAus liest den Filter aus der Adresse. meldung ist leer, wenn er gültig ist.
func jobFilterAus(q url.Values) (f store.JobFilter, meldung string) {
	f = store.JobFilter{
		Suche:      q.Get("suche"),
		Vorfilter:  q.Get("vorfilter"),
		NurOffen:   q.Get("offen") == "1",
		OhneAus:    q.Get("ohne_aus") == "1",
		Firma:      q.Get("firma"),
		Vorbehalt:  q.Get("vorbehalt"),
		Sortierung: q.Get("sortierung"),
	}
	if f.Vorfilter != "" && f.Vorfilter != model.VorfilterOK && f.Vorfilter != model.VorfilterVorbehalt && f.Vorfilter != model.VorfilterAus {
		return f, "Ungültiger Vorfilter"
	}
	if f.Vorbehalt != "" && f.Vorbehalt != "nur" && f.Vorbehalt != "ohne" {
		return f, "Ungültiger Vorbehalt"
	}
	var ok bool
	if f.Bewertet, ok = jaNein(q.Get("bewertet")); !ok {
		return f, "bewertet muss ja oder nein sein"
	}
	if f.Vermittler, ok = jaNein(q.Get("vermittler")); !ok {
		return f, "vermittler muss ja oder nein sein"
	}
	for _, s := range strings.Split(q.Get("status"), ",") {
		if s == "" {
			continue
		}
		if !model.Status(s).Gueltig() {
			return f, "Ungültiger Status"
		}
		f.Status = append(f.Status, model.Status(s))
	}
	if v := q.Get("min_match"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			return f, "Ungültiger min_match"
		}
		f.MinMatch = &n
	}
	if v := q.Get("pensum"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			return f, "Ungültiges Pensum"
		}
		f.PensumAb = n
	}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	return f, ""
}

// jaNein: leer heisst «nicht filtern» (nil).
func jaNein(s string) (*bool, bool) {
	ja := s == "ja"
	switch s {
	case "":
		return nil, true
	case "ja", "nein":
		return &ja, true
	}
	return nil, false
}

func (a *API) jobsListe(w http.ResponseWriter, r *http.Request) {
	f, meldung := jobFilterAus(r.URL.Query())
	if meldung != "" {
		fehler(w, http.StatusBadRequest, meldung)
		return
	}
	gesamt, err := a.Store.JobsZaehlen(r.Context(), f)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	jobs, err := a.Store.Jobs(r.Context(), f)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	if err := a.Store.HerkunftSetzen(r.Context(), jobs); err != nil {
		a.intern(w, r, err)
		return
	}
	// Die Antwort bleibt ein Array (der MCP-Server liest es), darum steht die Trefferzahl im Header.
	w.Header().Set("X-Gesamt", strconv.Itoa(gesamt))
	json200(w, http.StatusOK, jobs)
}

// jobsZahlen: die Zahlen über der Liste, die Firmen für den Filter und wie viele Stellen seit «seit» dazukamen.
func (a *API) jobsZahlen(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, meldung := jobFilterAus(q)
	if meldung != "" {
		fehler(w, http.StatusBadRequest, meldung)
		return
	}
	antwort := struct {
		store.JobZahlen
		Stand time.Time `json:"stand"`
		Neu   int       `json:"neu"`
	}{Stand: a.Store.Jetzt().UTC().Truncate(time.Second)}
	var err error
	if v := q.Get("seit"); v != "" {
		if f.Seit, err = time.Parse(time.RFC3339, v); err != nil {
			fehler(w, http.StatusBadRequest, "seit muss ein Zeitpunkt nach RFC 3339 sein")
			return
		}
		if antwort.Neu, err = a.Store.JobsZaehlen(r.Context(), f); err != nil {
			a.intern(w, r, err)
			return
		}
		f.Seit = time.Time{}
	}
	f.Bewertet, f.MinMatch = nil, nil // die Reiter zählen beide Seiten
	if antwort.JobZahlen, err = a.Store.Zahlen(r.Context(), f); err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, antwort)
}

func (a *API) initiativListe(w http.ResponseWriter, r *http.Request) {
	liste, err := a.Store.InitiativListe(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, liste)
}

// stelleEingabe ist der Body von POST /jobs. Nur diese Felder sind erlaubt.
type stelleEingabe struct {
	Titel         string `json:"titel"`
	Firma         string `json:"firma"`
	IstVermittler bool   `json:"ist_vermittler"`
	Ort           string `json:"ort"`
	PensumMin     int    `json:"pensum_min"`
	PensumMax     int    `json:"pensum_max"`
	Text          string `json:"text"`
	Kontakt       string `json:"kontakt"`
	Bewerbungsweg string `json:"bewerbungsweg"`
	URL           string `json:"url"`
}

func (e stelleEingabe) pruefen() string {
	switch {
	case strings.TrimSpace(e.Titel) == "":
		return "Titel fehlt"
	case utf8.RuneCountInString(e.Titel) > 300, utf8.RuneCountInString(e.Firma) > 200, utf8.RuneCountInString(e.Ort) > 200,
		utf8.RuneCountInString(e.Kontakt) > 500, utf8.RuneCountInString(e.Bewerbungsweg) > 500:
		return "Eingabe zu lang"
	case utf8.RuneCountInString(e.Text) > 100_000:
		return "Text zu lang"
	case e.PensumMin < 0 || e.PensumMax < 0 || e.PensumMin > 100 || e.PensumMax > 100 || (e.PensumMax != 0 && e.PensumMin > e.PensumMax):
		return "Pensum ungültig"
	case e.URL != "" && !httpURL(e.URL):
		return "Adresse muss mit http:// oder https:// beginnen"
	}
	return ""
}

func httpURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (a *API) jobAnlegen(w http.ResponseWriter, r *http.Request) {
	var e stelleEingabe
	if !lesen(w, r, &e) {
		return
	}
	if msg := e.pruefen(); msg != "" {
		fehler(w, http.StatusUnprocessableEntity, msg)
		return
	}
	job, neu, err := a.Store.StelleSpeichern(r.Context(), model.NeueStelle{
		Titel: strings.TrimSpace(e.Titel), Firma: strings.TrimSpace(e.Firma), IstVermittler: e.IstVermittler,
		Ort: strings.TrimSpace(e.Ort), PensumMin: e.PensumMin, PensumMax: e.PensumMax, Text: e.Text, TextRang: model.TextRangZusammenfassung,
		Kontakt: e.Kontakt, Bewerbungsweg: e.Bewerbungsweg, URL: e.URL,
	})
	if err != nil {
		a.intern(w, r, err)
		return
	}
	if neu && a.Vorfilter != nil {
		ergebnis, grund := a.Vorfilter(job)
		if err := a.Store.VorfilterSetzen(r.Context(), job.ID, ergebnis, grund); err != nil {
			a.intern(w, r, err)
			return
		}
		job.Vorfilter, job.VorfilterGrund = ergebnis, grund
	}
	if !neu && a.Vorfilter != nil && job.Status == model.StatusGefunden {
		// Bekannte Stelle: ein nachgetragener Text oder ein wieder offenes Inserat kann das Ergebnis ändern.
		if _, err := vorfilter.Anwenden(r.Context(), a.Store, a.Vorfilter, job); err != nil {
			a.intern(w, r, err)
			return
		}
		if job, err = a.Store.Job(r.Context(), job.ID); err != nil {
			a.intern(w, r, err)
			return
		}
	}
	status := http.StatusOK // bekannte Stelle: ein Fundort kam dazu
	if neu {
		status = http.StatusCreated
	}
	json200(w, status, job)
}

func (a *API) jobLesen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	job, err := a.Store.Job(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	verlauf, err := a.Store.Verlauf(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	dossiers, err := a.Store.Dossiers(r.Context(), id)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, jobDetail{Job: job, Verlauf: verlauf, Dossiers: dossiers})
}

// jobPatch sind die Felder, die ein Mensch (oder Claude) ändern darf.
type jobPatch struct {
	Status        *model.Status `json:"status"`
	StatusNotiz   string        `json:"status_notiz"`
	Notizen       *string       `json:"notizen"`
	Kontakt       *string       `json:"kontakt"`
	Bewerbungsweg *string       `json:"bewerbungsweg"`
	Text          *string       `json:"text"` // Rang 1: ersetzt nur schwächeren oder fehlenden Text
	BeworbenAm    *time.Time    `json:"beworben_am"`
	AntwortAm     *time.Time    `json:"antwort_am"`
	GespraechAm   *time.Time    `json:"gespraech_am"`
	GespraechOrt  *string       `json:"gespraech_ort"`
	Abgelaufen    *bool         `json:"abgelaufen"`
}

func (a *API) jobAendern(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var p jobPatch
	if !lesen(w, r, &p) {
		return
	}
	if p.Status != nil && !p.Status.Gueltig() {
		fehler(w, http.StatusUnprocessableEntity, "Ungültiger Status")
		return
	}
	for _, s := range []*string{p.Notizen, p.Kontakt, p.Bewerbungsweg, p.GespraechOrt} {
		if s != nil && utf8.RuneCountInString(*s) > 20_000 {
			fehler(w, http.StatusUnprocessableEntity, "Eingabe zu lang")
			return
		}
	}
	if p.Text != nil && utf8.RuneCountInString(*p.Text) > 100_000 {
		fehler(w, http.StatusUnprocessableEntity, "Text zu lang")
		return
	}
	// Ein Bewerbungsdatum in der Zukunft ist ein Tippfehler (die Oberfläche zeigt «Datum liegt in der Zukunft»).
	if p.BeworbenAm != nil && p.BeworbenAm.After(a.Jetzt().Add(24*time.Hour)) {
		fehler(w, http.StatusUnprocessableEntity, "Bewerbungsdatum liegt in der Zukunft")
		return
	}
	if _, err := a.Store.Job(r.Context(), id); err != nil {
		a.intern(w, r, err)
		return
	}
	err := a.Store.JobAendern(r.Context(), id, store.JobAenderung{
		Notizen: p.Notizen, Kontakt: p.Kontakt, Bewerbungsweg: p.Bewerbungsweg, Text: p.Text,
		BeworbenAm: p.BeworbenAm, AntwortAm: p.AntwortAm, GespraechAm: p.GespraechAm, GespraechOrt: p.GespraechOrt,
	})
	if err == nil && p.Abgelaufen != nil {
		err = a.Store.AbgelaufenSetzen(r.Context(), id, *p.Abgelaufen)
	}
	if err == nil && p.Status != nil {
		err = a.Store.StatusSetzen(r.Context(), id, *p.Status, p.StatusNotiz)
	}
	if err == nil && p.Text != nil && a.Vorfilter != nil {
		// Ein nachgetragener Text kann das Ergebnis des Vorfilters ändern.
		var job model.Job
		if job, err = a.Store.Job(r.Context(), id); err == nil && job.Status == model.StatusGefunden {
			_, err = vorfilter.Anwenden(r.Context(), a.Store, a.Vorfilter, job)
		}
	}
	if err != nil {
		a.intern(w, r, err)
		return
	}
	a.jobLesen(w, r)
}

type matchEingabe struct {
	Match int    `json:"match"`
	Passt string `json:"passt"`
	Fehlt string `json:"fehlt"`
}

func (a *API) matchSetzen(w http.ResponseWriter, r *http.Request) {
	id, ok := idAusPfad(r)
	if !ok {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	var m matchEingabe
	if !lesen(w, r, &m) {
		return
	}
	if m.Match < 0 || m.Match > 100 || utf8.RuneCountInString(m.Passt) > 5000 || utf8.RuneCountInString(m.Fehlt) > 5000 {
		fehler(w, http.StatusUnprocessableEntity, "Eingabe ungültig")
		return
	}
	if err := a.Store.MatchSetzen(r.Context(), id, m.Match, m.Passt, m.Fehlt); err != nil {
		a.intern(w, r, err)
		return
	}
	a.jobLesen(w, r)
}
