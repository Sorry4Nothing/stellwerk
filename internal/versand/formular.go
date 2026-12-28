package versand

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/profil"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	maxAntworten   = 200
	maxAntwort     = 10_000
	zuordnungLimit = 3 * time.Minute
)

func (d *Dienst) formularBereit() bool { return d.Browser != nil && d.Konfig.Modus != model.VersandAus }

// kannSenden sagt, ob der Weg dieser Bewerbung eingerichtet ist.
func (d *Dienst) kannSenden(art string) bool {
	if art == model.WegFormular {
		return d.Browser != nil
	}
	return d.eingerichtet()
}

// --- Ausfüllen ---

// FormularPruefen lässt den Browser-Dienst das Formular der Firma im Hintergrund ausfüllen, ohne es abzusenden.
func (d *Dienst) FormularPruefen(ctx context.Context, jobID int64, e model.FormularEingabe) error {
	if d.Browser == nil {
		return konflikt("Der Browser-Dienst ist nicht eingerichtet (STELLWERK_BROWSER_URL)")
	}
	if d.Konfig.Modus == model.VersandAus {
		return konflikt("Der Versand ist ausgeschaltet (STELLWERK_VERSAND)")
	}
	d.pruefen.Lock()
	defer d.pruefen.Unlock()
	v, alt, a, err := d.unterlagen(ctx, jobID)
	if err != nil {
		return err
	}
	if a.Weg.Art != model.WegFormular {
		return konflikt("Für diese Stelle kennt Stellwerk kein Online-Formular")
	}
	if !a.Weg.AusInserat && !a.Fest && !e.AdresseBestaetigt {
		return ungueltig("Bestätige zuerst die Adresse des Formulars")
	}
	f, err := d.Store.FormularLesen(ctx, jobID)
	if err != nil {
		return err
	}
	if f != nil && f.Zustand == model.FormularLaeuft {
		return konflikt("Das Formular wird gerade ausgefüllt")
	}

	auftrag := model.FormularAuftrag{URL: a.Weg.Adresse, Hosts: erlaubteHosts(a.Weg), Antworten: map[string]string{}, Einwilligungen: map[string]bool{},
		DossierVersion: v.DossierVersion, Beilagen: v.Beilagen, DateiName: v.DateiName, DateiPfad: v.DateiPfad, DateiGroesse: v.DateiGroesse,
		DateiHash: v.DateiHash, QuelleHash: v.QuelleHash}
	if f != nil && f.Auftrag.URL == auftrag.URL {
		maps.Copy(auftrag.Antworten, f.Auftrag.Antworten)
		maps.Copy(auftrag.Einwilligungen, f.Auftrag.Einwilligungen)
	}
	for id, w := range e.Antworten {
		if len([]rune(w)) > maxAntwort {
			return ungueltig(fmt.Sprintf("Eine Antwort darf höchstens %d Zeichen haben", maxAntwort))
		}
		auftrag.Antworten[id] = w
	}
	maps.Copy(auftrag.Einwilligungen, e.Einwilligungen)
	if len(auftrag.Antworten) > maxAntworten || len(auftrag.Einwilligungen) > maxAntworten {
		return ungueltig("Das sind zu viele Antworten")
	}
	if auftrag.Dateien, err = d.formularDateien(ctx, v); err != nil {
		return err
	}
	if f != nil {
		if err := d.merken(ctx, f.Felder, e); err != nil {
			return err
		}
	}
	if auftrag.Angaben, err = d.angaben(ctx); err != nil {
		return err
	}
	id, err := d.Store.FormularBeginnen(ctx, jobID, auftrag, e.AdresseBestaetigt)
	if errors.Is(err, store.ErrVersandLaeuft) {
		return konflikt("Diese Bewerbung ist schon geplant, unterwegs oder verschickt")
	}
	if err != nil {
		return err
	}
	d.aufraeumen(alt, v.DateiPfad)
	if f != nil {
		d.aufraeumen(&model.Versand{DateiPfad: f.Auftrag.DateiPfad}, v.DateiPfad)
	}
	d.laeufe.Add(1)
	go func() {
		defer d.laeufe.Done()
		d.formularLauf(d.Kontext, model.Formular{ID: id, JobID: jobID, Auftrag: auftrag})
	}()
	return nil
}

// formularLauf füllt das Formular aus und hält fest, was herauskam.
func (d *Dienst) formularLauf(ctx context.Context, f model.Formular) {
	dateien, err := d.formularLesen(f.Auftrag)
	var erg BrowserErgebnis
	if err == nil {
		erg, err = d.imBrowser(func() (BrowserErgebnis, error) { return d.Browser.Pruefen(ctx, f.Auftrag, dateien) })
	}
	// Übrige Felder darf das lokale Modell einer vorhandenen Angabe zuordnen. Es sieht nur deren Namen, nie die Werte.
	if err == nil && erg.Zustand == model.FormularFragen && d.Zuordnen != nil {
		if f.Auftrag.Zuordnung = d.zuordnen(ctx, erg.Felder, f.Auftrag); len(f.Auftrag.Zuordnung) > 0 {
			erg, err = d.imBrowser(func() (BrowserErgebnis, error) { return d.Browser.Pruefen(ctx, f.Auftrag, dateien) })
		}
	}
	f.Zustand, f.Grund, f.Felder, f.Fingerabdruck = erg.Zustand, einzeilig(erg.Grund), erg.Felder, erg.Fingerabdruck
	var ng *nichtGesendet
	switch {
	case errors.As(err, &ng):
		f.Zustand, f.Grund = model.FormularFehler, ng.grund
	case err != nil:
		f.Zustand, f.Grund = model.FormularFehler, "Das Ausfüllen wurde unterbrochen. Versuch es nochmals."
		d.Log.Warn("Formular ausfüllen", "stelle", f.JobID, "fehler", err)
	case f.Zustand == model.FormularBereit && f.Fingerabdruck != "", f.Zustand == model.FormularFragen, f.Zustand == model.FormularVonHand, f.Zustand == model.FormularFehler:
	default:
		f.Zustand, f.Grund = model.FormularFehler, "Der Browser-Dienst hat unverständlich geantwortet."
	}
	if f.Bilder, err = d.bilderAblegen(f.Auftrag, "bild", erg.Screenshots); err != nil {
		f.Zustand, f.Grund = model.FormularFehler, "Die Bilder des Formulars liessen sich nicht speichern."
		d.Log.Error("Formular: Bilder ablegen", "stelle", f.JobID, "fehler", err)
	}
	if err := d.Store.FormularErgebnis(context.WithoutCancel(ctx), f); err != nil {
		d.Log.Error("Formular: Ergebnis speichern", "stelle", f.JobID, "fehler", err)
	}
}

// imBrowser: der Dienst nimmt einen Auftrag zugleich.
func (d *Dienst) imBrowser(tun func() (BrowserErgebnis, error)) (BrowserErgebnis, error) {
	d.browserFrei.Lock()
	defer d.browserFrei.Unlock()
	return tun()
}

func (d *Dienst) zuordnen(ctx context.Context, felder []model.FormularFeld, a model.FormularAuftrag) map[string]string {
	var offen []model.FormularFeld
	for _, f := range felder {
		if _, beantwortet := a.Antworten[f.ID]; f.Quelle == "offen" && !beantwortet && !f.Einwilligung && (f.Art == "text" || f.Art == "datum") {
			offen = append(offen, f)
		}
	}
	if len(offen) == 0 {
		return nil
	}
	mit, ende := context.WithTimeout(ctx, zuordnungLimit)
	defer ende()
	z, err := d.Zuordnen(mit, offen, slices.Sorted(maps.Keys(a.Angaben)))
	if err != nil {
		d.Log.Warn("Formular: Zuordnung durch das Modell", "fehler", err)
		return nil
	}
	// Nur was wirklich zur Wahl stand.
	maps.DeleteFunc(z, func(id, schluessel string) bool {
		return a.Angaben[schluessel] == "" || !slices.ContainsFunc(offen, func(f model.FormularFeld) bool { return f.ID == id })
	})
	return z
}

// merken speichert oder vergisst Antworten für spätere Formulare. Einwilligungen gehören nie dazu.
func (d *Dienst) merken(ctx context.Context, felder []model.FormularFeld, e model.FormularEingabe) error {
	for _, f := range felder {
		w, beantwortet := e.Antworten[f.ID]
		if !beantwortet || f.Schluessel == "" || f.Einwilligung {
			continue
		}
		if !slices.Contains(e.Merken, f.ID) {
			w = ""
		}
		if err := d.Store.FormularAntwortMerken(ctx, f.Schluessel, strings.TrimSpace(w)); err != nil {
			return err
		}
	}
	return nil
}

var plzOrt = regexp.MustCompile(`^(?:CH-)?(\d{4}) (\S.*)$`)

// angaben sind die festen Angaben aus dem Profil und die gemerkten Antworten. Nichts davon ist geraten: was
// sich nicht eindeutig ergibt, fehlt, und das Formular fragt.
func (d *Dienst) angaben(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	pv, err := d.Store.ProfilAktuell(ctx)
	if err != nil && !errors.Is(err, store.ErrNichtGefunden) {
		return nil, err
	}
	if err == nil {
		var p profil.Profil
		if err := json.Unmarshal([]byte(pv.JSON), &p); err != nil {
			return nil, err
		}
		out["name"] = p.Name
		if teile := strings.Fields(p.Name); len(teile) == 2 { // sonst ist unklar, wo der Nachname beginnt
			out["vorname"], out["nachname"] = teile[0], teile[1]
		}
		out["email"], out["telefon"], out["ort"] = p.Angaben.Email, p.Angaben.Telefon, p.Angaben.Wohnort
		if m := plzOrt.FindStringSubmatch(strings.TrimSpace(p.Angaben.Wohnort)); m != nil {
			out["plz"], out["ort"] = m[1], m[2]
		}
		out["sprachen"], out["ausweis"], out["pensum"], out["verfügbar_ab"] = p.Angaben.Sprachen, p.Angaben.Ausweis, p.Angaben.Pensum, p.Angaben.VerfuegbarAb
	}
	gemerkt, err := d.Store.FormularAntworten(ctx)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, gemerkt)
	maps.DeleteFunc(out, func(_, w string) bool { return strings.TrimSpace(w) == "" })
	return out, nil
}

// erlaubteHosts: das Formular selbst und die Seite, auf der seine Adresse stand.
func erlaubteHosts(w model.Bewerbungsweg) []string {
	var out []string
	for _, adresse := range []string{w.Adresse, w.Fundstelle} {
		u, err := url.Parse(adresse)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || model.PortalHostGesperrt(u.Hostname()) || slices.Contains(out, u.Hostname()) {
			continue
		}
		out = append(out, u.Hostname())
	}
	return out
}

// --- Dateien ---

var dateiTypen = map[string]string{".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}

// formularDateien friert neben der ganzen Bewerbung auch ihre Teile ein: manche Formulare wollen sie einzeln.
func (d *Dienst) formularDateien(ctx context.Context, v model.Versand) ([]model.FormularDatei, error) {
	person := strings.TrimPrefix(v.DateiName, "Bewerbung")
	out := []model.FormularDatei{{Art: "gesamt", Name: v.DateiName, Typ: "application/pdf", Datei: filepath.Base(v.DateiPfad), SHA256: v.DateiHash}}
	gesamt := v.DateiGroesse
	dazu := func(art, name, quelle, datei string) error {
		typ, ok := dateiTypen[strings.ToLower(filepath.Ext(quelle))]
		if !ok {
			return ungueltig("«" + name + "» lässt sich nicht an ein Formular anhängen, nur PDF, PNG und JPG")
		}
		b, err := os.ReadFile(quelle)
		if err != nil {
			return err
		}
		gesamt += int64(len(b))
		if len(b) > maxAnhang {
			return ungueltig("«" + name + "» ist grösser als 15 MB")
		}
		out = append(out, model.FormularDatei{Art: art, Name: name, Typ: typ, Datei: datei, SHA256: fmt.Sprintf("%x", sha256.Sum256(b))})
		return festSchreiben(filepath.Join(filepath.Dir(d.pfad(v)), datei), b)
	}
	for _, t := range []struct{ art, name string }{{"anschreiben", "Anschreiben"}, {"lebenslauf", "Lebenslauf"}} {
		quelle, err := d.Dossiers.Datei(ctx, v.JobID, v.DossierVersion, t.art+"-pdf")
		if err != nil {
			return nil, err
		}
		if err := dazu(t.art, t.name+person, quelle, t.art+".pdf"); err != nil {
			return nil, err
		}
	}
	if len(v.Beilagen) > 0 {
		tmp, err := os.MkdirTemp("", "beilagen-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		pfade, err := d.BeilagenHolen(ctx, v.JobID, tmp)
		if err != nil {
			return nil, err
		}
		for i, p := range pfade {
			if err := dazu("beilage", filepath.Base(p), p, fmt.Sprintf("beilage-%d%s", i+1, strings.ToLower(filepath.Ext(p)))); err != nil {
				return nil, err
			}
		}
	}
	if len(out) > maxAnzahl {
		return nil, ungueltig(fmt.Sprintf("Für ein Formular gehen höchstens %d Beilagen", maxAnzahl-3))
	}
	if gesamt > maxAnhaenge || v.DateiGroesse > maxAnhang {
		return nil, ungueltig("Die Dateien sind zusammen zu gross für das Formular. Wähl weniger oder kleinere Beilagen")
	}
	return out, nil
}

// formularLesen liest die eingefrorenen Dateien und prüft jede gegen ihre Prüfsumme.
func (d *Dienst) formularLesen(a model.FormularAuftrag) ([][]byte, error) {
	out := make([][]byte, len(a.Dateien))
	for i, f := range a.Dateien {
		b, err := os.ReadFile(filepath.Join(d.ordner(a), filepath.Base(f.Datei)))
		if err != nil {
			return nil, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != f.SHA256 {
			return nil, &nichtGesendet{"Eine geprüfte Datei hat sich geändert."}
		}
		out[i] = b
	}
	return out, nil
}

func (d *Dienst) ordner(a model.FormularAuftrag) string {
	return filepath.Dir(d.pfad(model.Versand{DateiPfad: a.DateiPfad}))
}

func bildName(art string, nr int) string { return fmt.Sprintf("%s-%d.png", art, nr) }

func bildNamen(art string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = bildName(art, i+1)
	}
	return out
}

func (d *Dienst) bilderAblegen(a model.FormularAuftrag, art string, bilder [][]byte) (int, error) {
	for i, b := range bilder {
		if err := festSchreiben(filepath.Join(d.ordner(a), bildName(art, i+1)), b); err != nil {
			return 0, err
		}
	}
	return len(bilder), nil
}

// FormularBild liefert den Pfad eines Bildes. Nur Namen aus der Anzeige gelten.
func (d *Dienst) FormularBild(ctx context.Context, jobID int64, name string) (string, error) {
	f, err := d.Store.FormularLesen(ctx, jobID)
	if err != nil {
		return "", err
	}
	if f == nil || !slices.Contains(append(bildNamen("bild", f.Bilder), bildNamen("beleg", f.Belege)...), name) {
		return "", store.ErrNichtGefunden
	}
	return filepath.Join(d.ordner(f.Auftrag), name), nil
}

// --- Prüfen ---

func (d *Dienst) formularAnzeige(ctx context.Context, f *model.Formular) (*model.FormularAnzeige, error) {
	out := &model.FormularAnzeige{Pruefbar: d.formularBereit(), Felder: []model.FormularFeldAnzeige{}, Bilder: []string{}, Belege: []string{}}
	if f == nil {
		return out, nil
	}
	gemerkt, err := d.Store.FormularAntworten(ctx)
	if err != nil {
		return nil, err
	}
	out.Zustand, out.Grund, out.GeprueftAm = f.Zustand, f.Grund, f.GeprueftAm
	out.Bilder, out.Belege = bildNamen("bild", f.Bilder), bildNamen("beleg", f.Belege)
	for _, x := range f.Felder {
		merkbar := x.Schluessel != "" && !x.Einwilligung
		x.Optionen = append([]string{}, x.Optionen...)
		out.Felder = append(out.Felder, model.FormularFeldAnzeige{FormularFeld: x, Merkbar: merkbar, Gemerkt: merkbar && gemerkt[x.Schluessel] != "" && gemerkt[x.Schluessel] == x.Wert})
	}
	if f.Zustand == model.FormularBereit {
		out.Pruefsumme = formularSumme(*f)
	}
	return out, nil
}

// formularSumme steht für genau das Ergebnis, das der Nutzer sieht.
func formularSumme(f model.Formular) string {
	b, _ := json.Marshal([]any{f.Auftrag, f.Felder, f.Fingerabdruck})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// formularVersand ist die Bewerbung, wie sie nach der Prüfung zur Freigabe bereitliegt.
func formularVersand(f model.Formular) (model.Versand, error) {
	a := f.Auftrag
	b, err := json.Marshal(model.FormularFreigabe{Auftrag: a, Fingerabdruck: f.Fingerabdruck})
	v := model.Versand{JobID: f.JobID, Art: model.WegFormular, Empfaenger: a.URL, Formular: string(b), DossierVersion: a.DossierVersion, Beilagen: a.Beilagen,
		DateiName: a.DateiName, DateiPfad: a.DateiPfad, DateiGroesse: a.DateiGroesse, DateiHash: a.DateiHash, QuelleHash: a.QuelleHash}
	v.Pruefsumme = pruefsumme(v)
	return v, err
}

// FormularGeprueft hält fest, dass der Nutzer genau dieses ausgefüllte Formular gesehen hat.
func (d *Dienst) FormularGeprueft(ctx context.Context, jobID int64, summe string) error {
	d.pruefen.Lock()
	defer d.pruefen.Unlock()
	f, err := d.Store.FormularLesen(ctx, jobID)
	if err != nil {
		return err
	}
	if f == nil || f.Zustand != model.FormularBereit {
		return konflikt("Lass das Formular zuerst ausfüllen")
	}
	if summe == "" || summe != formularSumme(*f) {
		return konflikt("Das Formular wurde inzwischen neu ausgefüllt. Prüf es nochmals")
	}
	if err := d.nichtVonHand(ctx, jobID); err != nil {
		return err
	}
	v, err := formularVersand(*f)
	if err != nil {
		return err
	}
	if grund, err := d.geaendert(ctx, v); err != nil {
		return err
	} else if grund != "" {
		return konflikt(grund + " Lass das Formular neu ausfüllen")
	}
	weg, err := d.Store.BewerbungswegLesen(ctx, jobID)
	if err != nil {
		return err
	}
	err = d.Store.VersandGeprueft(ctx, v, weg)
	if errors.Is(err, store.ErrVersandLaeuft) {
		return konflikt("Diese Bewerbung ist schon geplant oder verschickt")
	}
	return err
}

// --- Absenden ---

// formularSenden schickt ein freigegebenes Formular ab. Im Testbetrieb füllt es nur nochmals aus und vergleicht.
func (d *Dienst) formularSenden(ctx context.Context, v model.Versand) error {
	var frei model.FormularFreigabe
	if err := json.Unmarshal([]byte(v.Formular), &frei); err != nil {
		return err
	}
	dateien, err := d.formularLesen(frei.Auftrag)
	if err != nil {
		grund := "Eine geprüfte Datei hat sich geändert oder fehlt."
		return errors.Join(d.Store.FormularUngueltig(ctx, v.JobID, grund),
			d.Store.VersandZustand(ctx, v.ID, []string{model.VersandGeplant}, model.VersandEntwurf, grund+" Lass das Formular neu ausfüllen."))
	}
	_, err = d.imBrowser(func() (BrowserErgebnis, error) {
		// Erst jetzt ist der Browser frei, das dauert bis zu Minuten. Der Nutzer kann inzwischen etwas geändert oder
		// abgebrochen haben, darum hier nochmals die Kontrolle und die Sperre.
		if neu, err := d.auffrischen(ctx, v); err != nil || neu == nil || neu.Zustand != model.VersandGeplant {
			return BrowserErgebnis{}, err
		}
		if err := d.Store.VersandBeginnen(ctx, v, strings.ToLower(rand.Text())); err != nil {
			if errors.Is(err, store.ErrVersandLaeuft) {
				err = nil
			}
			return BrowserErgebnis{}, err
		}
		fest, ende := context.WithTimeout(context.WithoutCancel(ctx), browserLimit+time.Minute)
		defer ende()
		if v.Modus == model.VersandTest {
			return BrowserErgebnis{}, d.formularTesten(fest, v, frei, dateien)
		}
		erg, err := d.Browser.Absenden(fest, frei.Auftrag, dateien, frei.Fingerabdruck)
		return erg, d.formularGesendet(fest, v, frei, erg, err)
	})
	return err
}

const formularAnders = "Das Formular sieht anders aus als bei deiner Freigabe. Es ging nichts raus."

func (d *Dienst) formularTesten(ctx context.Context, v model.Versand, frei model.FormularFreigabe, dateien [][]byte) error {
	laeuft := []string{model.VersandLaeuft}
	erg, err := d.Browser.Pruefen(ctx, frei.Auftrag, dateien)
	switch {
	case err != nil:
		d.Log.Warn("Testlauf des Formulars", "stelle", v.JobID, "fehler", err)
		return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandFehlgeschlagen, "Der Testlauf ist gescheitert, der Browser-Dienst hat nicht richtig geantwortet. Es ging nichts raus.")
	case erg.Zustand == model.FormularVonHand:
		return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandVonHand, einzeilig(erg.Grund))
	case erg.Zustand != model.FormularBereit || erg.Fingerabdruck != frei.Fingerabdruck:
		return d.formularVerfallen(ctx, v)
	}
	return d.Store.VersandGetestet(ctx, v.ID)
}

func (d *Dienst) formularVerfallen(ctx context.Context, v model.Versand) error {
	return errors.Join(d.Store.FormularUngueltig(ctx, v.JobID, formularAnders),
		d.Store.VersandZustand(ctx, v.ID, []string{model.VersandLaeuft}, model.VersandEntwurf, formularAnders+" Lass es neu ausfüllen."))
}

// formularGesendet hält das Ergebnis fest. Nur eine klare Antwort zählt, alles andere ist «unklar».
func (d *Dienst) formularGesendet(ctx context.Context, v model.Versand, frei model.FormularFreigabe, erg BrowserErgebnis, err error) error {
	laeuft := []string{model.VersandLaeuft}
	var ng *nichtGesendet
	if errors.As(err, &ng) {
		d.Log.Warn("Formular nicht abgesendet", "stelle", v.JobID, "grund", ng.grund)
		return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandFehlgeschlagen, ng.grund+" Es ging nichts raus.")
	}
	if err != nil {
		d.Log.Warn("Formular: Antwort des Browser-Diensts fehlt", "stelle", v.JobID, "fehler", err)
		return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandUnklar, "Die Verbindung zum Browser-Dienst brach beim Absenden ab. Frag bei der Firma nach und entscheide.")
	}
	n, err := d.bilderAblegen(frei.Auftrag, "beleg", erg.Screenshots)
	if err == nil {
		err = d.Store.FormularBelege(ctx, v.JobID, n)
	}
	if err != nil {
		d.Log.Error("Formular: Beleg ablegen", "stelle", v.JobID, "fehler", err)
	}
	switch {
	case erg.Zustand == "verschickt" && erg.Abgesendet:
		d.Log.Info("Bewerbung über Formular verschickt", "stelle", v.JobID)
		return d.Store.VersandVerschickt(ctx, v, d.jetzt(), "Über das Online-Formular verschickt ("+formularHost(v)+")")
	case erg.Zustand == "abgebrochen" && !erg.Abgesendet:
		return d.formularVerfallen(ctx, v)
	case erg.Zustand == model.FormularVonHand && !erg.Abgesendet:
		return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandVonHand, einzeilig(erg.Grund))
	}
	grund := einzeilig(erg.Grund)
	if grund == "" {
		grund = "Die Seite der Firma hat den Eingang nicht klar bestätigt."
	}
	return d.Store.VersandZustand(ctx, v.ID, laeuft, model.VersandUnklar, grund)
}

func formularHost(v model.Versand) string {
	if u, err := url.Parse(v.Empfaenger); err == nil {
		return u.Hostname()
	}
	return ""
}

// formularStand liest den letzten Durchgang. Passt ein fertiges Ergebnis nicht mehr zu den Unterlagen, verfällt es hier.
func (d *Dienst) formularStand(ctx context.Context, jobID int64) (*model.Formular, error) {
	f, err := d.Store.FormularLesen(ctx, jobID)
	if err != nil || f == nil || f.Zustand != model.FormularBereit {
		return f, err
	}
	if v, err := d.Store.VersandLesen(ctx, jobID); err != nil || v != nil && v.Art == model.WegFormular && gesperrt(v.Zustand) {
		return f, err
	}
	v, err := formularVersand(*f)
	if err != nil {
		return nil, err
	}
	grund, err := d.geaendert(ctx, v)
	if err != nil || grund == "" {
		return f, err
	}
	if err := d.Store.FormularUngueltig(ctx, jobID, grund+" Lass das Formular neu ausfüllen."); err != nil {
		return nil, err
	}
	return d.Store.FormularLesen(ctx, jobID)
}
