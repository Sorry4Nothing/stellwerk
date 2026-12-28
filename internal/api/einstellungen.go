package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/geo"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// Grenzen der Eingaben (SR-72: jede Eingabe wird geprüft).
const (
	maxAdresse         = 200
	maxStichwoerter    = 30
	maxStichwortLaenge = 40
	maxZeiten          = 8
	maxUmkreisKm       = 100
)

// zugriffMerker schreibt den Zeitpunkt des letzten Zugriffs über den API-Port
// höchstens einmal pro Minute in die Datenbank.
type zugriffMerker struct {
	mu      sync.Mutex
	letzter time.Time
}

func (a *API) zugriffMerken(ctx context.Context) {
	a.zugriff.mu.Lock()
	jetzt := a.Jetzt()
	if jetzt.Sub(a.zugriff.letzter) < time.Minute {
		a.zugriff.mu.Unlock()
		return
	}
	a.zugriff.letzter = jetzt
	a.zugriff.mu.Unlock()
	wert, _ := json.Marshal(jetzt.UTC().Format(time.RFC3339))
	if err := a.Store.EinstellungenSchreiben(ctx, map[string]string{einstellungen.KeyClaude: string(wert)}); err != nil {
		a.Log.Error("Zugriff merken", "fehler", err)
	}
}

type claudeStatus struct {
	PortAktiv bool       `json:"port_aktiv"` // läuft der API-Port, über den der MCP-Server zugreift?
	Zuletzt   *time.Time `json:"zuletzt"`    // letzter Zugriff über diesen Port
}

type einstellungenAntwort struct {
	model.Einstellungen
	Claude claudeStatus `json:"claude"`
}

func (a *API) antwortEinstellungen(r *http.Request) (einstellungenAntwort, error) {
	e, err := a.Einstellungen.Lesen(r.Context())
	if err != nil {
		return einstellungenAntwort{}, err
	}
	if e.Stichwoerter == nil {
		e.Stichwoerter = []string{}
	}
	if e.Suche.Zeiten == nil {
		e.Suche.Zeiten = []string{}
	}
	if e.Floskeln == nil {
		e.Floskeln = []string{}
	}
	if e.Sperrwoerter == nil {
		e.Sperrwoerter = []string{}
	}
	if e.BeilagenStandard == nil {
		e.BeilagenStandard = []string{}
	}
	out := einstellungenAntwort{Einstellungen: e, Claude: claudeStatus{PortAktiv: a.APIPortAktiv}}
	roh, err := a.Store.EinstellungenLesen(r.Context())
	if err != nil {
		return out, err
	}
	var s string
	if json.Unmarshal([]byte(roh[einstellungen.KeyClaude]), &s) == nil {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			out.Claude.Zuletzt = &t
		}
	}
	return out, nil
}

func (a *API) einstellungenLesen(w http.ResponseWriter, r *http.Request) {
	out, err := a.antwortEinstellungen(r)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, out)
}

// einstellungenPatch: jedes Feld ist optional, es ändert sich nur, was dabei ist.
type einstellungenPatch struct {
	Adresse      *string   `json:"adresse"`
	UmkreisKm    *int      `json:"umkreis_km"`
	Stichwoerter *[]string `json:"stichwoerter"`
	PensumMin    *int      `json:"pensum_min"`
	StartDatum   *string   `json:"start_datum"`
	Beilagen     *[]string `json:"beilagen_standard"`
	Monatsziel   *int      `json:"monatsziel"`
	DossiersAb   *int      `json:"dossiers_ab_match"`
	Floskeln     *[]string `json:"floskeln"`
	Sperrwoerter *[]string `json:"sperrwoerter"`
	Nachweis     *bool     `json:"nachweis"`
	Suche        *struct {
		Aktiv  *bool     `json:"aktiv"`
		Zeiten *[]string `json:"zeiten"`
	} `json:"suche"`
}

func (a *API) einstellungenAendern(w http.ResponseWriter, r *http.Request) {
	var p einstellungenPatch
	if !lesen(w, r, &p) {
		return
	}
	aktuell, err := a.Einstellungen.Lesen(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	werte := map[string]string{}
	setze := func(key string, v any) {
		b, _ := json.Marshal(v)
		werte[key] = string(b)
	}

	if p.UmkreisKm != nil {
		if *p.UmkreisKm < 1 || *p.UmkreisKm > maxUmkreisKm {
			fehler(w, http.StatusUnprocessableEntity, "Umkreis muss zwischen 1 und 100 km liegen")
			return
		}
		setze(einstellungen.KeyUmkreis, *p.UmkreisKm)
	}
	if p.Stichwoerter != nil {
		liste, msg := stichwoerterPruefen(*p.Stichwoerter)
		if msg != "" {
			fehler(w, http.StatusUnprocessableEntity, msg)
			return
		}
		setze(einstellungen.KeyStichwoerter, liste)
	}
	if p.PensumMin != nil {
		if !slices.Contains([]int{0, 60, 80, 100}, *p.PensumMin) {
			fehler(w, http.StatusUnprocessableEntity, "Pensum muss 0, 60, 80 oder 100 sein")
			return
		}
		setze(einstellungen.KeyPensum, *p.PensumMin)
	}
	if p.StartDatum != nil {
		d := strings.TrimSpace(*p.StartDatum)
		if _, err := time.Parse("2006-01-02", d); d != "" && err != nil {
			fehler(w, http.StatusUnprocessableEntity, "Datum ungültig, erwartet JJJJ-MM-TT")
			return
		}
		setze(einstellungen.KeyStartDatum, d)
	}
	if p.Suche != nil {
		aktiv, zeiten := aktuell.Suche.Aktiv, aktuell.Suche.Zeiten
		if p.Suche.Aktiv != nil {
			aktiv = *p.Suche.Aktiv
		}
		if p.Suche.Zeiten != nil {
			var msg string
			if zeiten, msg = zeitenPruefen(*p.Suche.Zeiten); msg != "" {
				fehler(w, http.StatusUnprocessableEntity, msg)
				return
			}
		}
		if aktiv && len(zeiten) == 0 {
			fehler(w, http.StatusUnprocessableEntity, "Für die tägliche Suche braucht es mindestens eine Uhrzeit")
			return
		}
		setze(einstellungen.KeySucheAktiv, aktiv)
		setze(einstellungen.KeySucheZeiten, zeiten)
	}

	if p.Monatsziel != nil {
		if *p.Monatsziel < 0 || *p.Monatsziel > 100 {
			fehler(w, http.StatusUnprocessableEntity, "Das Monatsziel muss zwischen 0 und 100 liegen")
			return
		}
		setze(einstellungen.KeyMonatsziel, *p.Monatsziel)
	}
	if (p.DossiersAb != nil || p.Floskeln != nil || p.Sperrwoerter != nil) && !a.dashboard { // die Regeln für das Anschreiben setzt nur der Mensch
		fehler(w, http.StatusForbidden, nurImDashboard)
		return
	}
	if p.DossiersAb != nil {
		if *p.DossiersAb < 0 || *p.DossiersAb > 100 {
			fehler(w, http.StatusUnprocessableEntity, "Der Match für Dossiers muss zwischen 0 (aus) und 100 liegen")
			return
		}
		setze(einstellungen.KeyDossiersAb, *p.DossiersAb)
	}
	for _, l := range []struct {
		key  string
		neu  *[]string
		name string
	}{{einstellungen.KeyFloskeln, p.Floskeln, "Floskeln"}, {einstellungen.KeySperrwoerter, p.Sperrwoerter, "Sperrwörter"}} {
		if l.neu == nil {
			continue
		}
		liste, msg := wortlistePruefen(*l.neu, l.name)
		if msg != "" {
			fehler(w, http.StatusUnprocessableEntity, msg)
			return
		}
		setze(l.key, liste)
	}
	if p.Nachweis != nil {
		if !a.dashboard {
			fehler(w, http.StatusForbidden, nurImDashboard)
			return
		}
		setze(einstellungen.KeyNachweis, *p.Nachweis)
	}
	if p.Beilagen != nil {
		if !a.dashboard { // was an eine Bewerbung kommt, wählt nur der Mensch im Dashboard
			fehler(w, http.StatusForbidden, nurImDashboard)
			return
		}
		if len(*p.Beilagen) > 0 && !a.beilagenGueltig(w, r, *p.Beilagen) {
			return
		}
		setze(einstellungen.KeyBeilagen, *p.Beilagen)
	}

	// Die Adresse zuletzt: erst wenn alles andere stimmt, geht sie einmal an Nominatim.
	if p.Adresse != nil {
		adresse := strings.TrimSpace(*p.Adresse)
		if utf8.RuneCountInString(adresse) > maxAdresse || slices.ContainsFunc([]rune(adresse), unicode.IsControl) ||
			(adresse != "" && utf8.RuneCountInString(adresse) < 3) {
			fehler(w, http.StatusUnprocessableEntity, "Adresse ungültig")
			return
		}
		if adresse != aktuell.Adresse || (adresse != "" && aktuell.Zuhause == nil) {
			var punkt *model.Punkt
			if adresse != "" {
				if a.Geo == nil {
					fehler(w, http.StatusNotImplemented, "Adresssuche ist nicht eingerichtet")
					return
				}
				pt, err := a.Geo.Suchen(r.Context(), adresse)
				switch {
				case errors.Is(err, geo.ErrNichtGefunden):
					fehler(w, http.StatusUnprocessableEntity, "Adresse nicht gefunden")
					return
				case errors.Is(err, geo.ErrNichtErreichbar):
					fehler(w, http.StatusBadGateway, "Der Adressdienst ist nicht erreichbar. Versuch es später nochmals.")
					return
				case err != nil:
					a.intern(w, r, err) // ohne die Adresse im Log
					return
				}
				punkt = &pt
			}
			setze(einstellungen.KeyAdresse, adresse)
			setze(einstellungen.KeyZuhause, punkt)
		}
	}

	if len(werte) > 0 {
		if err := a.Store.EinstellungenSchreiben(r.Context(), werte); err != nil {
			a.intern(w, r, err)
			return
		}
		if a.NeuPruefen != nil {
			a.NeuPruefen(context.WithoutCancel(r.Context()))
		}
	}
	out, err := a.antwortEinstellungen(r)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, out)
}

// stichwoerterPruefen räumt die Liste auf (Leerraum, doppelte Einträge) und prüft die Grenzen.
func stichwoerterPruefen(in []string) ([]string, string) {
	if len(in) > maxStichwoerter {
		return nil, "Zu viele Stichwörter (höchstens 30)"
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		suchwort := strings.TrimSpace(strings.TrimPrefix(s, "-"))
		switch {
		case suchwort == "":
			return nil, "Ein Stichwort darf nicht leer sein"
		case utf8.RuneCountInString(s) > maxStichwortLaenge:
			return nil, "Ein Stichwort ist zu lang (höchstens 40 Zeichen)"
		case slices.ContainsFunc([]rune(s), unicode.IsControl):
			return nil, "Stichwort enthält ungültige Zeichen"
		}
		if !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, s) }) {
			out = append(out, s)
		}
	}
	return out, ""
}

// wortlistePruefen säubert die Listen für das Anschreiben: höchstens 200 Einträge mit je 80 Zeichen, ohne Doppelte.
func wortlistePruefen(in []string, name string) ([]string, string) {
	out := []string{}
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, s) }) {
			continue
		}
		if len(out) == 200 || utf8.RuneCountInString(s) > 80 || strings.ContainsFunc(s, unicode.IsControl) {
			return nil, name + ": höchstens 200 Einträge mit je 80 Zeichen"
		}
		out = append(out, s)
	}
	return out, ""
}

// zeitenPruefen erwartet «HH:MM», entfernt doppelte und sortiert.
func zeitenPruefen(in []string) ([]string, string) {
	if len(in) > maxZeiten {
		return nil, "Zu viele Uhrzeiten (höchstens 8)"
	}
	out := make([]string, 0, len(in))
	for _, z := range in {
		if _, err := time.Parse("15:04", z); err != nil || len(z) != 5 {
			return nil, "Uhrzeit ungültig, erwartet HH:MM"
		}
		if !slices.Contains(out, z) {
			out = append(out, z)
		}
	}
	slices.Sort(out)
	return out, ""
}

// --- Karte ---

type karteTreffer struct {
	ID              int64        `json:"id"`
	Titel           string       `json:"titel"`
	Firma           string       `json:"firma"`
	Ort             string       `json:"ort"`
	Match           *int         `json:"match"` // null = noch nicht bewertet
	Passt           string       `json:"passt"`
	Fehlt           string       `json:"fehlt"`
	Status          model.Status `json:"status"`
	ErstmalsGesehen time.Time    `json:"erstmals_gesehen"`
	Lat             *float64     `json:"lat"` // null = Ort unbekannt oder noch nicht gefunden
	Lon             *float64     `json:"lon"`
	DistanzKm       *float64     `json:"distanz_km"` // Luftlinie zum Zuhause
	Stichwort       bool         `json:"stichwort"`  // passt zu den Stichwörtern (false: nur wegen ihnen ausgeblendet)
	Vorfilter       string       `json:"vorfilter"`  // Urteil des Vorfilters nach den heutigen Regeln: ok, vorbehalt oder aus (aus nur wegen der Stichwörter)
	VorfilterGrund  string       `json:"vorfilter_grund"`

	IstVermittler bool             `json:"ist_vermittler"`
	TextSuche     string           `json:"text_suche"` // wie bei Job: "" mit Text, sonst "laeuft" oder "nicht_gefunden"
	Quellen       []model.Herkunft `json:"quellen,omitempty"`
}

type karteAntwort struct {
	Zuhause       *model.Punkt   `json:"zuhause"`
	UmkreisKm     int            `json:"umkreis_km"`
	OrtungenOffen int            `json:"ortungen_offen"` // Orte, die noch nachgeschlagen werden: später nochmals fragen
	Treffer       []karteTreffer `json:"treffer"`
}

// ortText nimmt den ersten Ort aus «Musterstadt, Beispieldorf» oder «Beispieldorf ZH / Musterstadt».
// shortcut: nur der erste Ort zählt, bei Stellen mit mehreren Standorten wäre ein Punkt je Ort genauer.
func ortText(ort string) string {
	if i := strings.IndexAny(ort, ",/(;"); i >= 0 {
		ort = ort[:i]
	}
	return strings.TrimSpace(ort)
}

func (a *API) karte(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	e, regeln, err := a.Einstellungen.Regeln(ctx)
	if err != nil {
		a.intern(w, r, err)
		return
	}
	out := karteAntwort{Zuhause: e.Zuhause, UmkreisKm: e.UmkreisKm, Treffer: []karteTreffer{}}
	if e.Zuhause == nil {
		json200(w, http.StatusOK, out)
		return
	}
	jobs, err := a.Store.Jobs(ctx, store.JobFilter{Status: []model.Status{model.StatusGefunden, model.StatusDossierBereit}, NurOffen: true, Alle: true})
	if err != nil {
		a.intern(w, r, err)
		return
	}
	if err := a.Store.HerkunftSetzen(ctx, jobs); err != nil {
		a.intern(w, r, err)
		return
	}
	ohneStichwoerter := regeln
	ohneStichwoerter.Stichworte, ohneStichwoerter.KoTitel = nil, nil

	offen := map[string]bool{}
	orte := map[string]struct {
		p       *model.Punkt
		bekannt bool
		err     error
	}{}
	for _, j := range jobs {
		// Die Regeln gelten live: eine Änderung der Stichwörter wirkt sofort auf alte Stellen.
		if erg, _ := vorfilter.Pruefen(ohneStichwoerter, j); erg == model.VorfilterAus {
			continue
		}
		erg, grund := vorfilter.Pruefen(regeln, j)
		t := karteTreffer{
			ID: j.ID, Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, Match: j.Match, Passt: j.Passt, Fehlt: j.Fehlt,
			Status: j.Status, ErstmalsGesehen: j.ErstmalsGesehen, Stichwort: erg == model.VorfilterOK || (erg == model.VorfilterVorbehalt && vorfilter.Art(grund) == vorfilter.ArtPensum),
			Vorfilter: erg, VorfilterGrund: grund, IstVermittler: j.IstVermittler, TextSuche: j.TextSuche, Quellen: j.Quellen,
		}
		if text := ortText(j.Ort); text != "" && a.Geo != nil {
			o, schon := orte[text]
			if !schon { // viele Stellen teilen sich einen Ort
				o.p, o.bekannt, o.err = a.Geo.Zwischengespeichert(ctx, text)
				orte[text] = o
			}
			p, bekannt, err := o.p, o.bekannt, o.err
			switch {
			case err != nil:
				a.intern(w, r, err)
				return
			case !bekannt:
				a.Geo.Vormerken(text)
				offen[strings.ToLower(text)] = true
			case p != nil:
				d := math.Round(geo.Entfernung(*e.Zuhause, *p)*10) / 10
				if d > maxUmkreisKm {
					continue
				}
				t.Lat, t.Lon, t.DistanzKm = &p.Lat, &p.Lon, &d
			}
		}
		out.Treffer = append(out.Treffer, t)
	}
	out.OrtungenOffen = len(offen)
	json200(w, http.StatusOK, out)
}
