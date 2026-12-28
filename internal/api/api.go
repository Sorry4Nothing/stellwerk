// Paket api stellt die REST-Schnittstelle unter /api/v1 bereit. Der Vertrag
// steht in openapi.yaml im Hauptordner und muss mit diesem Paket übereinstimmen.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/geo"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Laufstarter startet Suchläufe («Jetzt suchen»). Umgesetzt im Scheduler.
type Laufstarter interface {
	// Starten sucht in einer Quelle (quelleID > 0) oder in allen aktiven (0).
	// Es kehrt zurück, sobald der Lauf angestossen ist, nicht erst, wenn er fertig ist.
	Starten(ctx context.Context, quelleID int64) error
	// Laeuft sagt, ob gerade ein Durchgang läuft. Das Dashboard dreht den Strahl der Karte nur dann.
	Laeuft() bool
}

// DossierDienst legt Dossiers ab und erzeugt Word und PDF. Umgesetzt in Paket dossier.
type DossierDienst interface {
	// TextAblegen speichert den JSON-Text als neue Version.
	TextAblegen(ctx context.Context, jobID int64, jsonText string) (model.Dossier, error)
	// Erzeugen macht aus einer Version Word und PDF.
	Erzeugen(ctx context.Context, jobID int64, version int) (model.Dossier, error)
	// Datei liefert den Pfad der Datei einer Version. format ist "docx" oder "pdf".
	Datei(ctx context.Context, jobID int64, version int, format string) (string, error)
	// Bewerbung baut die PDF aus Anschreiben, Lebenslauf und den gewählten Beilagen.
	Bewerbung(ctx context.Context, jobID int64, version int) (model.BewerbungPDF, error)
}

// Deps sind die Teile, die die API braucht. Fehlende optionale Teile (nil)
// führen zu «501 nicht eingerichtet» statt zu einem Absturz.
type Deps struct {
	Store           *store.Store
	Log             *slog.Logger
	Token           string // Pflicht bei Handler (>= 16 Zeichen), unbenutzt bei HandlerOhneAnmeldung
	Vorfilter       func(model.Job) (ergebnis, grund string)
	NeuPruefen      func(context.Context) // optional: wendet den Vorfilter auf alle Stellen im Status «gefunden» neu an (nach geänderten Einstellungen)
	Laeufe          Laufstarter
	Dossier         DossierDienst
	ProfilPfad      string    // Datei mit dem Suchprofil (Markdown), optional
	StammdatenPfad  string    // Datei mit den Stammdaten (Markdown), optional
	DatenOrdner     string    // Ablage für Dossiers und Lebensläufe (STELLWERK_DATEN), optional
	Textleser       Textleser // liest Text aus Lebensläufen; nil = Standard (siehe profilupload.go)
	Jetzt           func() time.Time
	MaxFehlversuche int                   // je IP und Minute, bevor 429 kommt; 0 = 10
	Einstellungen   *einstellungen.Dienst // nil = nur die Datenbank, ohne Vorgaben aus config.yaml
	Geo             *geo.Geocoder         // Adresse und Orte -> Koordinaten; nil = «501 nicht eingerichtet»
	APIPortAktiv    bool                  // läuft der API-Port für den MCP-Server? Nur zur Anzeige
	Ablage          AblageDienst          // eingebundener Ordner für Kopien und Beilagen; nil = nicht eingerichtet
	Versand         VersandDienst         // Bewerbungen per Mail; nil = nicht eingerichtet
	Bewertung       BewertungDienst       // lokales Modell für die Bewertung; nil = nicht eingerichtet
	Angaben         AngabenDienst         // eigene Angaben für Anschreiben und Lebenslauf; nil = nicht eingerichtet
	Anschreiben     AnschreibenDienst     // Anschreiben aus der eigenen Vorlage; nil = nicht eingerichtet
}

// API hängt alle Routen an einen Handler.
type API struct {
	Deps
	limit   *anmeldeLimit
	zugriff zugriffMerker

	dashboard bool // dieser Handler gehört zum Dashboard-Port
}

// Handler baut den Handler für alles unter /api/v1/ mit Token-Pflicht.
// Er ist für den API-Port des MCP-Servers gedacht (SR-12, SR-54).
func Handler(d Deps) (http.Handler, error) {
	if len(d.Token) < 16 {
		// Ohne langes Token startet nichts (fail secure, SR-54).
		return nil, errors.New("api: Token fehlt oder ist kürzer als 16 Zeichen")
	}
	a, err := neu(d)
	if err != nil {
		return nil, err
	}
	return sicherheitsKopfzeilen(a.anmelden(a.routen())), nil
}

// HandlerOhneAnmeldung baut dieselben Routen ohne Token. Nur für den
// Dashboard-Port, der ausschliesslich im Heimnetz oder über Tailscale
// erreichbar ist: dort ist das Netz die Zugangskontrolle, nicht ein Token.
// Nie auf einem Port freigeben, der aus dem Internet erreichbar ist.
func HandlerOhneAnmeldung(d Deps) (http.Handler, error) {
	a, err := neu(d)
	if err != nil {
		return nil, err
	}
	a.dashboard = true
	return sicherheitsKopfzeilen(a.routen()), nil
}

func neu(d Deps) (*API, error) {
	if d.Store == nil {
		return nil, errors.New("api: Store fehlt")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Jetzt == nil {
		d.Jetzt = time.Now
	}
	if d.MaxFehlversuche == 0 {
		d.MaxFehlversuche = 10
	}
	if d.Einstellungen == nil {
		d.Einstellungen = &einstellungen.Dienst{Store: d.Store, Log: d.Log}
	}
	return &API{Deps: d, limit: neuerLimit(d.MaxFehlversuche, time.Minute)}, nil
}

// routen hängt alle Routen an einen Mux, ohne Anmeldung.
func (a *API) routen() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/jobs", a.jobsListe)
	mux.HandleFunc("POST /api/v1/jobs", a.jobAnlegen)
	mux.HandleFunc("GET /api/v1/jobs/vorfilter", a.vorfilterLesen)
	mux.HandleFunc("GET /api/v1/jobs/zahlen", a.jobsZahlen)
	mux.HandleFunc("GET /api/v1/initiativ", a.initiativListe)
	mux.HandleFunc("GET /api/v1/jobs/{id}", a.jobLesen)
	mux.HandleFunc("PATCH /api/v1/jobs/{id}", a.jobAendern)
	mux.HandleFunc("PUT /api/v1/jobs/{id}/match", a.matchSetzen)
	mux.HandleFunc("PUT /api/v1/jobs/{id}/dossier-text", a.dossierText)
	mux.HandleFunc("POST /api/v1/jobs/{id}/dossier", a.dossierErzeugen)
	mux.HandleFunc("GET /api/v1/jobs/{id}/dossier/{version}/{format}", a.dossierDatei)
	mux.HandleFunc("GET /api/v1/applications", a.bewerbungen)
	mux.HandleFunc("GET /api/v1/sources", a.quellenListe)
	mux.HandleFunc("POST /api/v1/sources", a.quelleAnlegen)
	mux.HandleFunc("PATCH /api/v1/sources/{id}", a.quelleAendern)
	mux.HandleFunc("POST /api/v1/sources/{id}/resume", a.quelleFortsetzen)
	mux.HandleFunc("GET /api/v1/sources/{id}/runs", a.quelleLaeufe)
	mux.HandleFunc("POST /api/v1/runs", a.laufStarten)
	mux.HandleFunc("GET /api/v1/runs", a.laufStatus)
	mux.HandleFunc("GET /api/v1/firmen/fortschritt", a.firmenFortschritt)
	mux.HandleFunc("GET /api/v1/profile", a.profil)
	mux.HandleFunc("GET /api/v1/stammdaten", a.stammdaten)
	mux.HandleFunc("GET /api/v1/stats", a.statistik)
	mux.HandleFunc("GET /api/v1/profile/structured", a.profilStand)
	mux.HandleFunc("PUT /api/v1/profile/structured", a.profilSpeichern)
	mux.HandleFunc("POST /api/v1/profile/upload", a.lebenslaufHochladen)
	mux.HandleFunc("POST /api/v1/profile/apply", a.lebenslaufUebernehmen)
	mux.HandleFunc("GET /api/v1/profile/cv", a.lebenslaufDatei)
	mux.HandleFunc("GET /api/v1/settings", a.einstellungenLesen)
	mux.HandleFunc("PATCH /api/v1/settings", a.einstellungenAendern)
	mux.HandleFunc("GET /api/v1/map", a.karte)
	mux.HandleFunc("GET /api/v1/bewertung", a.bewertungLesen)
	mux.HandleFunc("GET /api/v1/ablage", a.ablageLesen)
	mux.HandleFunc("GET /api/v1/jobs/{id}/beilagen", a.beilagenLesen)
	mux.HandleFunc("PUT /api/v1/jobs/{id}/beilagen", a.nurDashboard(a.beilagenSetzen))
	mux.HandleFunc("POST /api/v1/jobs/{id}/bewerbung", a.nurDashboard(a.bewerbungBauen))
	mux.HandleFunc("GET /api/v1/versand", a.versandMonat)
	mux.HandleFunc("GET /api/v1/jobs/{id}/versand", a.mitVersand(a.versandDetail))
	// Prüfen, freigeben, planen, abbrechen und klären darf nur der Mensch im Dashboard.
	mux.HandleFunc("PUT /api/v1/jobs/{id}/versand", a.nurDashboard(a.mitVersand(a.versandGeprueft)))
	mux.HandleFunc("GET /api/v1/jobs/{id}/versand/datei", a.nurDashboard(a.mitVersand(a.versandDatei)))
	mux.HandleFunc("POST /api/v1/versand/freigabe", a.nurDashboard(a.versandFreigeben))
	mux.HandleFunc("POST /api/v1/jobs/{id}/versand/abbrechen", a.nurDashboard(a.mitVersand(a.versandAbbrechen)))
	mux.HandleFunc("POST /api/v1/jobs/{id}/versand/klaeren", a.nurDashboard(a.mitVersand(a.versandKlaeren)))
	mux.HandleFunc("POST /api/v1/jobs/{id}/formular/pruefen", a.nurDashboard(a.mitVersand(a.formularPruefen)))
	mux.HandleFunc("POST /api/v1/jobs/{id}/formular/geprueft", a.nurDashboard(a.mitVersand(a.formularGeprueft)))
	mux.HandleFunc("GET /api/v1/jobs/{id}/formular/bilder/{name}", a.nurDashboard(a.mitVersand(a.formularBild)))
	// Die eigenen Angaben sind persönlich: der MCP-Server darf sie weder lesen noch ändern.
	mux.HandleFunc("GET /api/v1/angaben", a.nurDashboard(a.mitAngaben(a.angabenLesen)))
	mux.HandleFunc("POST /api/v1/angaben/hochladen", a.nurDashboard(a.mitAngaben(a.angabenHochladen)))
	mux.HandleFunc("PUT /api/v1/angaben/lebenslauf", a.nurDashboard(a.mitAngaben(a.angabenLebenslauf)))
	mux.HandleFunc("PUT /api/v1/angaben/brief", a.nurDashboard(a.mitAngaben(a.angabenBrief)))
	mux.HandleFunc("GET /api/v1/angaben/foto", a.nurDashboard(a.mitAngaben(a.angabenFoto)))
	mux.HandleFunc("GET /api/v1/anschreiben", a.mitAnschreiben(a.anschreibenListe))
	mux.HandleFunc("GET /api/v1/jobs/{id}/anschreiben", a.mitAnschreiben(a.mitStelle(a.anschreibenAntwort)))
	// Der MCP-Server darf Einstieg und Firmensatz vorschlagen, sie durchlaufen dieselben Prüfungen. Freigeben nie.
	mux.HandleFunc("PUT /api/v1/jobs/{id}/anschreiben/teile", a.mitAnschreiben(a.mitStelle(a.anschreibenTeile)))
	mux.HandleFunc("PUT /api/v1/jobs/{id}/anschreiben", a.nurDashboard(a.mitAnschreiben(a.mitStelle(a.anschreibenAendern))))
	mux.HandleFunc("POST /api/v1/jobs/{id}/anschreiben/schreiben", a.nurDashboard(a.mitAnschreiben(a.mitStelle(a.anschreibenSchreiben))))
	mux.HandleFunc("POST /api/v1/jobs/{id}/anschreiben/freigeben", a.nurDashboard(a.mitAnschreiben(a.mitStelle(a.anschreibenFreigeben))))
	mux.HandleFunc("POST /api/v1/jobs/{id}/anschreiben/verwerfen", a.nurDashboard(a.mitAnschreiben(a.mitStelle(a.anschreibenVerwerfen))))
	mux.HandleFunc("PUT /api/v1/jobs/{id}/inserat-text", a.nurDashboard(a.mitAnschreiben(a.mitStelle(a.inseratText))))
	// Nachweis der Arbeitsbemühungen: lesen darf auch der MCP-Server, eintragen und abhaken nur der Mensch im Dashboard.
	mux.HandleFunc("GET /api/v1/nachweis", a.nachweisLesen)
	mux.HandleFunc("PUT /api/v1/jobs/{id}/nachweis/von-hand", a.nurDashboard(a.mitVersand(a.nachweisVonHand)))
	mux.HandleFunc("PUT /api/v1/jobs/{id}/nachweis/angaben", a.nurDashboard(a.mitVersand(a.nachweisErgaenzen)))
	mux.HandleFunc("PUT /api/v1/jobs/{id}/nachweis/zustand", a.nurDashboard(a.mitVersand(a.nachweisZustand)))
	// Alles andere unter /api/ ist ein sauberes 404 im selben JSON-Format.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fehler(w, http.StatusNotFound, "Route unbekannt") })

	return mux
}

const nurImDashboard = "Das geht nur im Dashboard"

// herkunft lehnt Anfragen ab, die eine fremde Webseite im Browser auslöst (CSRF): das Dashboard
// hat keine Anmeldung, darum zählt hier, woher die Anfrage kommt.
var herkunft = http.NewCrossOriginProtection()

// nurDashboard schützt Routen, die nur ein Mensch im Dashboard auslösen darf. Auf dem API-Port
// des MCP-Servers antworten sie immer mit 403, auch mit gültigem Token.
func (a *API) nurDashboard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.dashboard || herkunft.Check(r) != nil {
			fehler(w, http.StatusForbidden, nurImDashboard)
			return
		}
		next(w, r)
	}
}

// anmelden verlangt bei jeder Route ein gültiges Bearer-Token (deny by default, SR-12).
func (a *API) anmelden(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if !a.limit.erlaubt(ip) {
			fehler(w, http.StatusTooManyRequests, "Zu viele Versuche")
			return
		}
		auth := r.Header.Get("Authorization")
		tok, ok := strings.CutPrefix(auth, "Bearer ")
		// ConstantTimeCompare braucht gleich lange Eingaben nicht, vergleicht aber in fester Zeit.
		if !ok || subtle.ConstantTimeCompare([]byte(tok), []byte(a.Token)) != 1 {
			a.limit.fehlschlag(ip)
			a.Log.Warn("Anmeldung abgelehnt", "ip", ip, "pfad", r.URL.Path)
			w.Header().Set("WWW-Authenticate", `Bearer`)
			fehler(w, http.StatusUnauthorized, "Nicht angemeldet")
			return
		}
		a.zugriffMerken(r.Context())
		next.ServeHTTP(w, r)
	})
}

func sicherheitsKopfzeilen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// anmeldeLimit bremst falsche Tokens: höchstens max Fehlversuche je Zeitfenster und IP.
type anmeldeLimit struct {
	mu      sync.Mutex
	max     int
	fenster time.Duration
	stand   map[string]*versuche
}

type versuche struct {
	anzahl int
	start  time.Time
}

func neuerLimit(max int, fenster time.Duration) *anmeldeLimit {
	return &anmeldeLimit{max: max, fenster: fenster, stand: map[string]*versuche{}}
}

func (l *anmeldeLimit) erlaubt(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.stand[ip]
	if v == nil {
		return true
	}
	if time.Since(v.start) > l.fenster {
		delete(l.stand, ip)
		return true
	}
	return v.anzahl < l.max
}

func (l *anmeldeLimit) fehlschlag(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.stand[ip]
	if v == nil || time.Since(v.start) > l.fenster {
		l.stand[ip] = &versuche{anzahl: 1, start: time.Now()}
		return
	}
	v.anzahl++
}

// --- Hilfen für Handler ---

const maxBody = 1 << 20 // 1 MiB

func json200(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// fehler antwortet immer gleich aufgebaut und ohne interne Details (SR-51).
func fehler(w http.ResponseWriter, status int, text string) {
	json200(w, status, map[string]string{"fehler": text})
}

// lesen liest den JSON-Body streng: zu gross, unbekannte Felder oder
// mehrere Werte sind Fehler (verhindert Mass Assignment, SR-72).
func lesen(w http.ResponseWriter, r *http.Request, ziel any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(ziel); err != nil {
		fehler(w, http.StatusBadRequest, "Ungültige Eingabe")
		return false
	}
	if dec.More() {
		fehler(w, http.StatusBadRequest, "Ungültige Eingabe")
		return false
	}
	return true
}

// intern meldet einen Serverfehler: Details ins Log, nichts davon zum Client.
func (a *API) intern(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNichtGefunden) {
		fehler(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	a.Log.Error("Anfrage fehlgeschlagen", "pfad", r.URL.Path, "fehler", err)
	fehler(w, http.StatusInternalServerError, "Interner Fehler")
}
