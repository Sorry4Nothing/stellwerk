// Paket versand verschickt geprüfte und freigegebene Bewerbungen per Mail oder Online-Formular, sofort oder zu einem geplanten
// Zeitpunkt. Eine Bewerbung geht höchstens einmal raus: vor dem Senden wechselt sie in der Datenbank von
// «geplant» auf «läuft», und aus «läuft» wird nie wieder von selbst gesendet.
package versand

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	// maxVerspaetung: so spät holt Stellwerk einen geplanten Versand noch nach (der Server war aus).
	maxVerspaetung = 2 * time.Hour
	takt           = 20 * time.Second
	pruefTakt      = 5 * time.Minute // so oft prüfen wir, ob geprüfte Bewerbungen noch zu ihren Dateien passen
	maxPlanung     = 365 * 24 * time.Hour
	maxBetreff     = 200
	maxText        = 10_000
	sendeLimit     = 3 * time.Minute
)

// Abgelehnt ist ein Grund, den der Nutzer sehen soll.
type Abgelehnt struct {
	Grund    string
	Konflikt bool // passt nicht zum aktuellen Zustand (409), sonst ist die Eingabe falsch (422)
}

func (a *Abgelehnt) Error() string { return a.Grund }

func ungueltig(grund string) error { return &Abgelehnt{Grund: grund} }
func konflikt(grund string) error  { return &Abgelehnt{Grund: grund, Konflikt: true} }

// Dossiers ist, was der Versand vom Dossier-Dienst braucht.
type Dossiers interface {
	Bewerbung(ctx context.Context, jobID int64, version int) (model.BewerbungPDF, error)
	Datei(ctx context.Context, jobID int64, version int, format string) (string, error)
	Quelle(ctx context.Context, jobID int64, version int) (string, error)
}

// Angaben zum Bau des Dienstes.
type Angaben struct {
	Store    *store.Store
	Dossiers Dossiers
	Beilagen func(ctx context.Context, jobID int64) (model.BeilagenWahl, error)
	// BeilagenHolen kopiert die gewählten Beilagen in einen Ordner, für Formulare mit eigenen Feldern dafür.
	BeilagenHolen func(ctx context.Context, jobID int64, ziel string) ([]string, error)
	Browser       Browser // füllt Online-Formulare aus, nil = nicht eingerichtet
	// Zuordnen fragt das lokale Modell, welche Angabe (nur ihr Name) in welches Feld gehört, nil = ohne Modell.
	Zuordnen    func(ctx context.Context, felder []model.FormularFeld, schluessel []string) (map[string]string, error)
	Kontext     context.Context // endet mit dem Programm, für Arbeit im Hintergrund
	DatenOrdner string
	Konfig      config.Versand
	Zone        *time.Location
	Ziel        func(ctx context.Context) int  // Monatsziel aus den Einstellungen
	Nachweis    func(ctx context.Context) bool // Nachweis der Arbeitsbemühungen eingeschaltet? nil = nein
	// Gesendet sucht die Message-ID im Ordner «Gesendet» des Postfachs.
	Gesendet func(ctx context.Context, messageID string) (bool, error)
	Log      *slog.Logger
}

// Dienst prüft, plant und verschickt.
type Dienst struct {
	Angaben
	jetzt   func() time.Time
	senden  func(ctx context.Context, von, an string, mail []byte) error
	pause   time.Duration // zwischen zwei Blicken in «Gesendet»
	pruefen sync.Mutex    // nur eine Prüfung gleichzeitig: sie baut und kopiert Dateien
	anstoss chan struct{}
	fertig  chan struct{}
	zuletzt time.Time // letzte Kontrolle der geprüften Bewerbungen

	browserFrei sync.Mutex
	laeufe      sync.WaitGroup // Formulare, die gerade ausgefüllt werden
	start       time.Time
}

// Neu baut den Dienst. Ohne Laufend verschickt er nichts.
func Neu(a Angaben) *Dienst {
	if a.Kontext == nil {
		a.Kontext = context.Background()
	}
	return &Dienst{Angaben: a, start: time.Now(), jetzt: time.Now, senden: smtpVersand{a.Konfig, nil}.senden, pause: 10 * time.Second,
		anstoss: make(chan struct{}, 1), fertig: make(chan struct{})}
}

func (d *Dienst) eingerichtet() bool {
	return model.MailGueltig(d.Konfig.User) && d.Konfig.Passwort != ""
}

// --- Anzeige ---

// Kurz liefert den Stand der Stellen. Fehlt eine Stelle, gibt es für sie nichts zu verschicken.
func (d *Dienst) Kurz(ctx context.Context, jobs []model.Job) (map[int64]model.VersandKurz, error) {
	ids := make([]int64, len(jobs))
	for i, j := range jobs {
		ids[i] = j.ID
	}
	angaben, err := d.Store.VersandAngaben(ctx, ids)
	if err != nil {
		return nil, err
	}
	liste, err := d.Store.VersandListe(ctx)
	if err != nil {
		return nil, err
	}
	zeilen := map[int64]*model.Versand{}
	for i := range liste {
		zeilen[liste[i].JobID] = &liste[i]
	}
	formulare, err := d.Store.FormularStaende(ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64]model.VersandKurz{}
	for _, j := range jobs {
		if k, ok := kurz(j, zeilen[j.ID], angaben[j.ID], formulare[j.ID], d.formularBereit()); ok {
			out[j.ID] = k
		}
	}
	return out, nil
}

func offen(j model.Job) bool {
	return j.Status == model.StatusGefunden || j.Status == model.StatusDossierBereit
}

// kurz bestimmt den Stand aus Versand, Bewerbungsweg und dem letzten Durchgang im Formular (leer = keiner).
func kurz(j model.Job, v *model.Versand, a store.VersandAngabe, f model.Formular, formularBereit bool) (model.VersandKurz, bool) {
	k := model.VersandKurz{Stand: model.VersandEntwurf}
	if v != nil {
		k.TestAm = v.TestAm
		if v.Zustand == model.VersandVerschickt || v.Zustand == model.VersandLaeuft || v.Zustand == model.VersandUnklar || offen(j) && v.Zustand != model.VersandEntwurf {
			k.Stand, k.Grund, k.Zeitpunkt, k.VerschicktAm = v.Zustand, v.Grund, v.Zeitpunkt, v.VerschicktAm
			k.Empfaenger, k.Pruefsumme = v.Empfaenger, v.Pruefsumme
			return k, true
		}
	}
	switch {
	case !offen(j):
		k.Grund = "Diese Stelle ist schon weiter, es gibt nichts zu verschicken."
		return k, false
	case a.Version == 0:
		k.Grund = "Es gibt noch kein Dossier."
		return k, false
	case !a.Erzeugt:
		k.Grund = "Word und PDF zur neuesten Version des Dossiers fehlen noch."
	case v != nil && v.Grund != "":
		k.Grund = v.Grund
	case a.Weg.Art == model.WegKeiner:
		k.Stand, k.Grund = model.VersandVonHand, "Stellwerk hat keine Adresse für die Bewerbung gefunden."
	case a.Weg.Art == model.WegFormular && !formularBereit:
		k.Stand, k.Grund = model.VersandVonHand, "Diese Firma nimmt Bewerbungen über ihr Online-Formular an."
	case a.Weg.Art == model.WegFormular:
		switch f.Zustand {
		case model.FormularLaeuft:
			k.Grund = "Das Online-Formular wird gerade ausgefüllt."
		case model.FormularFragen:
			k.Stand, k.Grund = model.VersandFrageOffen, "Im Online-Formular fehlen Angaben von dir."
		case model.FormularBereit:
			k.Grund = "Das Online-Formular ist ausgefüllt. Prüf es."
		case model.FormularVonHand:
			k.Stand, k.Grund = model.VersandVonHand, f.Grund
		case model.FormularFehler:
			k.Grund = f.Grund
		default:
			k.Grund = "Diese Firma hat ein Online-Formular. Lass es ausfüllen und prüf es."
		}
	case a.Weg.Art == "":
		k.Stand, k.Grund = model.VersandFrageOffen, "Der Empfänger fehlt."
	case !a.Weg.AusInserat && !a.Fest:
		k.Grund = "Die Adresse steht nicht im Inserat. Bestätige sie beim Prüfen."
	}
	return k, true
}

// Detail liefert alles für die Prüfansicht. Passt eine geprüfte Bewerbung nicht mehr zu ihren Dateien, verfällt sie hier.
func (d *Dienst) Detail(ctx context.Context, jobID int64) (model.VersandDetail, error) {
	out := model.VersandDetail{Modus: d.Konfig.Modus, Eingerichtet: d.eingerichtet()}
	j, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return out, err
	}
	v, err := d.Store.VersandLesen(ctx, jobID)
	if err != nil {
		return out, err
	}
	if v != nil && wartet(v.Zustand) {
		if v, err = d.auffrischen(ctx, *v); err != nil {
			return out, err
		}
	}
	angaben, err := d.Store.VersandAngaben(ctx, []int64{jobID})
	if err != nil {
		return out, err
	}
	if angaben[jobID].Weg.Art == "" && offen(j) {
		// Sonst käme die Adresse aus dem Inserat erst mit dem nächsten Suchlauf.
		if _, err := d.Store.WegeAusTextNachtragen(ctx); err != nil {
			return out, err
		}
		if angaben, err = d.Store.VersandAngaben(ctx, []int64{jobID}); err != nil {
			return out, err
		}
	}
	a := angaben[jobID]
	var f *model.Formular
	if a.Weg.Art == model.WegFormular {
		if f, err = d.formularStand(ctx, jobID); err != nil {
			return out, err
		}
		if out.Formular, err = d.formularAnzeige(ctx, f); err != nil {
			return out, err
		}
		out.Eingerichtet = d.kannSenden(model.WegFormular)
	}
	if f == nil {
		f = &model.Formular{}
	}
	out.VersandKurz, _ = kurz(j, v, a, *f, d.formularBereit())
	out.Weg, out.WegBestaetigt = a.Weg, a.Fest
	if a.Erzeugt {
		out.DossierVersion = a.Version
	}
	if len(j.Fundorte) > 0 {
		out.Link = j.Fundorte[0].URL
	}
	if v != nil {
		out.Empfaenger, out.Betreff, out.Text = v.Empfaenger, v.Betreff, v.Text
		if v.Zustand == model.VersandEntwurf && a.Weg.Art == model.WegMail {
			out.Empfaenger = a.Weg.Adresse // vielleicht inzwischen geändert
		}
		if v.Zustand != model.VersandEntwurf {
			out.Datei = &model.VersandDatei{Name: v.DateiName, Groesse: v.DateiGroesse, Gross: v.DateiGroesse >= model.GrosseBewerbung, Beilagen: append([]string{}, v.Beilagen...)}
		}
		if v.Art != model.WegFormular && v.Zustand != model.VersandEntwurf || gesperrt(v.Zustand) {
			return out, nil
		}
		// Beim Formular gibt es keine Mail. Der Vorschlag darunter gilt, falls der Nutzer doch per Mail schreiben will.
	}
	if v == nil && a.Weg.Art == model.WegMail {
		out.Empfaenger = a.Weg.Adresse
	}
	if a.Version == 0 {
		return out, nil
	}
	dos, err := d.Store.Dossier(ctx, jobID, a.Version)
	if err != nil {
		return out, err
	}
	// Dieselbe Anrede wie im Anschreiben. Ohne eigenes Anschreiben entscheidet das Inserat, im Zweifel «Sie».
	form := anschreiben.Form(j.Text)
	brief, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil {
		return out, err
	}
	if brief != nil && brief.Teile.Form != "" && !dos.Word {
		form = brief.Teile.Form
	}
	if v != nil && v.Art != model.WegFormular {
		// Hat der Brief inzwischen die andere Anrede, zieht ein unveränderter Vorschlag mit. Eigener Text bleibt.
		andere := model.AnredeDu
		if form == model.AnredeDu {
			andere = model.AnredeSie
		}
		if out.Text == anschreiben.Mailtext(andere, j.Titel, name(dos)) {
			out.Text = anschreiben.Mailtext(form, j.Titel, name(dos))
		}
		return out, nil
	}
	out.Betreff = kuerzen("Bewerbung als "+anschreiben.Titel(j.Titel), maxBetreff)
	out.Text = anschreiben.Mailtext(form, j.Titel, name(dos))
	return out, nil
}

// Monat zählt die in diesem Monat wirklich verschickten Bewerbungen, auch die von Hand verschickten.
func (d *Dienst) Monat(ctx context.Context) (model.VersandMonat, error) {
	j := d.jetzt().In(d.Zone)
	von := time.Date(j.Year(), j.Month(), 1, 0, 0, 0, 0, d.Zone)
	n, err := d.nachweisStand(ctx, von)
	out := model.VersandMonat{Modus: d.Konfig.Modus, Eingerichtet: d.eingerichtet(), Monat: n.Monat, Verschickt: n.Verschickt}
	if d.Ziel != nil {
		out.Ziel = d.Ziel(ctx)
	}
	if err != nil || !d.nachweisAktiv(ctx) {
		return out, err
	}
	out.Nachweis = &n
	if j.Day() <= nachweisFrist {
		v, err := d.nachweisStand(ctx, von.AddDate(0, -1, 0))
		if err != nil {
			return out, err
		}
		if v.Uebertragen < v.Verschickt {
			out.Vormonat = &v
		}
	}
	return out, nil
}

// Datei liefert den Pfad der eingefrorenen PDF und den Namen des Anhangs.
func (d *Dienst) Datei(ctx context.Context, jobID int64) (pfad, name string, err error) {
	v, err := d.Store.VersandLesen(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	if v == nil {
		return "", "", store.ErrNichtGefunden
	}
	return d.pfad(*v), v.DateiName, nil
}

func (d *Dienst) pfad(v model.Versand) string {
	return filepath.Join(d.DatenOrdner, "versand", filepath.Base(filepath.Dir(v.DateiPfad)), filepath.Base(v.DateiPfad))
}

// --- Prüfen und freigeben ---

// Geprueft speichert, was der Nutzer gesehen hat: Empfänger, Betreff, Text und die PDF als feste Kopie.
func (d *Dienst) Geprueft(ctx context.Context, jobID int64, empfaenger, betreff, text string) error {
	empfaenger, betreff = strings.TrimSpace(empfaenger), strings.TrimSpace(betreff)
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	_, host, _ := strings.Cut(empfaenger, "@")
	switch {
	case empfaenger == "":
		return ungueltig("Der Empfänger fehlt")
	case !model.MailGueltig(empfaenger):
		return ungueltig("Der Empfänger ist keine gültige Mail-Adresse")
	case model.PortalHostGesperrt(host):
		return ungueltig("Dieses Portal erlaubt keine automatischen Bewerbungen")
	case betreff == "" || len([]rune(betreff)) > maxBetreff || einzeilig(betreff) != betreff:
		return ungueltig(fmt.Sprintf("Der Betreff braucht eine Zeile mit höchstens %d Zeichen", maxBetreff))
	case text == "" || len([]rune(text)) > maxText:
		return ungueltig(fmt.Sprintf("Der Text darf nicht leer sein und höchstens %d Zeichen haben", maxText))
	}
	d.pruefen.Lock()
	defer d.pruefen.Unlock()
	v, alt, a, err := d.unterlagen(ctx, jobID)
	if err != nil {
		return err
	}
	v.Art, v.Empfaenger, v.Betreff, v.Text = model.WegMail, empfaenger, betreff, text
	v.Pruefsumme = pruefsumme(v)
	weg := a.Weg
	if weg.Art != model.WegMail || !strings.EqualFold(weg.Adresse, empfaenger) {
		weg = model.Bewerbungsweg{Art: model.WegMail, Fundstelle: "Von dir eingetragen"}
	}
	weg.Adresse = empfaenger
	if err := d.Store.VersandGeprueft(ctx, v, weg); err != nil {
		if errors.Is(err, store.ErrVersandLaeuft) {
			return konflikt("Diese Bewerbung ist schon geplant oder verschickt")
		}
		return err
	}
	d.aufraeumen(alt, v.DateiPfad)
	return nil
}

// unterlagen baut die PDF der Bewerbung und friert sie ein. alt ist der bisherige Versand der Stelle, nil ohne.
// Der Aufrufer hält d.pruefen.
func (d *Dienst) unterlagen(ctx context.Context, jobID int64) (v model.Versand, alt *model.Versand, a store.VersandAngabe, err error) {
	j, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return v, nil, a, err
	}
	if !offen(j) {
		return v, nil, a, konflikt("Diese Stelle ist schon weiter als «Dossier bereit»")
	}
	if err := d.nichtVonHand(ctx, jobID); err != nil {
		return v, nil, a, err
	}
	if alt, err = d.Store.VersandLesen(ctx, jobID); err != nil {
		return v, nil, a, err
	}
	if alt != nil && gesperrt(alt.Zustand) {
		return v, nil, a, konflikt("Diese Bewerbung ist schon geplant oder verschickt")
	}
	angaben, err := d.Store.VersandAngaben(ctx, []int64{jobID})
	if err != nil {
		return v, nil, a, err
	}
	a = angaben[jobID]
	if !a.Erzeugt {
		return v, nil, a, ungueltig("Erzeuge zuerst Word und PDF zur neuesten Version des Dossiers")
	}
	if a.NichtFrei {
		return v, nil, a, konflikt("Gib das Anschreiben zuerst frei")
	}
	dos, err := d.Store.Dossier(ctx, jobID, a.Version)
	if err != nil {
		return v, nil, a, err
	}
	b, err := d.Dossiers.Bewerbung(ctx, jobID, a.Version)
	if err != nil {
		return v, nil, a, err
	}
	quelle, err := d.Dossiers.Datei(ctx, jobID, a.Version, "bewerbung-pdf")
	if err != nil {
		return v, nil, a, err
	}
	v = model.Versand{JobID: jobID, DossierVersion: a.Version, Beilagen: b.Beilagen, DateiName: dateiname(name(dos)), DateiGroesse: b.Groesse,
		DateiHash: b.SHA256, QuelleHash: b.Quelle, DateiPfad: fmt.Sprintf("versand/%d-%s/bewerbung.pdf", jobID, b.SHA256[:12])}
	return v, alt, a, einfrieren(quelle, d.pfad(v), v.DateiHash)
}

// aufraeumen löscht eine nie verschickte ältere Kopie samt Bildern.
func (d *Dienst) aufraeumen(alt *model.Versand, neu string) {
	if alt != nil && alt.DateiPfad != "" && alt.DateiPfad != neu {
		_ = os.RemoveAll(filepath.Dir(d.pfad(*alt)))
	}
}

const grundVonHand = "Du hast diese Bewerbung im Nachweis als selbst verschickt eingetragen. Ist sie doch nicht raus, nimm das dort zurück und stell die Stelle wieder auf «Dossier bereit»."

// nichtVonHand lehnt ab, was der Nutzer schon selbst verschickt hat: eine Bewerbung geht nie zweimal raus.
func (d *Dienst) nichtVonHand(ctx context.Context, jobID int64) error {
	ja, err := d.Store.VonHandVerschickt(ctx, jobID)
	if ja {
		return konflikt(grundVonHand)
	}
	return err
}

func gesperrt(z string) bool {
	return z == model.VersandGeplant || z == model.VersandLaeuft || z == model.VersandVerschickt || z == model.VersandUnklar
}

// wartet: geprüft, aber noch nicht unterwegs. Nur dann kann die Prüfung verfallen.
func wartet(z string) bool {
	return z == model.VersandBereit || z == model.VersandGeplant || z == model.VersandFehlgeschlagen || z == model.VersandVerpasst
}

// Freigeben gibt geprüfte Bewerbungen frei, sofort (datum und zeit leer) oder auf einen Zeitpunkt in der Zeitzone des Servers.
func (d *Dienst) Freigeben(ctx context.Context, liste []model.Freigabe, datum, zeit string) ([]model.FreigabeErgebnis, error) {
	if d.Konfig.Modus == model.VersandAus {
		return nil, konflikt("Der Versand ist ausgeschaltet (STELLWERK_VERSAND)")
	}
	if !d.eingerichtet() && d.Browser == nil {
		return nil, konflikt("Die Zugangsdaten für den Mail-Server fehlen")
	}
	am := d.jetzt()
	if datum != "" || zeit != "" {
		var err error
		if am, err = zeitpunkt(datum, zeit, d.Zone); err != nil {
			return nil, err
		}
		if jetzt := d.jetzt(); am.Before(jetzt) {
			return nil, ungueltig("Dieser Zeitpunkt ist schon vorbei")
		} else if am.Sub(jetzt) > maxPlanung {
			return nil, ungueltig("Planen geht höchstens ein Jahr voraus")
		}
	}
	out := make([]model.FreigabeErgebnis, 0, len(liste))
	for _, f := range liste {
		e := model.FreigabeErgebnis{JobID: f.JobID, OK: true}
		if err := d.freigeben(ctx, f, am); err != nil {
			var ab *Abgelehnt
			if !errors.As(err, &ab) {
				return nil, err
			}
			e.OK, e.Fehler = false, ab.Grund
		}
		out = append(out, e)
	}
	d.anstossen()
	return out, nil
}

func (d *Dienst) freigeben(ctx context.Context, f model.Freigabe, am time.Time) error {
	v, err := d.Store.VersandLesen(ctx, f.JobID)
	if err != nil {
		return err
	}
	if v == nil {
		return konflikt("Prüf die Bewerbung zuerst")
	}
	if err := d.nichtVonHand(ctx, f.JobID); err != nil {
		return err
	}
	if wartet(v.Zustand) {
		if v, err = d.auffrischen(ctx, *v); err != nil {
			return err
		}
		if v.Zustand == model.VersandEntwurf {
			return konflikt(v.Grund)
		}
	}
	if f.Pruefsumme == "" || v.Pruefsumme != f.Pruefsumme {
		return konflikt("Die Bewerbung hat sich seit deiner Prüfung geändert. Prüf sie nochmals")
	}
	if !d.kannSenden(v.Art) {
		if v.Art == model.WegFormular {
			return konflikt("Der Browser-Dienst ist nicht eingerichtet (STELLWERK_BROWSER_URL)")
		}
		return konflikt("Die Zugangsdaten für den Mail-Server fehlen")
	}
	err = d.Store.VersandFreigeben(ctx, f.JobID, f.Pruefsumme, d.Konfig.Modus, am)
	if errors.Is(err, store.ErrVersandLaeuft) {
		return konflikt("Diese Bewerbung ist schon unterwegs oder verschickt")
	}
	return err
}

// Abbrechen nimmt einen geplanten Versand zurück. Läuft er schon, geht es nicht mehr.
func (d *Dienst) Abbrechen(ctx context.Context, jobID int64) error {
	v, err := d.Store.VersandLesen(ctx, jobID)
	if err != nil {
		return err
	}
	if v == nil {
		return store.ErrNichtGefunden
	}
	err = d.Store.VersandZustand(ctx, v.ID, []string{model.VersandGeplant}, model.VersandBereit, "")
	if errors.Is(err, store.ErrVersandLaeuft) {
		return konflikt("Diese Bewerbung ist nicht mehr geplant")
	}
	return err
}

// Klaeren ist der Entscheid des Nutzers, wenn unklar ist, ob die Mail rausging.
func (d *Dienst) Klaeren(ctx context.Context, jobID int64, verschickt bool) error {
	v, err := d.Store.VersandLesen(ctx, jobID)
	if err != nil {
		return err
	}
	if v == nil {
		return store.ErrNichtGefunden
	}
	if v.Zustand != model.VersandUnklar || v.Begonnen == nil {
		return konflikt("Bei dieser Bewerbung ist nichts zu klären")
	}
	// Nach einem Neustart kann der alte Auftrag im Browser-Dienst noch absenden. Eine neue Freigabe käme dann zu früh.
	if bis := v.Begonnen.Add(browserLimit); !verschickt && v.Art == model.WegFormular && d.jetzt().Before(bis) {
		return konflikt("Der Browser-Dienst kann noch am Absenden sein. Entscheide das ab " + bis.Add(time.Minute).In(d.Zone).Format("15:04") + " Uhr")
	}
	if verschickt {
		wie := "Per Mail an " + v.Empfaenger
		if v.Art == model.WegFormular {
			wie = "Über das Online-Formular (" + formularHost(*v) + ")"
		}
		err = d.Store.VersandVerschickt(ctx, *v, *v.Begonnen, wie+" verschickt (von dir bestätigt)")
	} else {
		err = d.Store.VersandZustand(ctx, v.ID, []string{model.VersandUnklar}, model.VersandBereit, "")
	}
	if errors.Is(err, store.ErrVersandLaeuft) {
		return konflikt("Bei dieser Bewerbung ist nichts zu klären")
	}
	return err
}

// --- Freigegeben ist genau das Gesehene ---

// pruefsumme bindet die Freigabe an Empfänger, Betreff, Text und Datei, beim Formular an alles, was hineinkommt. JSON trennt die Felder eindeutig.
func pruefsumme(v model.Versand) string {
	felder := []string{v.Empfaenger, v.Betreff, v.Text, v.DateiName, v.DateiHash}
	if v.Art == model.WegFormular {
		felder = append(felder, v.Formular) // Angaben, Antworten, alle Dateien und der Fingerabdruck
	}
	b, _ := json.Marshal(felder)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// auffrischen lässt eine geprüfte Bewerbung verfallen, wenn sich seither etwas geändert hat, und gibt den neuen Stand zurück.
func (d *Dienst) auffrischen(ctx context.Context, v model.Versand) (*model.Versand, error) {
	grund, err := d.geaendert(ctx, v)
	if err != nil || grund == "" {
		return &v, err
	}
	err = d.Store.VersandZustand(ctx, v.ID, []string{v.Zustand}, model.VersandEntwurf, grund+" Prüf die Bewerbung nochmals.")
	if err != nil && !errors.Is(err, store.ErrVersandLaeuft) {
		return nil, err
	}
	return d.Store.VersandLesen(ctx, v.JobID)
}

// geaendert nennt den Grund, warum v nicht mehr gilt, leer = alles wie geprüft.
func (d *Dienst) geaendert(ctx context.Context, v model.Versand) (string, error) {
	angaben, err := d.Store.VersandAngaben(ctx, []int64{v.JobID})
	if err != nil {
		return "", err
	}
	a := angaben[v.JobID]
	if a.Version != v.DossierVersion || !a.Erzeugt {
		return "Das Dossier hat eine neue Version.", nil
	}
	if a.NichtFrei {
		return "Das Anschreiben ist nicht mehr freigegeben.", nil
	}
	if a.Weg.Adresse != v.Empfaenger {
		return "Der Empfänger hat sich geändert.", nil
	}
	if hash, _, err := ablage.Pruefsumme(d.pfad(v)); err != nil || hash != v.DateiHash || pruefsumme(v) != v.Pruefsumme {
		return "Die geprüfte Datei hat sich geändert oder fehlt.", nil
	}
	wahl, err := d.Beilagen(ctx, v.JobID)
	if err != nil {
		return "", err
	}
	if !slices.Equal(wahl.Namen, v.Beilagen) {
		return "Die Auswahl der Beilagen hat sich geändert.", nil
	}
	quelle, err := d.Dossiers.Quelle(ctx, v.JobID, v.DossierVersion)
	if errors.Is(err, ablage.ErrNichtErreichbar) {
		// Das NAS ist gerade weg: keine Änderung bekannt, und verschickt wird ohnehin die feste Kopie.
		dossier, _, _ := strings.Cut(v.QuelleHash, ":")
		if d, _, _ := strings.Cut(quelle, ":"); d == dossier {
			return "", nil
		}
	} else if err != nil && ctx.Err() != nil {
		return "", err
	}
	if err != nil || quelle != v.QuelleHash {
		return "Das Dossier oder eine Beilage hat sich geändert.", nil
	}
	return "", nil
}

// einfrieren legt eine schreibgeschützte Kopie an und prüft sie gegen die erwartete Prüfsumme.
func einfrieren(quelle, ziel, hash string) error {
	if h, _, err := ablage.Pruefsumme(ziel); err == nil && h == hash {
		return nil // genau diese Datei liegt schon da
	}
	b, err := os.ReadFile(quelle)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != hash {
		return konflikt("Die PDF wurde gerade neu gebaut. Prüf die Bewerbung nochmals")
	}
	return festSchreiben(ziel, b)
}

func festSchreiben(ziel string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(ziel), 0o750); err != nil {
		return err
	}
	if err := os.Remove(ziel); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(ziel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

// --- Laufend ---

func (d *Dienst) anstossen() {
	select {
	case d.anstoss <- struct{}{}:
	default:
	}
}

// Laufend verschickt Fälliges, bis ctx endet. Nur diese eine Schleife sendet.
func (d *Dienst) Laufend(ctx context.Context) {
	defer close(d.fertig)
	if err := d.Store.FormulareAbgebrochen(ctx, d.start, "Der Server wurde beim Ausfüllen neu gestartet. Versuch es nochmals."); err != nil && ctx.Err() == nil {
		d.Log.Error("Versand: offene Formulare beenden", "fehler", err)
	}
	t := time.NewTicker(takt)
	defer t.Stop()
	for {
		d.runde(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-d.anstoss:
		}
	}
}

// Warten wartet nach dem Ende von ctx, bis eine begonnene Bewerbung fertig ist.
func (d *Dienst) Warten() {
	<-d.fertig
	d.laeufe.Wait()
}

func (d *Dienst) runde(ctx context.Context) {
	fehler := func(was string, err error) {
		// ErrVersandLaeuft: der Nutzer hat im selben Moment abgebrochen oder neu geplant, das gilt.
		if err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrVersandLaeuft) {
			d.Log.Error("Versand: "+was, "fehler", err)
		}
	}
	// Nur diese Schleife sendet: was hier noch «läuft», blieb nach einem Absturz oder Fehler liegen. Nie nochmals senden.
	liste, err := d.Store.VersandListe(ctx, model.VersandLaeuft)
	fehler("lesen", err)
	for _, v := range liste {
		if ctx.Err() != nil {
			return
		}
		fehler("abklären", d.abklaeren(ctx, v))
	}
	if kontrolle := d.jetzt(); kontrolle.Sub(d.zuletzt) >= pruefTakt {
		d.zuletzt = kontrolle
		liste, err = d.Store.VersandListe(ctx, model.VersandBereit, model.VersandGeplant, model.VersandFehlgeschlagen, model.VersandVerpasst)
		fehler("lesen", err)
		for _, v := range liste {
			_, err := d.auffrischen(ctx, v)
			fehler("kontrollieren", err)
		}
	}
	liste, err = d.Store.VersandListe(ctx, model.VersandGeplant)
	fehler("lesen", err)
	for _, v := range liste {
		if ctx.Err() != nil || v.Zeitpunkt.After(d.jetzt()) {
			return // die Liste ist nach Zeitpunkt sortiert
		}
		fehler("verschicken", d.verschicken(ctx, v))
	}
}

// verschicken bringt eine fällige Bewerbung raus oder sagt, warum nicht.
func (d *Dienst) verschicken(ctx context.Context, v model.Versand) error {
	geplant := []string{model.VersandGeplant}
	if d.jetzt().Sub(*v.Zeitpunkt) > maxVerspaetung {
		return d.Store.VersandZustand(ctx, v.ID, geplant, model.VersandVerpasst, "Der Server lief zur geplanten Zeit nicht oder konnte nicht senden. Gib die Bewerbung neu frei, wenn sie noch raus soll.")
	}
	if d.Konfig.Modus == model.VersandAus || !d.kannSenden(v.Art) {
		return nil // bleibt geplant, bis es verpasst ist
	}
	if v.Modus != d.Konfig.Modus {
		return d.Store.VersandZustand(ctx, v.ID, geplant, model.VersandBereit, "Der Versand wurde seit deiner Freigabe umgestellt. Gib die Bewerbung neu frei.")
	}
	j, err := d.Store.Job(ctx, v.JobID)
	if err != nil {
		return err
	}
	if !offen(j) {
		return d.Store.VersandZustand(ctx, v.ID, geplant, model.VersandEntwurf, "Der Status der Stelle hat sich geändert, darum ging nichts raus.")
	}
	if ja, err := d.Store.VonHandVerschickt(ctx, v.JobID); err != nil {
		return err
	} else if ja {
		return d.Store.VersandZustand(ctx, v.ID, geplant, model.VersandEntwurf, grundVonHand)
	}
	neu, err := d.auffrischen(ctx, v)
	if err != nil || neu.Zustand != model.VersandGeplant {
		return err
	}
	if v.Art == model.WegFormular {
		return d.formularSenden(ctx, v)
	}
	pdf, err := os.ReadFile(d.pfad(v))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(pdf)) != v.DateiHash {
		return nil // zwischen Prüfung und Lesen geändert: die nächste Runde lässt sie verfallen
	}
	dos, err := d.Store.Dossier(ctx, v.JobID, v.DossierVersion)
	if err != nil {
		return err
	}
	_, host, _ := strings.Cut(d.Konfig.User, "@")
	id := strings.ToLower(rand.Text()) + "@" + host
	an, betreff := v.Empfaenger, v.Betreff
	if v.Modus == model.VersandTest {
		an, betreff = d.Konfig.User, "[TEST] "+betreff
	}
	mail, err := bauen(mailAngaben{ID: id, Datum: d.jetzt().In(d.Zone), Name: name(dos), Von: d.Konfig.User, An: an, Betreff: betreff, Text: v.Text, Datei: v.DateiName, PDF: pdf})
	if err != nil {
		return err
	}
	if v.Modus == model.VersandEin {
		if err := festSchreiben(filepath.Join(filepath.Dir(d.pfad(v)), "gesendet.eml"), mail); err != nil {
			return err
		}
	}
	if err := d.Store.VersandBeginnen(ctx, v, id); err != nil {
		if errors.Is(err, store.ErrVersandLaeuft) {
			return nil // abgebrochen, neu geplant oder geändert
		}
		return err
	}
	v.MessageID = id

	// Ab hier zählt jede Sekunde: ein Neustart soll eine halb gesendete Mail nicht abbrechen.
	fest, ende := context.WithTimeout(context.WithoutCancel(ctx), sendeLimit)
	defer ende()
	err = d.senden(fest, d.Konfig.User, an, mail)
	am := d.jetzt()
	var unklar *unklarFehler
	var abgelehnt *Abgelehnt
	switch {
	case err == nil && v.Modus == model.VersandTest:
		return d.Store.VersandGetestet(fest, v.ID)
	case err == nil:
		d.Log.Info("Bewerbung verschickt", "stelle", v.JobID)
		return d.Store.VersandVerschickt(fest, v, am, "Per Mail an "+v.Empfaenger+" verschickt")
	case errors.As(err, &unklar):
		d.Log.Warn("Versand: Antwort des Servers fehlt", "stelle", v.JobID, "fehler", err)
		return d.abklaeren(ctx, v)
	case errors.As(err, &abgelehnt):
		d.Log.Warn("Versand gescheitert", "stelle", v.JobID, "grund", abgelehnt.Grund)
		return d.Store.VersandZustand(fest, v.ID, []string{model.VersandLaeuft}, model.VersandFehlgeschlagen, abgelehnt.Grund+" Es ging nichts raus.")
	}
	return err
}

// abklaeren entscheidet über eine begonnene Mail ohne Antwort: liegt sie im Ordner «Gesendet», ist sie raus.
// Sonst weiss es niemand sicher, und der Nutzer entscheidet.
func (d *Dienst) abklaeren(ctx context.Context, v model.Versand) error {
	if v.Modus == model.VersandTest {
		grund := "Der Testversand wurde unterbrochen. Schau im eigenen Postfach nach."
		if v.Art == model.WegFormular {
			grund = "Der Testlauf wurde unterbrochen."
		}
		return d.Store.VersandZustand(ctx, v.ID, []string{model.VersandLaeuft}, model.VersandBereit, grund)
	}
	if v.Art == model.WegFormular {
		return d.Store.VersandZustand(ctx, v.ID, []string{model.VersandLaeuft}, model.VersandUnklar,
			"Stellwerk wurde beim Absenden unterbrochen. Ob die Firma die Bewerbung hat, ist nicht sicher. Frag nach und entscheide.")
	}
	for i := range 3 {
		if i > 0 {
			select { // die Kopie erscheint oft erst nach ein paar Sekunden
			case <-ctx.Done():
				return ctx.Err() // bleibt «läuft», der nächste Start klärt es
			case <-time.After(d.pause):
			}
		}
		da, err := d.Gesendet(ctx, v.MessageID)
		if err != nil {
			d.Log.Warn("Versand: Ordner «Gesendet» nicht lesbar", "stelle", v.JobID, "fehler", err)
			continue
		}
		if da {
			am := d.jetzt()
			if v.Begonnen != nil {
				am = *v.Begonnen
			}
			return d.Store.VersandVerschickt(ctx, v, am, "Per Mail an "+v.Empfaenger+" verschickt (im Ordner «Gesendet» gefunden)")
		}
	}
	return d.Store.VersandZustand(ctx, v.ID, []string{model.VersandLaeuft}, model.VersandUnklar,
		"Die Verbindung brach beim Senden ab, und im Ordner «Gesendet» war die Mail nicht zu finden. Schau selbst nach und entscheide.")
}

// --- Hilfen ---

// zeitpunkt liest Datum und Uhrzeit in der Zone. Zeiten, die es wegen der Sommerzeit nicht gibt, lehnt es ab;
// gibt es eine zweimal (Ende der Sommerzeit), gilt die frühere.
func zeitpunkt(datum, zeit string, zone *time.Location) (time.Time, error) {
	const form = "2006-01-02 15:04"
	text := datum + " " + zeit
	t, err := time.ParseInLocation(form, text, zone)
	if err != nil {
		return t, ungueltig("Datum oder Uhrzeit ungültig")
	}
	if t.Format(form) != text {
		return t, ungueltig("Diese Uhrzeit gibt es an dem Tag nicht, die Uhr wird vorgestellt")
	}
	if frueher := t.Add(-time.Hour); frueher.Format(form) == text {
		t = frueher
	}
	return t, nil
}

func name(d model.Dossier) string {
	var s struct {
		Person struct {
			Name string `json:"name"`
		} `json:"person"`
	}
	_ = json.Unmarshal([]byte(d.JSON), &s) // beim Ablegen geprüft
	return einzeilig(s.Person.Name)
}

// einzeilig entfernt Zeilenumbrüche und Steuerzeichen.
func einzeilig(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)), " ")
}

func kuerzen(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max]))
	}
	return s
}

// dateiname ist der Name des Anhangs: «Bewerbung Vorname Name.pdf».
func dateiname(person string) string {
	sauber := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			return r
		}
		return ' '
	}, person)
	return strings.TrimSpace("Bewerbung "+kuerzen(strings.Join(strings.Fields(sauber), " "), 60)) + ".pdf"
}
