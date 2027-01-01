package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const testToken = "test-token-mit-mindestens-16-zeichen"

type testUmgebung struct {
	t     *testing.T
	h     http.Handler
	store *store.Store
}

func neueUmgebung(t *testing.T, mod func(*Deps)) *testUmgebung {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	deps := Deps{Store: st, Token: testToken, MaxFehlversuche: 1000, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if mod != nil {
		mod(&deps)
	}
	h, err := Handler(deps)
	if err != nil {
		t.Fatal(err)
	}
	return &testUmgebung{t: t, h: h, store: st}
}

// anfrage schickt eine Anfrage mit gültigem Token.
func (u *testUmgebung) anfrage(methode, pfad, body string) *httptest.ResponseRecorder {
	u.t.Helper()
	r := httptest.NewRequest(methode, pfad, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	u.h.ServeHTTP(rec, r)
	return rec
}

func lies[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	b, _ := io.ReadAll(rec.Body)
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("keine gültige Antwort (%d): %s", rec.Code, b)
	}
	return v
}

func TestHandlerBrauchtLangesToken(t *testing.T) {
	if _, err := Handler(Deps{Store: &store.Store{}, Token: "kurz"}); err == nil {
		t.Fatal("kurzes Token müsste abgelehnt werden")
	}
}

func TestJedeRouteBrauchtToken(t *testing.T) {
	u := neueUmgebung(t, nil)
	routen := []struct{ m, p string }{
		{"GET", "/api/v1/jobs"}, {"POST", "/api/v1/jobs"}, {"GET", "/api/v1/jobs/1"}, {"PATCH", "/api/v1/jobs/1"},
		{"PUT", "/api/v1/jobs/1/match"}, {"PUT", "/api/v1/jobs/1/dossier-text"}, {"POST", "/api/v1/jobs/1/dossier"},
		{"GET", "/api/v1/jobs/1/dossier/1/pdf"}, {"GET", "/api/v1/applications"}, {"GET", "/api/v1/sources"},
		{"POST", "/api/v1/sources"}, {"PATCH", "/api/v1/sources/1"}, {"POST", "/api/v1/sources/1/resume"},
		{"GET", "/api/v1/sources/1/runs"}, {"POST", "/api/v1/runs"}, {"GET", "/api/v1/runs"}, {"GET", "/api/v1/firmen/fortschritt"}, {"GET", "/api/v1/profile"},
		{"GET", "/api/v1/ablage"}, {"GET", "/api/v1/jobs/1/beilagen"}, {"PUT", "/api/v1/jobs/1/beilagen"}, {"POST", "/api/v1/jobs/1/bewerbung"},
		{"GET", "/api/v1/versand"}, {"GET", "/api/v1/jobs/1/versand"}, {"PUT", "/api/v1/jobs/1/versand"}, {"GET", "/api/v1/jobs/1/versand/datei"},
		{"POST", "/api/v1/versand/freigabe"}, {"POST", "/api/v1/jobs/1/versand/abbrechen"}, {"POST", "/api/v1/jobs/1/versand/klaeren"},
		{"GET", "/api/v1/nachweis"}, {"PUT", "/api/v1/jobs/1/nachweis/von-hand"}, {"PUT", "/api/v1/jobs/1/nachweis/angaben"}, {"PUT", "/api/v1/jobs/1/nachweis/zustand"},
		{"GET", "/api/v1/stammdaten"}, {"GET", "/api/v1/bewertung"}, {"GET", "/api/v1/gibt-es-nicht"},
	}
	for _, r := range routen {
		for name, auth := range map[string]string{"ohne": "", "falsch": "Bearer falsch"} {
			req := httptest.NewRequest(r.m, r.p, nil)
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			rec := httptest.NewRecorder()
			u.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s (%s Token): erwartet 401, bekam %d", r.m, r.p, name, rec.Code)
			}
		}
	}
}

func TestHandlerOhneAnmeldung(t *testing.T) {
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	// Kein Token nötig: der Dashboard-Port ist nur im Heimnetz erreichbar.
	h, err := HandlerOhneAnmeldung(Deps{Store: store.New(d), Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	for pfad, erwartet := range map[string]int{
		"/api/v1/jobs":          http.StatusOK,
		"/api/v1/sources":       http.StatusOK,
		"/api/v1/applications":  http.StatusOK,
		"/api/v1/gibt-es-nicht": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", pfad, nil))
		if rec.Code != erwartet {
			t.Errorf("%s: erwartet %d, bekam %d", pfad, erwartet, rec.Code)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: Sicherheitskopfzeilen fehlen", pfad)
		}
	}
	if _, err := HandlerOhneAnmeldung(Deps{}); err == nil {
		t.Error("ohne Store müsste ein Fehler kommen")
	}
}

func TestFehlversuchBremse(t *testing.T) {
	u := neueUmgebung(t, func(d *Deps) { d.MaxFehlversuche = 10 })
	var letzter int
	for i := 0; i < 12; i++ {
		req := httptest.NewRequest("GET", "/api/v1/jobs", nil)
		req.Header.Set("Authorization", "Bearer falsch")
		rec := httptest.NewRecorder()
		u.h.ServeHTTP(rec, req)
		letzter = rec.Code
	}
	if letzter != http.StatusTooManyRequests {
		t.Fatalf("nach vielen Fehlversuchen erwartet 429, bekam %d", letzter)
	}
}

func TestStelleAnlegenUndLesen(t *testing.T) {
	u := neueUmgebung(t, func(d *Deps) {
		d.Vorfilter = func(j model.Job) (string, string) {
			if strings.Contains(j.Titel, "Chauffeur") {
				return model.VorfilterAus, "Titel enthält «Chauffeur»"
			}
			return model.VorfilterOK, ""
		}
	})
	rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"Chauffeur","firma":"Muster AG","ort":"Musterstadt","pensum_min":80,"pensum_max":100,"url":"https://muster.example/1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	j := lies[model.Job](t, rec)
	if j.Vorfilter != model.VorfilterAus || j.Match != nil {
		t.Fatalf("Vorfilter/Match falsch: %+v", j)
	}
	// Dieselbe Stelle nochmals: 200, kein zweiter Eintrag.
	rec = u.anfrage("POST", "/api/v1/jobs", `{"titel":"Chauffeur (m/w/d)","firma":"Muster AG","ort":"Musterstadt","url":"https://anders.example/9"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("Duplikat: %d %s", rec.Code, rec.Body)
	}
	rec = u.anfrage("GET", "/api/v1/jobs/1", "")
	d := lies[jobDetail](t, rec)
	if len(d.Fundorte) != 2 || len(d.Verlauf) != 1 {
		t.Fatalf("Detail: %d Fundorte, %d Verlauf", len(d.Fundorte), len(d.Verlauf))
	}
	liste := lies[[]model.Job](t, u.anfrage("GET", "/api/v1/jobs?vorfilter=aus", ""))
	if len(liste) != 1 {
		t.Fatalf("Liste mit Vorfilter: %d", len(liste))
	}
	if rec := u.anfrage("GET", "/api/v1/jobs?vorfilter=vorbehalt", ""); rec.Code != http.StatusOK {
		t.Fatalf("vorfilter=vorbehalt: %d", rec.Code)
	}
	if rec := u.anfrage("GET", "/api/v1/jobs?vorfilter=vielleicht", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("vorfilter=vielleicht: %d", rec.Code)
	}
}

func TestEingabenWerdenGeprueft(t *testing.T) {
	u := neueUmgebung(t, nil)
	faelle := []struct {
		name, methode, pfad, body string
		erwartet                  int
	}{
		{"Titel fehlt", "POST", "/api/v1/jobs", `{"firma":"X"}`, 422},
		{"unbekanntes Feld", "POST", "/api/v1/jobs", `{"titel":"A","status":"zusage"}`, 400},
		{"kein JSON", "POST", "/api/v1/jobs", `nope`, 400},
		{"zwei Werte", "POST", "/api/v1/jobs", `{"titel":"A"}{"titel":"B"}`, 400},
		{"Adresse ohne http", "POST", "/api/v1/jobs", `{"titel":"A","url":"javascript:alert(1)"}`, 422},
		{"Pensum falsch", "POST", "/api/v1/jobs", `{"titel":"A","pensum_min":120}`, 422},
		{"Liste mit falschem Status", "GET", "/api/v1/jobs?status=quatsch", ``, 400},
		{"min_match falsch", "GET", "/api/v1/jobs?min_match=200", ``, 400},
		{"unbekannte Stelle", "GET", "/api/v1/jobs/999", ``, 404},
		{"Id keine Zahl", "GET", "/api/v1/jobs/abc", ``, 404},
		{"Quelle: Art falsch", "POST", "/api/v1/sources", `{"name":"x","art":"quatsch"}`, 422},
		{"Quelle: Adresse falsch", "POST", "/api/v1/sources", `{"name":"x","art":"firma","adresse":"ftp://x"}`, 422},
		{"Lauf nicht eingerichtet", "POST", "/api/v1/runs", ``, 501},
		{"Profil nicht eingerichtet", "GET", "/api/v1/profile", ``, 404},
	}
	for _, f := range faelle {
		if rec := u.anfrage(f.methode, f.pfad, f.body); rec.Code != f.erwartet {
			t.Errorf("%s: erwartet %d, bekam %d (%s)", f.name, f.erwartet, rec.Code, rec.Body)
		}
	}
	// Zu grosser Body.
	gross := `{"titel":"A","text":"` + strings.Repeat("x", 2<<20) + `"}`
	if rec := u.anfrage("POST", "/api/v1/jobs", gross); rec.Code != http.StatusBadRequest {
		t.Errorf("zu grosser Body: erwartet 400, bekam %d", rec.Code)
	}
}

func TestStatusAendernUndMatch(t *testing.T) {
	jetzt := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	u := neueUmgebung(t, func(d *Deps) { d.Jetzt = func() time.Time { return jetzt } })
	u.anfrage("POST", "/api/v1/jobs", `{"titel":"Dev","firma":"Muster AG","ort":"Musterstadt"}`)

	rec := u.anfrage("PATCH", "/api/v1/jobs/1", `{"status":"beworben","status_notiz":"Portal","beworben_am":"2027-01-05T00:00:00Z","notizen":"freundlich"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	d := lies[jobDetail](t, rec)
	if d.Status != model.StatusBeworben || d.Notizen != "freundlich" || len(d.Verlauf) != 2 {
		t.Fatalf("nach Patch: %+v", d)
	}
	if rec := u.anfrage("PATCH", "/api/v1/jobs/1", `{"beworben_am":"2027-03-01T00:00:00Z"}`); rec.Code != 422 {
		t.Fatalf("Datum in Zukunft: erwartet 422, bekam %d", rec.Code)
	}
	if rec := u.anfrage("PUT", "/api/v1/jobs/1/match", `{"match":91,"passt":"EFZ","fehlt":"nichts"}`); rec.Code != 200 {
		t.Fatalf("match: %d %s", rec.Code, rec.Body)
	}
	if rec := u.anfrage("PUT", "/api/v1/jobs/1/match", `{"match":150}`); rec.Code != 422 {
		t.Fatalf("match 150: %d", rec.Code)
	}
	// Beworben am 5.1., jetzt ist der 20.1.: 15 Tage ohne Antwort, Nachfassen ist fällig.
	apps := lies[[]bewerbung](t, u.anfrage("GET", "/api/v1/applications", ""))
	if len(apps) != 1 || !apps[0].Nachfassen || apps[0].TageSeitBewerbung != 15 {
		t.Fatalf("Bewerbungen: %+v", apps)
	}
}

func TestQuellenRouten(t *testing.T) {
	u := neueUmgebung(t, nil)
	rec := u.anfrage("POST", "/api/v1/sources", `{"name":"Muster AG","art":"firma","adresse":"https://muster.example/jobs"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	if rec := u.anfrage("PATCH", "/api/v1/sources/1", `{"aktiv":false}`); rec.Code != 200 {
		t.Fatalf("ausschalten: %d", rec.Code)
	}
	_ = u.store.QuelleZustandSetzen(context.Background(), 1, model.ZustandAngehalten, "HTTP 429")
	q := lies[model.Quelle](t, u.anfrage("POST", "/api/v1/sources/1/resume", ""))
	if q.Zustand != model.ZustandOK || q.Aktiv {
		t.Fatalf("fortsetzen: %+v", q)
	}
	if l := lies[[]model.Lauf](t, u.anfrage("GET", "/api/v1/sources/1/runs", "")); len(l) != 0 {
		t.Fatalf("Läufe: %+v", l)
	}
}

type testLauf struct {
	id     int64
	laeuft bool
}

func (l *testLauf) Starten(_ context.Context, id int64) error { l.id = id; return nil }
func (l *testLauf) Laeuft() bool                              { return l.laeuft }

func TestLaufStatus(t *testing.T) {
	l := &testLauf{}
	u := neueUmgebung(t, func(d *Deps) { d.Laeufe = l })
	lies := func() bool {
		return lies[struct {
			Laeuft bool `json:"laeuft"`
		}](t, u.anfrage("GET", "/api/v1/runs", "")).Laeuft
	}
	if lies() {
		t.Fatal("meldet einen Lauf, obwohl keiner läuft")
	}
	l.laeuft = true
	if !lies() {
		t.Fatal("meldet keinen Lauf, obwohl einer läuft")
	}
	ohne := neueUmgebung(t, nil)
	if rec := ohne.anfrage("GET", "/api/v1/runs", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "true") {
		t.Fatalf("ohne Suche: %d %s", rec.Code, rec.Body)
	}
}

func TestLaufStarten(t *testing.T) {
	l := &testLauf{}
	u := neueUmgebung(t, func(d *Deps) { d.Laeufe = l })
	if rec := u.anfrage("POST", "/api/v1/runs", `{"quelle_id":3}`); rec.Code != http.StatusAccepted || l.id != 3 {
		t.Fatalf("Lauf: %d id=%d", rec.Code, l.id)
	}
}

func TestProfilAusDatei(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "profil.md")
	if err := writeFile(pfad, "# Beispielprofil"); err != nil {
		t.Fatal(err)
	}
	u := neueUmgebung(t, func(d *Deps) { d.ProfilPfad = pfad })
	m := lies[map[string]string](t, u.anfrage("GET", "/api/v1/profile", ""))
	if m["text"] != "# Beispielprofil" {
		t.Fatalf("Profil: %v", m)
	}
}

func TestBewerbungenEnthaltenVorgemerkte(t *testing.T) {
	u := neueUmgebung(t, nil)
	if rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"ICT-Techniker","firma":"Gemeinde Seematt"}`); rec.Code != http.StatusCreated {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	if apps := lies[[]bewerbung](t, u.anfrage("GET", "/api/v1/applications", "")); len(apps) != 0 {
		t.Fatalf("ohne Dossier-Text keine Bewerbung: %+v", apps)
	}
	if _, err := u.store.DossierAnlegen(context.Background(), 1, `{"brief":{}}`); err != nil {
		t.Fatal(err)
	}
	apps := lies[[]bewerbung](t, u.anfrage("GET", "/api/v1/applications", ""))
	if len(apps) != 1 || apps[0].Status != model.StatusGefunden {
		t.Fatalf("vorgemerkt: %+v", apps)
	}
}

func TestBewerbungenSagenObEsEinGespraechGab(t *testing.T) {
	for name, f := range map[string]struct {
		schritte []string // PATCH nacheinander
		gehabt   bool
	}{
		"direkte Absage":              {[]string{`{"status":"beworben"}`, `{"status":"absage"}`}, false},
		"läuft":                       {[]string{`{"status":"beworben"}`, `{"status":"gespraech"}`}, true},
		"Absage nach dem Gespräch":    {[]string{`{"status":"beworben"}`, `{"status":"gespraech"}`, `{"status":"absage"}`}, true},
		"Zusage, dann Absage":         {[]string{`{"status":"gespraech"}`, `{"status":"zusage"}`, `{"status":"absage"}`}, true},
		"Gespräch zurückgenommen":     {[]string{`{"status":"beworben"}`, `{"status":"gespraech"}`, `{"status":"beworben"}`, `{"status":"absage"}`}, false},
		"Absage zurück, Gespräch weg": {[]string{`{"status":"gespraech"}`, `{"status":"absage"}`, `{"status":"gespraech"}`, `{"status":"beworben"}`, `{"status":"absage"}`}, false},
		"Termin eingetragen":          {[]string{`{"status":"beworben","gespraech_am":"2027-01-10T09:00:00Z"}`, `{"status":"absage"}`}, true},
	} {
		t.Run(name, func(t *testing.T) {
			u := neueUmgebung(t, nil)
			if rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"Dev","firma":"Muster AG"}`); rec.Code != http.StatusCreated {
				t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
			}
			for _, s := range f.schritte {
				if rec := u.anfrage("PATCH", "/api/v1/jobs/1", s); rec.Code != http.StatusOK {
					t.Fatalf("%s: %d %s", s, rec.Code, rec.Body)
				}
			}
			apps := lies[[]bewerbung](t, u.anfrage("GET", "/api/v1/applications", ""))
			if len(apps) != 1 || apps[0].GespraechGehabt != f.gehabt {
				t.Fatalf("gespraech_gehabt: erwartet %v, bekam %+v", f.gehabt, apps)
			}
		})
	}
}

func TestTextRangUndPatchText(t *testing.T) {
	u := neueUmgebung(t, nil)
	// Der Client kann den Rang nicht vorgeben: unbekanntes Feld, und der Server setzt Rang 1.
	if rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"Dev","text":"x","text_rang":3}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("text_rang im POST muss abgelehnt werden: %d", rec.Code)
	}
	rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"Dev","firma":"Muster AG","ort":"Musterstadt","text":"Von aussen eingetragen."}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	if j := lies[model.Job](t, rec); j.TextRang != model.TextRangZusammenfassung {
		t.Fatalf("Rang vom Client übernommen: %d", j.TextRang)
	}
	// Der Originaltext der Firmenseite steht schon: PATCH mit Text ersetzt ihn nicht.
	if _, _, err := u.store.StelleSpeichern(context.Background(), model.NeueStelle{Titel: "Dev", Firma: "Muster AG", Ort: "Musterstadt",
		Text: "Originaltext der Firmenseite, deutlich länger als der Text von aussen.", TextRang: model.TextRangFirmenseite}); err != nil {
		t.Fatal(err)
	}
	rec = u.anfrage("PATCH", "/api/v1/jobs/1", `{"text":"Anderer Text von aussen, ebenfalls ziemlich lang geraten."}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	if d := lies[jobDetail](t, rec); d.Text != "Originaltext der Firmenseite, deutlich länger als der Text von aussen." || d.TextRang != model.TextRangFirmenseite {
		t.Fatalf("PATCH hat den Originaltext ersetzt: %q (%d)", d.Text, d.TextRang)
	}
	if rec := u.anfrage("PATCH", "/api/v1/jobs/1", `{"text_rang":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("text_rang im PATCH muss abgelehnt werden: %d", rec.Code)
	}
}
