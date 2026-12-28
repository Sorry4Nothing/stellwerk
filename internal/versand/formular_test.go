package versand

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const formularURL = "https://jobs.muster-ag.example/bewerben/1"

// browser spielt den Browser-Dienst.
type browser struct {
	mu         sync.Mutex
	geprueft   []model.FormularAuftrag
	gesendet   []string // Fingerabdrücke
	ergebnis   func(a model.FormularAuftrag) BrowserErgebnis
	pruefFehl  error
	beleg      BrowserErgebnis
	sendeFehl  error
	beimSenden func()
}

func (b *browser) Pruefen(_ context.Context, a model.FormularAuftrag, dateien [][]byte) (BrowserErgebnis, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.geprueft = append(b.geprueft, a)
	return b.ergebnis(a), b.pruefFehl
}

func (b *browser) Absenden(_ context.Context, _ model.FormularAuftrag, _ [][]byte, f string) (BrowserErgebnis, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.gesendet = append(b.gesendet, f)
	if b.beimSenden != nil {
		b.beimSenden()
	}
	return b.beleg, b.sendeFehl
}

func bereitesFormular(model.FormularAuftrag) BrowserErgebnis {
	return BrowserErgebnis{Zustand: "bereit", Fingerabdruck: strings.Repeat("a", 64), Screenshots: [][]byte{[]byte("bild")},
		Felder: []model.FormularFeld{{ID: "f1", Schritt: 1, Beschriftung: "E-Mail", Art: "text", Wert: "erika@muster.example", Quelle: "regel", Schluessel: "email"}}}
}

func formularAufbau(t *testing.T, modus string) (*umgebung, *browser) {
	t.Helper()
	u := aufbau(t, modus)
	b := &browser{ergebnis: bereitesFormular, beleg: BrowserErgebnis{Zustand: "verschickt", Abgesendet: true, Screenshots: [][]byte{[]byte("danke")}}}
	u.Browser = b
	u.BeilagenHolen = func(_ context.Context, _ int64, ziel string) ([]string, error) {
		p := filepath.Join(ziel, "Zeugnis.pdf")
		return []string{p}, os.WriteFile(p, []byte("%PDF Zeugnis"), 0o600)
	}
	if err := u.Store.BewerbungswegSetzen(context.Background(), u.job, model.Bewerbungsweg{Art: model.WegFormular, Adresse: formularURL,
		Fundstelle: "https://www.muster-ag.example/jobs/1", AusInserat: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Store.ProfilSpeichern(context.Background(), "manuell", `{"name":"Erika Muster","angaben":{"email":"erika@muster.example","wohnort":"8000 Musterstadt"}}`); err != nil {
		t.Fatal(err)
	}
	return u, b
}

func (u *umgebung) ausfuellen(e model.FormularEingabe) *model.FormularAnzeige {
	u.t.Helper()
	if err := u.FormularPruefen(context.Background(), u.job, e); err != nil {
		u.t.Fatal(err)
	}
	u.laeufe.Wait()
	return u.detail().Formular
}

func (u *umgebung) formularPruefen() string {
	u.t.Helper()
	f := u.ausfuellen(model.FormularEingabe{})
	if err := u.FormularGeprueft(context.Background(), u.job, f.Pruefsumme); err != nil {
		u.t.Fatal(err)
	}
	return u.detail().Pruefsumme
}

func TestFormularAusfuellenFreigebenAbsenden(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "ein")
	if d := u.detail(); d.Stand != model.VersandEntwurf || !d.Formular.Pruefbar || d.Formular.Zustand != "" {
		t.Fatalf("vorher: %+v %+v", d.VersandKurz, d.Formular)
	}
	f := u.ausfuellen(model.FormularEingabe{})
	if f.Zustand != model.FormularBereit || len(f.Bilder) != 1 || f.Pruefsumme == "" {
		t.Fatalf("Formular: %+v", f)
	}
	a := b.geprueft[0]
	var arten []string
	for _, d := range a.Dateien {
		arten = append(arten, d.Art+":"+d.Name)
	}
	if got := strings.Join(arten, " "); got != "gesamt:Bewerbung Erika Muster.pdf anschreiben:Anschreiben Erika Muster.pdf lebenslauf:Lebenslauf Erika Muster.pdf beilage:Zeugnis.pdf" {
		t.Errorf("Dateien: %s", got)
	}
	if strings.Join(a.Hosts, " ") != "jobs.muster-ag.example www.muster-ag.example" || a.Angaben["plz"] != "8000" || a.Angaben["ort"] != "Musterstadt" || a.Angaben["nachname"] != "Muster" {
		t.Errorf("Auftrag: %+v", a)
	}
	// Ausgefüllt heisst noch nicht geprüft: freigeben geht nicht, auch nicht mit der Prüfsumme des Formulars.
	if f := u.freigeben(f.Pruefsumme, "", ""); f == "" {
		t.Error("ungeprüftes Formular liess sich freigeben")
	}
	if err := u.FormularGeprueft(ctx, u.job, "falsch"); err == nil {
		t.Error("falsche Prüfsumme galt als geprüft")
	}
	if err := u.FormularGeprueft(ctx, u.job, f.Pruefsumme); err != nil {
		t.Fatal(err)
	}
	summe := u.detail().Pruefsumme
	b.beimSenden = func() {
		if v, err := u.Store.VersandLesen(ctx, u.job); err != nil || v.Zustand != model.VersandLaeuft {
			t.Errorf("beim Absenden: %+v %v", v, err)
		}
	}
	for range 2 { // Doppelklick
		u.freigeben(summe, "", "")
	}
	u.runde(ctx)
	u.runde(ctx)
	if len(b.gesendet) != 1 || b.gesendet[0] != strings.Repeat("a", 64) {
		t.Fatalf("abgesendet: %v", b.gesendet)
	}
	d := u.detail()
	if d.Stand != model.VersandVerschickt || len(d.Formular.Belege) != 1 || d.VerschicktAm == nil {
		t.Errorf("nachher: %+v %+v", d.VersandKurz, d.Formular)
	}
	if p, err := u.FormularBild(ctx, u.job, "beleg-1.png"); err != nil {
		t.Error(err)
	} else if roh, _ := os.ReadFile(p); string(roh) != "danke" {
		t.Errorf("Beleg: %q", roh)
	}
	for _, n := range []string{"beleg-2.png", "../bewerbung.pdf", "bewerbung.pdf", ""} {
		if _, err := u.FormularBild(ctx, u.job, n); err == nil {
			t.Errorf("%q geliefert", n)
		}
	}
	if j, _ := u.Store.Job(ctx, u.job); j.Status != model.StatusBeworben {
		t.Errorf("Status: %s", j.Status)
	}
	if len(u.post) != 0 {
		t.Error("dazu ging eine Mail raus")
	}
	if err := u.FormularPruefen(ctx, u.job, model.FormularEingabe{}); err == nil {
		t.Error("nach dem Versand nochmals ausgefüllt")
	}
}

func TestFormularErgebnisse(t *testing.T) {
	bild := [][]byte{[]byte("x")}
	for name, f := range map[string]struct {
		beleg BrowserErgebnis
		err   error
		stand string
	}{
		"ohne klare Bestätigung":     {BrowserErgebnis{Zustand: "unklar", Abgesendet: true, Screenshots: bild}, nil, model.VersandUnklar},
		"verschickt ohne Absenden":   {BrowserErgebnis{Zustand: "verschickt"}, nil, model.VersandUnklar},
		"von Hand nach dem Absenden": {BrowserErgebnis{Zustand: "von_hand", Abgesendet: true}, nil, model.VersandUnklar},
		"Verbindung bricht ab":       {BrowserErgebnis{}, errors.New("EOF"), model.VersandUnklar},
		"leere Antwort":              {BrowserErgebnis{}, nil, model.VersandUnklar},
		"Formular geändert":          {BrowserErgebnis{Zustand: "abgebrochen"}, nil, model.VersandEntwurf},
		"Captcha":                    {BrowserErgebnis{Zustand: "von_hand", Grund: "Captcha"}, nil, model.VersandVonHand},
		"Dienst weg":                 {BrowserErgebnis{}, &nichtGesendet{"weg."}, model.VersandFehlgeschlagen},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			u, b := formularAufbau(t, "ein")
			b.beleg, b.sendeFehl = f.beleg, f.err
			u.freigeben(u.formularPruefen(), "", "")
			u.runde(ctx)
			u.runde(ctx)
			if d := u.detail(); d.Stand != f.stand || d.Grund == "" || len(b.gesendet) != 1 {
				t.Errorf("%s (%s), %d mal abgesendet", d.Stand, d.Grund, len(b.gesendet))
			}
			if j, _ := u.Store.Job(ctx, u.job); j.Status == model.StatusBeworben {
				t.Error("gilt als beworben")
			}
		})
	}
}

func TestFormularTestbetrieb(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "test")
	summe := u.formularPruefen()
	u.freigeben(summe, "", "")
	u.runde(ctx)
	if d := u.detail(); d.Stand != model.VersandBereit || d.TestAm == nil || len(b.gesendet) != 0 || len(b.geprueft) != 2 {
		t.Fatalf("Testlauf: %+v, gesendet %v", d.VersandKurz, b.gesendet)
	}
	b.ergebnis = func(a model.FormularAuftrag) BrowserErgebnis {
		e := bereitesFormular(a)
		e.Fingerabdruck = strings.Repeat("b", 64)
		return e
	}
	u.freigeben(summe, "", "")
	u.runde(ctx)
	if d := u.detail(); d.Stand != model.VersandEntwurf || d.Formular.Zustand != model.FormularFehler || len(b.gesendet) != 0 {
		t.Errorf("geändertes Formular: %+v %+v", d.VersandKurz, d.Formular)
	}
}

// Nach einem Absturz beim Absenden weiss niemand, ob das Formular ankam: nie nochmals senden.
func TestFormularNeustart(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "ein")
	u.freigeben(u.formularPruefen(), "", "")
	v, err := u.Store.VersandLesen(ctx, u.job)
	if err == nil {
		err = u.Store.VersandBeginnen(ctx, *v, "x")
	}
	if err != nil {
		t.Fatal(err)
	}
	u.runde(ctx)
	if d := u.detail(); d.Stand != model.VersandUnklar || len(b.gesendet) != 0 {
		t.Fatalf("nach dem Neustart: %+v, %v", d.VersandKurz, b.gesendet)
	}
	if err := u.Klaeren(ctx, u.job, true); err != nil || u.detail().Stand != model.VersandVerschickt {
		t.Errorf("klären: %v", err)
	}
}

// Der Auftrag von vor dem Neustart kann noch absenden: «nicht verschickt» gilt erst, wenn er sicher zu Ende ist.
func TestFormularNichtVerschicktErstNachDerZeitgrenze(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "ein")
	b.sendeFehl = errors.New("EOF")
	u.freigeben(u.formularPruefen(), "", "")
	u.runde(ctx)
	v, err := u.Store.VersandLesen(ctx, u.job)
	if err != nil {
		t.Fatal(err)
	}
	u.uhr = v.Begonnen.Add(browserLimit - time.Second)
	var a *Abgelehnt
	if err := u.Klaeren(ctx, u.job, false); !errors.As(err, &a) || !a.Konflikt || u.detail().Stand != model.VersandUnklar {
		t.Errorf("zu früh: %v", err)
	}
	u.uhr = v.Begonnen.Add(browserLimit)
	if err := u.Klaeren(ctx, u.job, false); err != nil || u.detail().Stand != model.VersandBereit {
		t.Errorf("danach: %v", err)
	}
}

func TestFormularAenderungNachDerFreigabe(t *testing.T) {
	ctx := context.Background()
	for name, aendern := range map[string]func(u *umgebung){
		"neues Dossier": func(u *umgebung) { u.dossier(u.job) },
		"Beilagen":      func(u *umgebung) { u.beilagen = nil },
		"einzelne Datei": func(u *umgebung) {
			f, _ := u.Store.FormularLesen(ctx, u.job)
			p := filepath.Join(u.ordner(f.Auftrag), "lebenslauf.pdf")
			os.Chmod(p, 0o600)
			os.WriteFile(p, []byte("anders"), 0o600)
		},
		"andere Adresse": func(u *umgebung) {
			u.Store.BewerbungswegSetzen(ctx, u.job, model.Bewerbungsweg{Art: model.WegFormular, Adresse: formularURL + "2", Fundstelle: "x", AusInserat: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, b := formularAufbau(t, "ein")
			u.freigeben(u.formularPruefen(), "", "")
			aendern(u)
			u.runde(ctx)
			if d := u.detail(); d.Stand != model.VersandEntwurf || len(b.gesendet) != 0 {
				t.Errorf("%+v, gesendet %v", d.VersandKurz, b.gesendet)
			}
		})
	}
	t.Run("vor der Prüfung", func(t *testing.T) {
		u, _ := formularAufbau(t, "ein")
		f := u.ausfuellen(model.FormularEingabe{})
		u.dossier(u.job)
		if err := u.FormularGeprueft(ctx, u.job, f.Pruefsumme); err == nil {
			t.Error("alte Unterlagen als geprüft gespeichert")
		}
		if z := u.detail().Formular.Zustand; z != model.FormularFehler {
			t.Errorf("Zustand %q", z)
		}
	})
}

// Der Browser-Dienst ist mit einem anderen Auftrag belegt. Was der Nutzer in dieser Zeit ändert, zählt noch.
func TestFormularAenderungBeimWarten(t *testing.T) {
	ctx := context.Background()
	for name, aendern := range map[string]func(u *umgebung) error{
		"nichts":   func(*umgebung) error { return nil },
		"Beilagen": func(u *umgebung) error { u.beilagen = nil; return nil },
		"Quelle":   func(u *umgebung) error { u.dos.quelle = "dossier:andere"; return nil },
		"Adresse": func(u *umgebung) error {
			return u.Store.BewerbungswegSetzen(ctx, u.job, model.Bewerbungsweg{Art: model.WegFormular, Adresse: formularURL + "2", Fundstelle: "x", AusInserat: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, b := formularAufbau(t, "ein")
			u.freigeben(u.formularPruefen(), "", "")
			u.zuletzt = u.uhr // ohne die regelmässige Kontrolle, gemeint ist die direkt vor dem Senden
			geprueft := make(chan struct{}, 9)
			u.dos.danach = func() { geprueft <- struct{}{} }
			u.browserFrei.Lock()
			fertig := make(chan struct{})
			go func() { defer close(fertig); u.runde(ctx) }()
			<-geprueft
			time.Sleep(50 * time.Millisecond) // jetzt wartet der Versand auf den Browser
			err := aendern(u)
			u.browserFrei.Unlock()
			<-fertig
			if err != nil {
				t.Fatal(err)
			}
			stand, n := model.VersandEntwurf, 0
			if name == "nichts" {
				stand, n = model.VersandVerschickt, 1
			}
			if d := u.detail(); d.Stand != stand || len(b.gesendet) != n {
				t.Errorf("%+v, gesendet %v", d.VersandKurz, b.gesendet)
			}
		})
	}
}

// Beim Herunterfahren wird das laufende Formular fertig, und nichts Neues beginnt.
func TestFormularHerunterfahren(t *testing.T) {
	ctx, ende := context.WithCancel(context.Background())
	defer ende()
	u, b := formularAufbau(t, "ein")
	u.freigeben(u.formularPruefen(), "", "")
	erste := u.job
	u.job = u.stelle("Zweite AG", "bewerbung@zweite.example")
	u.freigeben(u.pruefen(), "", "")
	begonnen, weiter := make(chan struct{}), make(chan struct{})
	b.beimSenden = func() { close(begonnen); <-weiter }
	go u.Laufend(ctx)
	<-begonnen
	ende()
	gewartet := make(chan struct{})
	go func() { defer close(gewartet); u.Warten() }()
	select {
	case <-gewartet:
		t.Error("nicht auf das laufende Formular gewartet")
	case <-time.After(100 * time.Millisecond):
	}
	close(weiter)
	<-gewartet
	u.erwarte(model.VersandGeplant, 0)
	u.job = erste
	u.erwarte(model.VersandVerschickt, 0)
}

func TestFormularFragen(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "ein")
	b.ergebnis = func(a model.FormularAuftrag) BrowserErgebnis {
		lohn := model.FormularFeld{ID: "lohn", Beschriftung: "Lohnvorstellung", Art: "text", Pflicht: true, Quelle: "offen", Schluessel: "lohnvorstellung"}
		stadt := model.FormularFeld{ID: "stadt", Beschriftung: "In welcher Gemeinde lebst du?", Art: "text", Quelle: "offen"}
		agb := model.FormularFeld{ID: "agb", Beschriftung: "Datenschutz", Art: "haken", Pflicht: true, Quelle: "offen", Einwilligung: true, Wert: "nein"}
		e := BrowserErgebnis{Zustand: "fragen", Grund: "«Lohnvorstellung»", Felder: []model.FormularFeld{lohn, stadt, agb}}
		if a.Antworten["lohn"]+a.Angaben["lohnvorstellung"] != "" && a.Einwilligungen["agb"] {
			e.Felder[0].Wert, e.Felder[0].Quelle = a.Antworten["lohn"], "antwort"
			e.Zustand, e.Fingerabdruck = "bereit", strings.Repeat("c", 64)
		}
		return e
	}
	// Das Modell bekommt nur Beschriftungen und Namen. Was nicht zur Wahl stand, zählt nicht.
	u.Zuordnen = func(_ context.Context, felder []model.FormularFeld, schluessel []string) (map[string]string, error) {
		if len(felder) != 2 || strings.Contains(strings.Join(schluessel, " "), "erika") {
			t.Errorf("Modell bekam %+v %v", felder, schluessel)
		}
		return map[string]string{"stadt": "ort", "lohn": "gibt es nicht", "agb": "ort"}, nil
	}
	if f := u.ausfuellen(model.FormularEingabe{}); f.Zustand != model.FormularFragen || u.detail().Stand != model.VersandFrageOffen {
		t.Fatalf("%+v", f)
	}
	if z := b.geprueft[1].Zuordnung; len(b.geprueft) != 2 || len(z) != 1 || z["stadt"] != "ort" {
		t.Errorf("Zuordnung: %v", z)
	}
	u.Zuordnen = nil
	f := u.ausfuellen(model.FormularEingabe{Antworten: map[string]string{"lohn": "nach Absprache"}, Einwilligungen: map[string]bool{"agb": true}, Merken: []string{"lohn", "agb"}})
	if f.Zustand != model.FormularBereit || !f.Felder[0].Gemerkt || f.Felder[2].Merkbar {
		t.Fatalf("%+v", f)
	}
	gemerkt, _ := u.Store.FormularAntworten(ctx)
	if len(gemerkt) != 1 || gemerkt["lohnvorstellung"] != "nach Absprache" {
		t.Errorf("gemerkt: %v", gemerkt)
	}
	// Eine Antwort ohne Merken vergisst die alte. Frühere Antworten dieses Formulars bleiben.
	u.ausfuellen(model.FormularEingabe{Antworten: map[string]string{"lohn": "80'000"}})
	if gemerkt, _ = u.Store.FormularAntworten(ctx); len(gemerkt) != 0 || !b.geprueft[len(b.geprueft)-1].Einwilligungen["agb"] {
		t.Errorf("gemerkt: %v, Auftrag %+v", gemerkt, b.geprueft[len(b.geprueft)-1])
	}
}

func TestFormularNichtErlaubt(t *testing.T) {
	ctx := context.Background()
	u, b := formularAufbau(t, "aus")
	if err := u.FormularPruefen(ctx, u.job, model.FormularEingabe{}); err == nil {
		t.Error("ausgefüllt, obwohl der Versand aus ist")
	}
	u, b = formularAufbau(t, "ein")
	if err := u.Store.BewerbungswegSetzen(ctx, u.job, model.Bewerbungsweg{}); err != nil {
		t.Fatal(err)
	}
	if err := u.Store.BewerbungswegVorschlagen(ctx, u.job, model.Bewerbungsweg{Art: model.WegFormular, Adresse: formularURL, Fundstelle: "https://muster-ag.example"}); err != nil {
		t.Fatal(err)
	}
	if err := u.FormularPruefen(ctx, u.job, model.FormularEingabe{}); err == nil {
		t.Error("unbestätigte Adresse geöffnet")
	}
	u.ausfuellen(model.FormularEingabe{AdresseBestaetigt: true})
	if d := u.detail(); !d.WegBestaetigt || len(b.geprueft) != 1 {
		t.Errorf("Bestätigung fehlt: %+v", d)
	}
	u.Browser = nil
	if d := u.detail(); d.Stand != model.VersandVonHand || d.Formular.Pruefbar {
		t.Errorf("ohne Browser-Dienst: %+v", d.VersandKurz)
	}
	if err := u.FormularPruefen(ctx, u.job, model.FormularEingabe{}); err == nil {
		t.Error("ohne Browser-Dienst gestartet")
	}
}

func TestFormularUnterbrochen(t *testing.T) {
	ctx := context.Background()
	u, _ := formularAufbau(t, "ein")
	if _, err := u.Store.FormularBeginnen(ctx, u.job, model.FormularAuftrag{URL: formularURL}, false); err != nil {
		t.Fatal(err)
	}
	if err := u.FormularPruefen(ctx, u.job, model.FormularEingabe{}); err == nil {
		t.Error("zweiter Durchgang gleichzeitig")
	}
	if err := u.Store.FormulareAbgebrochen(ctx, time.Now().Add(time.Minute), "neu gestartet"); err != nil {
		t.Fatal(err)
	}
	if f := u.detail().Formular; f.Zustand != model.FormularFehler {
		t.Errorf("%+v", f)
	}
}

func TestBrowserClient(t *testing.T) {
	status, antwort := 200, `{"zustand":"bereit","screenshots":["aGFsbG8="]}`
	aufrufe := 0
	var mu sync.Mutex // der Server läuft in eigenen Goroutinen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		aufrufe++
		var e struct {
			Dateien       []browserDatei `json:"dateien"`
			Fingerabdruck string         `json:"fingerabdruck"`
		}
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil || r.Header.Get("Authorization") != "Bearer token" || e.Dateien[0].Inhalt != "UERG" || e.Fingerabdruck != "f" || r.URL.Path != "/absenden" {
			t.Errorf("Anfrage: %+v %v", e, err)
		}
		if status == 0 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(status)
		w.Write([]byte(antwort))
	}))
	defer srv.Close()
	c := NeuerBrowser(config.Browser{URL: srv.URL + "/", Token: "token"})
	senden := func() (BrowserErgebnis, error) {
		return c.Absenden(context.Background(), model.FormularAuftrag{Dateien: []model.FormularDatei{{Art: "gesamt"}}}, [][]byte{[]byte("PDF")}, "f")
	}
	if e, err := senden(); err != nil || e.Zustand != "bereit" || string(e.Screenshots[0]) != "hallo" {
		t.Fatalf("%+v %v", e, err)
	}
	var ng *nichtGesendet
	for s, sicher := range map[int]bool{400: true, 401: true, 409: true, 413: true, 500: false, 502: false, 302: false, 0: false} {
		mu.Lock()
		status, aufrufe = s, 0
		mu.Unlock()
		_, err := senden()
		mu.Lock()
		n := aufrufe
		mu.Unlock()
		if err == nil || errors.As(err, &ng) != sicher || n != 1 {
			t.Errorf("Status %d: %v, %d Aufrufe", s, err, n)
		}
		ng = nil
	}
	mu.Lock()
	status, antwort = 200, "kein JSON"
	mu.Unlock()
	if _, err := senden(); err == nil || errors.As(err, &ng) {
		t.Errorf("unlesbare Antwort: %v", err)
	}
	srv.Close()
	if _, err := senden(); !errors.As(err, &ng) {
		t.Errorf("Dienst weg: %v", err)
	}
	if NeuerBrowser(config.Browser{}) != nil {
		t.Error("ohne Adresse gibt es keinen Browser")
	}
}
