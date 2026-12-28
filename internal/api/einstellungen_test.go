package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/geo"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// ortsDienst ist ein falsches Nominatim: kennt nur ein paar erfundene Orte.
// Das echte Nominatim wird in Tests nie angefragt.
type ortsDienst struct {
	srv      *httptest.Server
	anfragen atomic.Int32
	ausfall  atomic.Bool
}

func neuerOrtsDienst(t *testing.T) *ortsDienst {
	t.Helper()
	o := &ortsDienst{}
	orte := map[string]string{
		"beispielweg 1, beispieldorf": `[{"lat":"47.2400","lon":"8.7300","display_name":"Beispielweg 1, Beispieldorf"}]`,
		"musterstadt":                 `[{"lat":"47.3000","lon":"8.8000","display_name":"Musterstadt"}]`,
		"fernstadt":                   `[{"lat":"46.0000","lon":"8.0000","display_name":"Fernstadt"}]`,
	}
	o.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.anfragen.Add(1)
		if o.ausfall.Load() {
			http.Error(w, "kaputt", http.StatusServiceUnavailable)
			return
		}
		if a, ok := orte[strings.ToLower(r.URL.Query().Get("q"))]; ok {
			io.WriteString(w, a)
			return
		}
		io.WriteString(w, "[]")
	}))
	t.Cleanup(o.srv.Close)
	return o
}

func umgebungMitOrten(t *testing.T) (*testUmgebung, *ortsDienst, *geo.Geocoder) {
	t.Helper()
	o := neuerOrtsDienst(t)
	var g *geo.Geocoder
	u := neueUmgebung(t, func(d *Deps) {
		g = &geo.Geocoder{Cache: d.Store, Basis: o.srv.URL, Abstand: time.Millisecond}
		d.Geo = g
		d.Einstellungen = &einstellungen.Dienst{Store: d.Store, Datei: config.Datei{
			Vorfilter: config.Vorfilter{KoTitel: []string{"Praktikum"}, Stichworte: []string{"Support"}},
		}}
	})
	return u, o, g
}

type einstAntwort struct {
	model.Einstellungen
	Claude struct {
		PortAktiv bool       `json:"port_aktiv"`
		Zuletzt   *time.Time `json:"zuletzt"`
	} `json:"claude"`
}

func TestEinstellungenVorgaben(t *testing.T) {
	u := neueUmgebung(t, nil)
	rec := u.anfrage("GET", "/api/v1/settings", "")
	if rec.Code != 200 {
		t.Fatalf("Status %d", rec.Code)
	}
	e := lies[einstAntwort](t, rec)
	if e.UmkreisKm != einstellungen.StandardUmkreisKm || e.Zuhause != nil || e.Adresse != "" || !e.Suche.Aktiv || len(e.Suche.Zeiten) != 4 {
		t.Fatalf("Vorgaben: %+v", e)
	}
	if e.Stichwoerter == nil {
		t.Fatal("Stichwörter müssen [] sein, nicht null")
	}
}

func TestEinstellungenAendernPruefenGrenzen(t *testing.T) {
	u := neueUmgebung(t, nil)
	zuLang := strings.Repeat("a", 41)
	viele := `"` + strings.Join(make([]string, 31), `","`) + `"`
	faelle := []struct{ name, body string }{
		{"Umkreis 0", `{"umkreis_km":0}`},
		{"Umkreis 101", `{"umkreis_km":101}`},
		{"Pensum 70", `{"pensum_min":70}`},
		{"Datum 31.02.", `{"start_datum":"2027-02-31"}`},
		{"Datum Format", `{"start_datum":"01.02.2027"}`},
		{"Stichwort leer", `{"stichwoerter":[" "]}`},
		{"nur Minus", `{"stichwoerter":["-"]}`},
		{"Stichwort zu lang", `{"stichwoerter":["` + zuLang + `"]}`},
		{"zu viele Stichwörter", `{"stichwoerter":[` + viele + `]}`},
		{"Uhrzeit 25:00", `{"suche":{"zeiten":["25:00"]}}`},
		{"Uhrzeit 6:00", `{"suche":{"zeiten":["6:00"]}}`},
		{"aktiv ohne Zeit", `{"suche":{"aktiv":true,"zeiten":[]}}`},
		{"Adresse zu kurz", `{"adresse":"ab"}`},
		{"Adresse mit Steuerzeichen", `{"adresse":"Beispielweg\u0000 1"}`},
		{"unbekanntes Feld", `{"zuhause":{"lat":1,"lon":1}}`},
		{"kein JSON", `nein`},
	}
	for _, f := range faelle {
		rec := u.anfrage("PATCH", "/api/v1/settings", f.body)
		if rec.Code != 422 && rec.Code != 400 {
			t.Errorf("%s: Status %d, erwartet 422 oder 400", f.name, rec.Code)
		}
	}
	// Nichts davon darf etwas gespeichert haben.
	roh, _ := u.store.EinstellungenLesen(context.Background())
	delete(roh, einstellungen.KeyClaude) // der Zugriff selbst wird vermerkt
	if len(roh) != 0 {
		t.Fatalf("es wurde gespeichert: %v", roh)
	}
}

func TestEinstellungenAendernSpeichertTeile(t *testing.T) {
	u := neueUmgebung(t, nil)
	body := `{"umkreis_km":25,"stichwoerter":["React"," -Senior ","react","SQL  Server"],"pensum_min":60,"start_datum":"2027-02-01",
		"suche":{"aktiv":true,"zeiten":["18:00","06:00","06:00"]}}`
	rec := u.anfrage("PATCH", "/api/v1/settings", body)
	if rec.Code != 200 {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	e := lies[einstAntwort](t, rec)
	if e.UmkreisKm != 25 || e.PensumMin != 60 || e.StartDatum != "2027-02-01" {
		t.Fatalf("%+v", e)
	}
	if strings.Join(e.Stichwoerter, "|") != "React|-Senior|SQL Server" {
		t.Fatalf("Stichwörter %v", e.Stichwoerter)
	}
	if strings.Join(e.Suche.Zeiten, ",") != "06:00,18:00" {
		t.Fatalf("Zeiten %v", e.Suche.Zeiten)
	}
	// Teiländerung lässt den Rest stehen.
	rec = u.anfrage("PATCH", "/api/v1/settings", `{"umkreis_km":30}`)
	e = lies[einstAntwort](t, rec)
	if e.UmkreisKm != 30 || e.PensumMin != 60 || len(e.Stichwoerter) != 3 {
		t.Fatalf("%+v", e)
	}
	// Schalter aus, Zeiten bleiben.
	rec = u.anfrage("PATCH", "/api/v1/settings", `{"suche":{"aktiv":false}}`)
	e = lies[einstAntwort](t, rec)
	if e.Suche.Aktiv || len(e.Suche.Zeiten) != 2 {
		t.Fatalf("%+v", e.Suche)
	}
}

func TestAdresseWirdEinmalGeocodiert(t *testing.T) {
	u, o, _ := umgebungMitOrten(t)
	rec := u.anfrage("PATCH", "/api/v1/settings", `{"adresse":" Beispielweg 1, Beispieldorf "}`)
	if rec.Code != 200 {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	e := lies[einstAntwort](t, rec)
	if e.Adresse != "Beispielweg 1, Beispieldorf" || e.Zuhause == nil || e.Zuhause.Lat != 47.24 {
		t.Fatalf("%+v", e)
	}
	// Gleiche Adresse nochmals und andere Felder: keine weitere Anfrage an den Dienst.
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf","umkreis_km":5}`)
	// Auch nach Löschen und Wiedereintragen kommt es aus dem Speicher.
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":""}`)
	rec = u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"beispielweg 1, beispieldorf"}`)
	if e := lies[einstAntwort](t, rec); e.Zuhause == nil {
		t.Fatal("Zuhause fehlt")
	}
	if n := o.anfragen.Load(); n != 1 {
		t.Fatalf("%d Anfragen an den Adressdienst, erwartet 1", n)
	}
	// Adresse löschen entfernt auch die Koordinaten.
	rec = u.anfrage("PATCH", "/api/v1/settings", `{"adresse":""}`)
	if e := lies[einstAntwort](t, rec); e.Zuhause != nil || e.Adresse != "" {
		t.Fatalf("%+v", e)
	}
}

func TestAdresseNichtGefundenSpeichertNichts(t *testing.T) {
	u, _, _ := umgebungMitOrten(t)
	rec := u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Dorfgasse 999","umkreis_km":7}`)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "Adresse nicht gefunden") {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	e := lies[einstAntwort](t, u.anfrage("GET", "/api/v1/settings", ""))
	if e.Adresse != "" || e.UmkreisKm == 7 {
		t.Fatalf("es darf nichts gespeichert sein: %+v", e)
	}
}

func TestAdressdienstAusfall(t *testing.T) {
	u, o, _ := umgebungMitOrten(t)
	o.ausfall.Store(true)
	rec := u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), o.srv.URL) {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
}

func TestAdresseOhneGeocoder(t *testing.T) {
	u := neueUmgebung(t, nil)
	if rec := u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1"}`); rec.Code != http.StatusNotImplemented {
		t.Fatalf("Status %d", rec.Code)
	}
}

func TestClaudeStatus(t *testing.T) {
	u := neueUmgebung(t, func(d *Deps) { d.APIPortAktiv = true })
	e := lies[einstAntwort](t, u.anfrage("GET", "/api/v1/settings", ""))
	// Die Anfrage selbst kam mit gültigem Token über den API-Port: das zählt als Zugriff.
	if !e.Claude.PortAktiv {
		t.Fatal("Port müsste aktiv sein")
	}
	e = lies[einstAntwort](t, u.anfrage("GET", "/api/v1/settings", ""))
	if e.Claude.Zuletzt == nil || time.Since(*e.Claude.Zuletzt) > time.Minute {
		t.Fatalf("letzter Zugriff fehlt: %+v", e.Claude)
	}
	// Ohne Token kein Eintrag.
	u2 := neueUmgebung(t, nil)
	r := httptest.NewRequest("GET", "/api/v1/settings", nil)
	rec := httptest.NewRecorder()
	u2.h.ServeHTTP(rec, r)
	if rec.Code != 401 {
		t.Fatalf("Status %d", rec.Code)
	}
	if roh, _ := u2.store.EinstellungenLesen(context.Background()); len(roh) != 0 {
		t.Fatalf("%v", roh)
	}
}

func stelleMit(t *testing.T, u *testUmgebung, titel, ort, text string, match int) int64 {
	t.Helper()
	j, _, err := u.store.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: titel, Firma: "Tannrain Software GmbH", Ort: ort, Text: text, URL: "https://tannrain.example/" + titel,
	})
	if err != nil {
		t.Fatal(err)
	}
	if match >= 0 {
		if err := u.store.MatchSetzen(context.Background(), j.ID, match, "Go", ""); err != nil {
			t.Fatal(err)
		}
	}
	return j.ID
}

type karteAntw struct {
	Zuhause       *model.Punkt `json:"zuhause"`
	UmkreisKm     int          `json:"umkreis_km"`
	OrtungenOffen int          `json:"ortungen_offen"`
	Treffer       []struct {
		ID        int64    `json:"id"`
		Titel     string   `json:"titel"`
		Match     *int     `json:"match"`
		Lat       *float64 `json:"lat"`
		DistanzKm *float64 `json:"distanz_km"`
		Stichwort bool     `json:"stichwort"`

		Vorfilter      string `json:"vorfilter"`
		VorfilterGrund string `json:"vorfilter_grund"`

		IstVermittler bool             `json:"ist_vermittler"`
		TextSuche     string           `json:"text_suche"`
		Quellen       []model.Herkunft `json:"quellen"`
	} `json:"treffer"`
}

func TestKarteOhneAdresse(t *testing.T) {
	u := neueUmgebung(t, nil)
	k := lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if k.Zuhause != nil || k.Treffer == nil || len(k.Treffer) != 0 {
		t.Fatalf("%+v", k)
	}
}

func TestKarteMitOrtenUndStichwoertern(t *testing.T) {
	u, o, g := umgebungMitOrten(t)
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	a := stelleMit(t, u, "ICT Support", "Musterstadt", "Betreuung der Arbeitsplätze.", 88) // Text nötig: ohne Text gilt «Kein Stichwort» nicht
	d := stelleMit(t, u, "Support Praktikum", "Musterstadt", "", -1)                       // Titelwort «Praktikum» ist ausgeschlossen
	stelleMit(t, u, "Netzwerker", "Fernstadt, Musterstadt", "", -1)                        // zu weit weg (über 100 km)
	b := stelleMit(t, u, "Support Engineer", "Unbekannthausen", "", -1)                    // Ort nicht auffindbar
	c := stelleMit(t, u, "Gärtner", "Musterstadt", "ohne Stichwort", -1)

	// Erster Aufruf: die Orte sind noch nicht im Speicher und werden im Hintergrund gesucht.
	k := lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if k.OrtungenOffen == 0 {
		t.Fatalf("Orte müssten noch offen sein: %+v", k)
	}
	g.Warten()
	k = lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if k.OrtungenOffen != 0 {
		t.Fatalf("offen: %d", k.OrtungenOffen)
	}
	// «Netzwerker» liegt über 100 km entfernt und fehlt; die anderen vier sind da.
	if len(k.Treffer) != 4 {
		t.Fatalf("Treffer: %+v", k.Treffer)
	}
	nach := map[int64]int{}
	for i, tr := range k.Treffer {
		nach[tr.ID] = i
	}
	ta := k.Treffer[nach[a]]
	if ta.Lat == nil || ta.DistanzKm == nil || *ta.DistanzKm < 5 || *ta.DistanzKm > 15 || !ta.Stichwort || ta.Match == nil || *ta.Match != 88 {
		t.Fatalf("Treffer A: %+v", ta)
	}
	if tb := k.Treffer[nach[b]]; tb.Lat != nil || tb.DistanzKm != nil || !tb.Stichwort {
		t.Fatalf("Treffer B (Ort unbekannt): %+v", tb)
	}
	if tc := k.Treffer[nach[c]]; tc.Stichwort {
		t.Fatalf("Treffer C hat kein Stichwort und müsste so markiert sein: %+v", tc)
	}
	if td := k.Treffer[nach[d]]; td.Stichwort {
		t.Fatalf("Treffer D hat ein ausgeschlossenes Wort und müsste so markiert sein: %+v", td)
	}
	// Jeder Ort genau einmal angefragt: Adresse, Musterstadt, Fernstadt, Unbekannthausen.
	if n := o.anfragen.Load(); n != 4 {
		t.Fatalf("%d Anfragen an den Adressdienst, erwartet 4", n)
	}
	// Stichwort ändern: «Gärtner» passt jetzt, ohne neue Anfrage.
	u.anfrage("PATCH", "/api/v1/settings", `{"stichwoerter":["Gärtner"]}`)
	k = lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if k.Treffer[nach[c]].Stichwort != true || k.Treffer[nach[a]].Stichwort {
		t.Fatalf("Stichwort gilt nicht sofort: %+v", k.Treffer)
	}
	if n := o.anfragen.Load(); n != 4 {
		t.Fatalf("%d Anfragen", n)
	}
}

func TestKarteZeigtVorbehaltMitGrund(t *testing.T) {
	u, _, g := umgebungMitOrten(t)
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	it := stelleMit(t, u, "Cloud Solution Engineer", "Musterstadt", "Wir bauen Plattformen.", -1) // IT-Titel, kein Stichwort im Text
	ok := stelleMit(t, u, "ICT Support", "Musterstadt", "Betreuung der Arbeitsplätze.", -1)
	u.anfrage("GET", "/api/v1/map", "")
	g.Warten()
	k := lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	nach := map[int64]int{}
	for i, tr := range k.Treffer {
		nach[tr.ID] = i
	}
	if t1 := k.Treffer[nach[it]]; t1.Vorfilter != model.VorfilterVorbehalt || t1.VorfilterGrund != "IT, aber kein Stichwort" {
		t.Errorf("IT ohne Stichwort: %+v", t1)
	}
	if t2 := k.Treffer[nach[ok]]; t2.Vorfilter != model.VorfilterOK || t2.VorfilterGrund != "" || !t2.Stichwort {
		t.Errorf("mit Stichwort: %+v", t2)
	}
}

func TestKarteUndListeNennenVermittlerQuelleUndFehlendenText(t *testing.T) {
	u, _, _ := umgebungMitOrten(t)
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	q, err := u.store.QuelleAnlegen(context.Background(), "Beispielportal", model.ArtPortal, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := u.store.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: "ICT Support", Firma: "Beispiel Personal AG", IstVermittler: true, Ort: "Musterstadt", URL: "https://portal.example/1", QuelleID: q.ID,
	}); err != nil {
		t.Fatal(err)
	}
	soll := model.Herkunft{Name: "Beispielportal", Art: model.ArtPortal}
	k := lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if len(k.Treffer) != 1 {
		t.Fatalf("%+v", k.Treffer)
	}
	if tr := k.Treffer[0]; !tr.IstVermittler || tr.TextSuche != model.TextSucheLaeuft || len(tr.Quellen) != 1 || tr.Quellen[0] != soll {
		t.Errorf("Karte: %+v", tr)
	}
	if l := lies[[]model.Job](t, u.anfrage("GET", "/api/v1/jobs", "")); len(l) != 1 || len(l[0].Quellen) != 1 || l[0].Quellen[0] != soll {
		t.Errorf("Liste: %+v", l)
	}
}

func TestKarteSchliesstPasstNichtUndAbgelaufenesAus(t *testing.T) {
	u, _, g := umgebungMitOrten(t)
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	x := stelleMit(t, u, "Support A", "Musterstadt", "", -1)
	y := stelleMit(t, u, "Support B", "Musterstadt", "", -1)
	z := stelleMit(t, u, "Support C", "Musterstadt", "", -1)
	_ = u.store.StatusSetzen(context.Background(), x, model.StatusPasstNicht, "")
	_ = u.store.AbgelaufenSetzen(context.Background(), y, true)
	u.anfrage("GET", "/api/v1/map", "")
	g.Warten()
	k := lies[karteAntw](t, u.anfrage("GET", "/api/v1/map", ""))
	if len(k.Treffer) != 1 || k.Treffer[0].ID != z {
		t.Fatalf("%+v", k.Treffer)
	}
}

func TestKarteAntwortEnthaeltNieDieAdresse(t *testing.T) {
	u, _, _ := umgebungMitOrten(t)
	u.anfrage("PATCH", "/api/v1/settings", `{"adresse":"Beispielweg 1, Beispieldorf"}`)
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(u.anfrage("GET", "/api/v1/map", "").Body.Bytes(), &raw)
	if _, ok := raw["adresse"]; ok {
		t.Fatal("die Karte braucht die Adresse nicht")
	}
}

func TestNeueRoutenBrauchenToken(t *testing.T) {
	u := neueUmgebung(t, nil)
	for _, r := range []struct{ m, p string }{{"GET", "/api/v1/settings"}, {"PATCH", "/api/v1/settings"}, {"GET", "/api/v1/map"}} {
		rec := httptest.NewRecorder()
		u.h.ServeHTTP(rec, httptest.NewRequest(r.m, r.p, strings.NewReader("{}")))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s ohne Token: %d", r.m, r.p, rec.Code)
		}
	}
}

func TestEinstellungenAendernPruefenStellenNeu(t *testing.T) {
	var einst *einstellungen.Dienst
	u := neueUmgebung(t, func(d *Deps) {
		einst = &einstellungen.Dienst{Store: d.Store, Datei: config.Datei{Vorfilter: config.Vorfilter{Stichworte: []string{"Support"}}}}
		d.Einstellungen = einst
		d.Vorfilter = einst.VorfilterFunc()
		n := &vorfilter.Neupruefer{Speicher: d.Store, Pruefen: d.Vorfilter}
		d.NeuPruefen = func(ctx context.Context) { _, _ = n.Lauf(ctx) }
	})
	// Ohne Text muss der Titel zum Suchprofil passen.
	rec := u.anfrage("POST", "/api/v1/jobs", `{"titel":"Mitarbeiter","firma":"Muster AG","ort":"Musterstadt","url":"https://muster.example/1"}`)
	j := lies[model.Job](t, rec)
	if j.Vorfilter != model.VorfilterAus || vorfilter.Art(j.VorfilterGrund) != vorfilter.ArtTitelProfil {
		t.Fatalf("ohne Text: %+v", j)
	}
	// Bekannte Stelle mit nachgetragenem Text, aber ohne Stichwort: wird ausgesiebt.
	rec = u.anfrage("POST", "/api/v1/jobs", `{"titel":"Mitarbeiter","firma":"Muster AG","ort":"Musterstadt","text":"Gartenarbeit","url":"https://muster.example/1"}`)
	if j = lies[model.Job](t, rec); rec.Code != 200 || j.Vorfilter != model.VorfilterAus {
		t.Fatalf("mit Text: %d %+v", rec.Code, j)
	}
	// Stichwort ändern: die Stelle ist wieder ok, ohne dass sie neu angelegt wird.
	u.anfrage("PATCH", "/api/v1/settings", `{"stichwoerter":["Garten"]}`)
	if got, _ := u.store.Job(context.Background(), j.ID); got.Vorfilter != model.VorfilterOK {
		t.Fatalf("nach Stichwortänderung: %+v", got)
	}
	// Und zurück: umgekehrt wird sie wieder ausgesiebt.
	u.anfrage("PATCH", "/api/v1/settings", `{"stichwoerter":["Support"]}`)
	if got, _ := u.store.Job(context.Background(), j.ID); got.Vorfilter != model.VorfilterAus {
		t.Fatalf("zurück auf Support: %+v", got)
	}
}
