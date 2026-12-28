// Paket entwurf führt ein Anschreiben von der Stelle bis zur Freigabe: schreiben lassen, prüfen, drucken, ändern,
// freigeben. Es verschickt nichts. Freigegeben ist immer genau eine Dossier-Version mit genau diesen Dateien.
package entwurf

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

const (
	maxMuster    = 5                // so viele freigegebene Briefe dienen als Muster
	druckLimit   = 50 * time.Second // der Server beendet eine Anfrage nach 60 Sekunden
	druckGeduld  = 5 * time.Minute  // im Hintergrund wartet niemand
	schreibLimit = 30 * time.Minute // ein Brief braucht bis zu vier Fragen an ein grosses Modell
	maxZeile     = 200
	maxInserat   = 50_000
)

// Abgelehnt ist ein Grund, den der Nutzer sehen soll.
type Abgelehnt struct {
	Grund    string
	Konflikt bool // passt nicht zum aktuellen Zustand (409), sonst ist die Eingabe falsch (422)
}

func (a *Abgelehnt) Error() string { return a.Grund }

func ungueltig(grund string) error { return &Abgelehnt{Grund: grund} }
func konflikt(grund string) error  { return &Abgelehnt{Grund: grund, Konflikt: true} }

// Drucker macht aus Angaben und Brief die PDF (vorlage.Drucker).
type Drucker interface {
	Erzeugen(ctx context.Context, l angaben.Lebenslauf, brief *model.BriefFertig, foto []byte) (vorlage.Dateien, error)
}

// Dossiers verwahrt die fertigen Fassungen (dossier.Dienst).
type Dossiers interface {
	Fertig(ctx context.Context, jobID int64, jsonText string, d vorlage.Dateien) (model.Dossier, error)
	Datei(ctx context.Context, jobID int64, version int, format string) (string, error)
	Freigegeben(ctx context.Context, dossierID int64)
}

// Beilagen kennt die Dateien der Ablage und die Wahl je Stelle (ablage.Dienst).
type Beilagen interface {
	Beilagen() ([]model.Beilage, error)
	Wahl(ctx context.Context, jobID int64) (model.BeilagenWahl, error)
}

// Teile zum Bau des Dienstes.
type Teile struct {
	Store         *store.Store
	Angaben       *angaben.Speicher
	Dossiers      Dossiers
	Drucker       Drucker               // nil = Browser-Dienst nicht eingerichtet
	Schreiber     anschreiben.Schreiber // nil = kein lokales Modell
	Beilagen      Beilagen              // nil = keine Ablage
	Einstellungen func(context.Context) (model.Einstellungen, error)
	Kontext       context.Context // gilt für alles, was im Hintergrund läuft
	Zone          *time.Location
	Log           *slog.Logger
	Jetzt         func() time.Time
}

type Dienst struct {
	Teile
	mu       sync.Mutex // schützt Lesen und Schreiben eines Stands, auch während dem Drucken
	schreibt sync.Mutex // das Modell schreibt einen Brief zugleich
	laeufe   sync.WaitGroup
}

func Neu(t Teile) *Dienst {
	if t.Log == nil {
		t.Log = slog.Default()
	}
	if t.Jetzt == nil {
		t.Jetzt = time.Now
	}
	if t.Zone == nil {
		t.Zone = time.Local
	}
	return &Dienst{Teile: t}
}

// Warten wartet auf alles, was im Hintergrund läuft.
func (d *Dienst) Warten() { d.laeufe.Wait() }

func (d *Dienst) bereit() (model.AnschreibenBereit, angaben.Angaben, error) {
	b := model.AnschreibenBereit{Modell: d.Schreiber != nil}
	a, err := d.Angaben.Aktuell()
	switch {
	case err != nil:
		return b, a, err
	case !a.Vollstaendig():
		b.Fehlt = "Deine Angaben sind noch nicht vollständig. Lade lebenslauf.json, brief.json und foto.png hoch."
	case d.Drucker == nil:
		b.Fehlt = "Der Browser-Dienst ist nicht eingerichtet, ohne ihn gibt es kein PDF."
	default:
		b.Bereit = true
	}
	return b, a, nil
}

func (d *Dienst) vorgabe(ctx context.Context, a angaben.Angaben, j model.Job, t model.BriefTeile) (anschreiben.Vorgabe, error) {
	v := anschreiben.Vorgabe{Job: j, Teile: t, Jetzt: d.Jetzt().In(d.Zone)}
	if a.Brief != nil {
		v.Brief = *a.Brief
	}
	if a.Lebenslauf != nil {
		v.Lebenslauf = *a.Lebenslauf
	}
	e, err := d.Einstellungen(ctx)
	v.Floskeln, v.Sperrwoerter = e.Floskeln, e.Sperrwoerter
	return v, err
}

// --- Lesen ---

func (d *Dienst) Liste(ctx context.Context) (model.AnschreibenUebersicht, error) {
	out := model.AnschreibenUebersicht{Hoechstens: maxProTag, Stellen: []model.AnschreibenKurz{}}
	b, a, err := d.bereit()
	if err != nil {
		return out, err
	}
	out.AnschreibenBereit = b
	if out.Heute, err = d.Store.AnschreibenAutomatischSeit(ctx, d.heute()); err != nil {
		return out, err
	}
	alle, err := d.Store.AnschreibenOffen(ctx)
	if err != nil {
		return out, err
	}
	for _, s := range alle {
		j, err := d.Store.Job(ctx, s.JobID)
		if err != nil {
			return out, err
		}
		v, err := d.vorgabe(ctx, a, j, s.Teile)
		if err != nil {
			return out, err
		}
		if v, err = d.gedruckt(v, &s, a.Version); err != nil {
			return out, err
		}
		out.Stellen = append(out.Stellen, kurz(j, &s, v, b.Bereit))
	}
	return out, nil
}

// gedruckt setzt die Fassung der Angaben ein, aus der das PDF stammt: nur sie zählt für die Freigabe.
func (d *Dienst) gedruckt(v anschreiben.Vorgabe, s *model.Anschreiben, aktuell int) (anschreiben.Vorgabe, error) {
	if s == nil || s.AngabenVersion == 0 || s.AngabenVersion == aktuell {
		return v, nil
	}
	a, err := d.Angaben.Version(s.AngabenVersion)
	if err != nil {
		return v, err
	}
	if a.Brief != nil && a.Lebenslauf != nil {
		v.Brief, v.Lebenslauf = *a.Brief, *a.Lebenslauf
	}
	return v, nil
}

func kurz(j model.Job, s *model.Anschreiben, v anschreiben.Vorgabe, bereit bool) model.AnschreibenKurz {
	k := model.AnschreibenKurz{JobID: j.ID, Firma: j.Firma, Titel: j.Titel, Ort: j.Ort, Match: j.Match, Sperren: []string{}}
	if s == nil {
		return k
	}
	k.Zustand, k.Grund, k.Veraltet, k.Automatisch, k.DossierVersion, k.Geaendert = s.Zustand, s.Grund, s.Veraltet, s.Automatisch, s.DossierVersion, &s.Geaendert
	if bereit && (s.Zustand == model.AnschreibenEntwurf || s.Zustand == model.AnschreibenFehler) {
		k.Sperren = sperren(v)
	}
	return k
}

// sperren sagt, was die Freigabe verhindert. Ein fehlender Firmensatz und gemischte Anrede sind nur Hinweise:
// das eine ist erlaubt, das andere kann an einem festen Text des Nutzers liegen.
func sperren(v anschreiben.Vorgabe) []string {
	out := anschreiben.Sperren(v)
	for _, g := range anschreiben.PruefenBrief(v) {
		if !hinweis(g) && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

func hinweis(g string) bool { return g == "Firmensatz fehlt" || strings.HasSuffix(g, "gemischt") }

func hinweise(v anschreiben.Vorgabe) string {
	return strings.Join(slices.DeleteFunc(anschreiben.PruefenBrief(v), func(g string) bool { return !hinweis(g) }), ". ")
}

func (d *Dienst) Detail(ctx context.Context, jobID int64) (model.AnschreibenDetail, error) {
	var out model.AnschreibenDetail
	j, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return out, err
	}
	s, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil {
		return out, err
	}
	b, a, err := d.bereit()
	if err != nil {
		return out, err
	}
	var t model.BriefTeile
	if s != nil {
		t = s.Teile
	}
	v, err := d.vorgabe(ctx, a, j, t)
	if err != nil {
		return out, err
	}
	if s == nil {
		v.Teile = anschreiben.Vorbereiten(v) // Vorschau der Felder, gespeichert wird erst mit der ersten Änderung
	}
	t = v.Teile
	fassung, err := d.gedruckt(v, s, a.Version)
	if err != nil {
		return out, err
	}
	out = model.AnschreibenDetail{AnschreibenKurz: kurz(j, s, fassung, b.Bereit), AnschreibenBereit: b, InseratOK: inseratOK(j), Inserat: j.Text,
		Form: t.Form, Empfaenger: append([]string{}, t.Empfaenger...), Betreff: t.Betreff, Anrede: t.Anrede, Beispiel: t.Beispiel, Technik: t.Technik,
		Beispiele: []model.AnschreibenBeispiel{}, TechnikErlaubt: append([]string{}, v.Brief.Werdegang.TechnikErlaubt...),
		Einstieg: t.Einstieg, Firmensatz: t.Firmensatz, Regeln: model.AnschreibenRegeln(v.Brief.Regeln), Absaetze: []string{}}
	for _, b := range v.Brief.Beispiele {
		out.Beispiele = append(out.Beispiele, model.AnschreibenBeispiel(b))
	}
	if b.Bereit {
		out.Absaetze = anschreiben.Zusammensetzen(v).Absaetze
	}
	out.Beilagen = d.beilagen(ctx, j)
	if s != nil {
		out.FreigegebenAm = s.Freigegeben
		if s.Zustand == model.AnschreibenEntwurf && s.DossierVersion > 0 {
			if out.Pruefsumme, err = d.pruefsumme(ctx, jobID, s.DossierVersion); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func (d *Dienst) beilagen(ctx context.Context, j model.Job) model.AnschreibenBeilagen {
	out := model.AnschreibenBeilagen{Vorschlag: []string{}}
	if !inseratOK(j) {
		return out
	}
	var arten []string
	out.Stelle, arten = anschreiben.BeilagenVerlangt(j.Text)
	if out.Verlangt = out.Stelle != ""; !out.Verlangt || d.Beilagen == nil {
		return out
	}
	// Ist die Ablage weg, fehlt nur der Vorschlag. Die Ansicht der Beilagen meldet den Grund selbst.
	alle, err := d.Beilagen.Beilagen()
	if err != nil {
		return out
	}
	wahl, err := d.Beilagen.Wahl(ctx, j.ID)
	if err != nil {
		return out
	}
	var frei []string
	for _, b := range alle {
		if !slices.Contains(wahl.Namen, b.Name) {
			frei = append(frei, b.Name)
		}
	}
	out.Vorschlag = append(out.Vorschlag, anschreiben.BeilagenVorschlag(arten, frei)...)
	return out
}

// pruefsumme steht für genau diese Version mit genau diesen Dateien.
func (d *Dienst) pruefsumme(ctx context.Context, jobID int64, version int) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%d %d\n", jobID, version)
	for _, format := range []string{"gesamt-pdf", "anschreiben-pdf", "lebenslauf-pdf", "einspaltig-pdf"} {
		pfad, err := d.Dossiers.Datei(ctx, jobID, version, format)
		if errors.Is(err, model.ErrNichtErzeugt) || errors.Is(err, store.ErrNichtGefunden) {
			return "", nil // nichts da, nichts freizugeben
		}
		if err != nil {
			return "", err
		}
		summe, _, err := ablage.Pruefsumme(pfad)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(h, format, summe)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func inseratOK(j model.Job) bool {
	return j.TextRang >= model.TextRangPortal && strings.TrimSpace(j.Text) != ""
}

// --- Schreiben und ändern ---

// stand liest, was für eine Änderung nötig ist, und lehnt ab, was nicht geht. Der Aufrufer hält d.mu.
func (d *Dienst) stand(ctx context.Context, jobID int64) (s model.Anschreiben, v anschreiben.Vorgabe, a angaben.Angaben, err error) {
	j, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return s, v, a, err
	}
	if j.Status != model.StatusGefunden && j.Status != model.StatusDossierBereit {
		return s, v, a, konflikt("Diese Stelle ist schon weiter als «Dossier bereit»")
	}
	versand, err := d.Store.VersandLesen(ctx, jobID)
	if err != nil {
		return s, v, a, err
	}
	if versand != nil && slices.Contains([]string{model.VersandLaeuft, model.VersandVerschickt, model.VersandUnklar}, versand.Zustand) {
		return s, v, a, konflikt("Diese Bewerbung ist schon unterwegs oder verschickt")
	}
	b, a, err := d.bereit()
	if err != nil {
		return s, v, a, err
	}
	if !b.Bereit {
		return s, v, a, konflikt(b.Fehlt)
	}
	alt, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil {
		return s, v, a, err
	}
	s = model.Anschreiben{JobID: jobID}
	if alt != nil {
		s = *alt
	}
	if s.Zustand == model.AnschreibenLaeuft {
		return s, v, a, konflikt("Das Anschreiben wird gerade geschrieben")
	}
	v, err = d.vorgabe(ctx, a, j, s.Teile)
	v.Teile = anschreiben.Vorbereiten(v)
	return s, v, a, err
}

// Schreiben lässt das Modell im Hintergrund schreiben: teil "" alles ausser Texten von Hand, sonst nur diesen Teil.
func (d *Dienst) Schreiben(ctx context.Context, jobID int64, teil string) error {
	if teil != "" && teil != anschreiben.TeilEinstieg && teil != anschreiben.TeilFirmensatz {
		return ungueltig("Diesen Teil gibt es nicht")
	}
	return d.beginnen(ctx, jobID, teil, false)
}

func (d *Dienst) beginnen(ctx context.Context, jobID int64, teil string, automatisch bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, v, _, err := d.stand(ctx, jobID)
	if err != nil {
		return err
	}
	if d.Schreiber == nil {
		return konflikt("Das lokale Modell ist nicht eingerichtet. Schreib die Texte selbst.")
	}
	if !inseratOK(v.Job) {
		return ungueltig(model.HinweisTextFehlt)
	}
	s.Zustand, s.Grund, s.Freigegeben, s.Teile, s.Automatisch = model.AnschreibenLaeuft, "", nil, v.Teile, s.Automatisch || automatisch
	if err := d.Store.AnschreibenSpeichern(ctx, s); err != nil {
		return err
	}
	if automatisch {
		return nil // der Aufrufer schreibt selbst und wartet darauf
	}
	d.laeufe.Add(1)
	go func() {
		defer d.laeufe.Done()
		if err := d.lauf(d.Kontext, jobID, teil); err != nil {
			d.Log.Warn("Anschreiben", "stelle", jobID, "fehler", err)
		}
	}()
	return nil
}

// lauf schreibt und druckt. Der Fehler sagt, dass Modell oder Browser-Dienst gerade nicht gehen; der Stand ist dann
// schon gespeichert.
func (d *Dienst) lauf(ctx context.Context, jobID int64, teil string) error {
	d.schreibt.Lock()
	defer d.schreibt.Unlock()
	ctx, ende := context.WithTimeout(ctx, schreibLimit)
	defer ende()
	teile, modell, fehler := d.schreiben(ctx, jobID, teil)

	fest := context.WithoutCancel(ctx) // das Ergebnis festhalten, auch wenn das Programm gerade endet
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.Store.AnschreibenLesen(fest, jobID)
	if err != nil {
		return err
	}
	if s == nil || s.Zustand != model.AnschreibenLaeuft {
		return nil // inzwischen verworfen oder die Stelle ist weg
	}
	s.Zustand = model.AnschreibenEntwurf
	if fehler != nil {
		s.Grund = "Das Schreiben hat nicht geklappt. Versuch es nochmals."
		if errors.Is(fehler, anschreiben.ErrModell) {
			s.Grund = "Das Sprachmodell ist nicht erreichbar. Deine Texte sind unverändert."
		} else if errors.Is(fehler, anschreiben.ErrInseratFehlt) {
			s.Grund = model.HinweisTextFehlt
		}
		if s.DossierVersion == 0 {
			s.Zustand = model.AnschreibenFehler
		}
		return errors.Join(fehler, d.Store.AnschreibenSpeichern(fest, *s))
	}
	s.Teile = teile
	if modell != "" {
		s.Modell = modell
	}
	j, err := d.Store.Job(fest, jobID)
	if err != nil {
		return err
	}
	a, err := d.Angaben.Aktuell()
	if err != nil {
		return err
	}
	v, err := d.vorgabe(fest, a, j, teile)
	if err != nil {
		return err
	}
	mit, ende := context.WithTimeout(ctx, druckGeduld)
	defer ende()
	return d.drucken(mit, s, v, a)
}

func (d *Dienst) schreiben(ctx context.Context, jobID int64, teil string) (model.BriefTeile, string, error) {
	var nichts model.BriefTeile
	s, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil || s == nil {
		return nichts, "", err
	}
	j, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return nichts, "", err
	}
	a, err := d.Angaben.Aktuell()
	if err != nil {
		return nichts, "", err
	}
	v, err := d.vorgabe(ctx, a, j, s.Teile)
	if err != nil {
		return nichts, "", err
	}
	muster, err := d.Store.FreigegebeneBriefe(ctx, jobID, maxMuster)
	if err != nil {
		return nichts, "", err
	}
	for _, m := range muster {
		var t dossierText
		if json.Unmarshal([]byte(m), &t) == nil && len(t.Anschreiben.Absaetze) > 0 {
			v.Freigegeben = append(v.Freigegeben, strings.Join(t.Anschreiben.Absaetze, "\n\n"))
		}
	}
	return anschreiben.Schreiben(ctx, d.Schreiber, v, teil)
}

// dossierText ist der Text einer Dossier-Version aus der eigenen Vorlage. Der Lebenslauf steht nicht darin: seine
// Fassung bleibt unter dieser Nummer in den Angaben.
type dossierText struct {
	Vorlage int `json:"vorlage"`
	Person  struct {
		Name string `json:"name"`
	} `json:"person"`
	Angaben     int               `json:"angaben"`
	Anschreiben model.BriefFertig `json:"anschreiben"`
}

// drucken macht aus dem Stand eine neue Dossier-Version und speichert ihn. Der Aufrufer hält d.mu. Zurück kommt nur ein
// Fehler, der nicht am Brief liegt. Ohne PDF gibt es nichts freizugeben, die Texte bleiben trotzdem gespeichert.
func (d *Dienst) drucken(ctx context.Context, s *model.Anschreiben, v anschreiben.Vorgabe, a angaben.Angaben) error {
	fest := context.WithoutCancel(ctx)
	s.Freigegeben, s.AngabenVersion, s.Veraltet = nil, a.Version, false
	brief := anschreiben.Zusammensetzen(v)
	t := dossierText{Vorlage: 1, Angaben: a.Version, Anschreiben: brief}
	t.Person.Name = v.Lebenslauf.Person.Name
	text, err := json.Marshal(t)
	if err != nil {
		return err
	}
	dateien, err := d.Drucker.Erzeugen(ctx, v.Lebenslauf, &brief, a.Foto)
	if err != nil {
		s.Zustand, s.DossierVersion, s.Grund = model.AnschreibenFehler, 0, "Das PDF liess sich nicht erzeugen. Versuch es nochmals."
		var lang *vorlage.ZuLang
		var weg *vorlage.NichtErreichbar
		if errors.As(err, &lang) {
			s.Grund, err = lang.Error(), nil
		} else if errors.As(err, &weg) {
			s.Grund = weg.Grund
		} else if errors.Is(err, context.DeadlineExceeded) {
			s.Grund = "Das PDF brauchte zu lange. Deine Texte sind gespeichert, erzeuge es nochmals."
		}
		return errors.Join(err, d.Store.AnschreibenSpeichern(fest, *s))
	}
	dos, err := d.Dossiers.Fertig(fest, s.JobID, string(text), dateien)
	if err != nil {
		s.Zustand, s.DossierVersion, s.Grund = model.AnschreibenFehler, 0, "Das PDF liess sich nicht speichern. Versuch es nochmals."
		return errors.Join(err, d.Store.AnschreibenSpeichern(fest, *s))
	}
	s.Zustand, s.DossierVersion, s.Grund = model.AnschreibenEntwurf, dos.Version, hinweise(v)
	return d.Store.AnschreibenSpeichern(fest, *s)
}

// Aendern übernimmt Änderungen des Nutzers und druckt neu. Ohne Änderung entsteht das PDF mit den heutigen Angaben neu.
func (d *Dienst) Aendern(ctx context.Context, jobID int64, e model.AnschreibenAenderung) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, v, a, err := d.stand(ctx, jobID)
	if err != nil {
		return err
	}
	t := &v.Teile
	hand := func(feld string) {
		if !slices.Contains(t.VonHand, feld) {
			t.VonHand = append(slices.Clone(t.VonHand), feld)
		}
	}
	for _, f := range []struct {
		name, titel string
		neu         *string
		ziel        *string
	}{{"betreff", "Der Betreff", e.Betreff, &t.Betreff}, {"anrede", "Die Anrede", e.Anrede, &t.Anrede}} {
		if f.neu == nil {
			continue
		}
		w := strings.TrimSpace(*f.neu)
		if !zeileOK(w) {
			return ungueltig(fmt.Sprintf("%s braucht eine Zeile mit höchstens %d Zeichen", f.titel, maxZeile))
		}
		*f.ziel = w
		hand(f.name)
	}
	if e.Empfaenger != nil {
		zeilen := []string{}
		for _, z := range *e.Empfaenger {
			if z = strings.TrimSpace(z); z == "" {
				continue
			}
			if !zeileOK(z) || len(zeilen) == 6 {
				return ungueltig(fmt.Sprintf("Der Empfänger hat höchstens 6 Zeilen mit je %d Zeichen", maxZeile))
			}
			zeilen = append(zeilen, z)
		}
		if len(zeilen) == 0 {
			return ungueltig("Der Empfänger fehlt")
		}
		t.Empfaenger = zeilen
		hand("empfaenger")
	}
	if e.Beispiel != nil {
		if !slices.ContainsFunc(v.Brief.Beispiele, func(b angaben.Beispiel) bool { return b.ID == *e.Beispiel }) {
			return ungueltig("Dieses Beispiel gibt es nicht")
		}
		t.Beispiel = *e.Beispiel
		hand("beispiel")
	}
	if e.Technik != nil {
		if !slices.Contains(v.Brief.Werdegang.TechnikErlaubt, *e.Technik) {
			return ungueltig("Diese Technik steht nicht in deiner Liste")
		}
		t.Technik = *e.Technik
		hand("technik")
	}
	if e.Form != nil {
		if *e.Form != model.AnredeDu && *e.Form != model.AnredeSie {
			return ungueltig("Die Anrede ist «du» oder «sie»")
		}
		t.Form = *e.Form
		hand("form")
		v.Teile = anschreiben.Vorbereiten(v) // die Anrede zieht mit, ausser sie ist von Hand
		// Was das Modell in der anderen Form geschrieben hat, passt nicht mehr.
		for name, teil := range map[string]*model.BriefTeil{anschreiben.TeilEinstieg: &t.Einstieg, anschreiben.TeilFirmensatz: &t.Firmensatz} {
			if teil.Text != "" && teil.Von != model.TeilHand && len(anschreiben.PruefenTeil(v, name, *teil)) > 0 {
				*teil = model.BriefTeil{Hinweis: "Passt nicht mehr zur Anrede. Lass den Text neu schreiben."}
			}
		}
	}
	for _, f := range []struct {
		name string
		neu  *string
		ziel *model.BriefTeil
	}{{anschreiben.TeilEinstieg, e.Einstieg, &t.Einstieg}, {anschreiben.TeilFirmensatz, e.Firmensatz, &t.Firmensatz}} {
		if f.neu == nil {
			continue
		}
		w := strings.TrimSpace(*f.neu)
		if w == f.ziel.Text {
			continue
		}
		neu := model.BriefTeil{Text: w, Von: model.TeilHand}
		if w == "" {
			neu = model.BriefTeil{Hinweis: "Von dir geleert"}
		} else if g := anschreiben.PruefenTeil(v, f.name, neu); len(g) > 0 {
			return ungueltig(teilTitel(f.name) + ": " + strings.Join(g, "; "))
		}
		*f.ziel = neu
	}
	return d.uebernehmen(ctx, &s, v, a)
}

// TeileSetzen nimmt Einstieg und Firmensatz vom MCP-Server entgegen. Es gelten dieselben Prüfungen wie für das Modell,
// samt Beleg im Inserat. Texte von Hand ersetzt dieser Weg nicht.
func (d *Dienst) TeileSetzen(ctx context.Context, jobID int64, einstieg, firmensatz *model.BriefTeil) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, v, a, err := d.stand(ctx, jobID)
	if err != nil {
		return err
	}
	if !inseratOK(v.Job) {
		return ungueltig(model.HinweisTextFehlt)
	}
	if einstieg == nil && firmensatz == nil {
		return ungueltig("Einstieg oder Firmensatz fehlt")
	}
	var gruende []string
	for _, f := range []struct {
		name      string
		neu, ziel *model.BriefTeil
	}{{anschreiben.TeilEinstieg, einstieg, &v.Teile.Einstieg}, {anschreiben.TeilFirmensatz, firmensatz, &v.Teile.Firmensatz}} {
		if f.neu == nil {
			continue
		}
		if f.ziel.Von == model.TeilHand {
			return konflikt(teilTitel(f.name) + " ist von Hand geschrieben und bleibt")
		}
		neu := model.BriefTeil{Text: strings.TrimSpace(f.neu.Text), Beleg: strings.TrimSpace(f.neu.Beleg), Von: model.TeilMCP}
		if g := anschreiben.PruefenTeil(v, f.name, neu); len(g) > 0 {
			gruende = append(gruende, teilTitel(f.name)+": "+strings.Join(g, "; "))
		}
		*f.ziel = neu
	}
	if len(gruende) > 0 {
		return ungueltig(strings.Join(gruende, ". "))
	}
	return d.uebernehmen(ctx, &s, v, a)
}

func (d *Dienst) uebernehmen(ctx context.Context, s *model.Anschreiben, v anschreiben.Vorgabe, a angaben.Angaben) error {
	s.Teile = v.Teile
	mit, ende := context.WithTimeout(context.WithoutCancel(ctx), druckLimit)
	defer ende()
	if err := d.drucken(mit, s, v, a); err != nil {
		d.Log.Warn("Anschreiben drucken", "stelle", s.JobID, "fehler", err) // der Grund steht im Stand
	}
	return nil
}

func teilTitel(name string) string {
	if name == anschreiben.TeilFirmensatz {
		return "Firmensatz"
	}
	return "Einstieg"
}

func zeileOK(s string) bool {
	return s != "" && len([]rune(s)) <= maxZeile && !strings.ContainsFunc(s, unicode.IsControl)
}

// InseratText übernimmt den eingefügten Originaltext.
func (d *Dienst) InseratText(ctx context.Context, jobID int64, text string) error {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if n := len([]rune(text)); n < 100 || n > maxInserat {
		return ungueltig(fmt.Sprintf("Füg das ganze Inserat ein, zwischen 100 und %d Zeichen", maxInserat))
	}
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return ungueltig("Der Text enthält Steuerzeichen")
	}
	return d.Store.InseratTextSetzen(ctx, jobID, text)
}

// --- Freigeben und verwerfen ---

// Freigeben gilt für genau die Fassung, die der Nutzer gesehen hat.
func (d *Dienst) Freigeben(ctx context.Context, jobID int64, summe string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, v, a, err := d.stand(ctx, jobID)
	if err != nil {
		return err
	}
	if s.Zustand != model.AnschreibenEntwurf || s.DossierVersion == 0 {
		return konflikt("Hier gibt es nichts freizugeben")
	}
	v.Teile = s.Teile // geprüft wird, was im PDF steht
	if v, err = d.gedruckt(v, &s, a.Version); err != nil {
		return err
	}
	if g := sperren(v); len(g) > 0 {
		return konflikt("Noch nicht bereit: " + strings.Join(g, ", "))
	}
	alle, err := d.Store.Dossiers(ctx, jobID)
	if err != nil {
		return err
	}
	if len(alle) == 0 || alle[0].Version != s.DossierVersion {
		return konflikt("Es gibt inzwischen eine neuere Version des Dossiers. Erzeuge das PDF neu.")
	}
	jetzige, err := d.pruefsumme(ctx, jobID, s.DossierVersion)
	if err != nil {
		return err
	}
	if summe == "" || summe != jetzige {
		return konflikt("Das Anschreiben hat sich geändert. Schau es nochmals an.")
	}
	jetzt := d.Jetzt().UTC()
	s.Zustand, s.Freigegeben, s.Grund = model.AnschreibenFreigegeben, &jetzt, ""
	if err := d.Store.AnschreibenSpeichern(ctx, s); err != nil {
		return err
	}
	d.Dossiers.Freigegeben(ctx, alle[0].ID)
	return nil
}

// Verwerfen legt das Anschreiben weg, auch während das Modell schreibt. Die Texte bleiben.
func (d *Dienst) Verwerfen(ctx context.Context, jobID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.Store.AnschreibenLesen(ctx, jobID)
	if err != nil {
		return err
	}
	if s == nil {
		return store.ErrNichtGefunden
	}
	if s.Zustand != model.AnschreibenLaeuft {
		if _, _, _, err := d.stand(ctx, jobID); err != nil {
			return err
		}
	}
	s.Zustand, s.Grund, s.Freigegeben = model.AnschreibenVerworfen, "", nil
	return d.Store.AnschreibenSpeichern(ctx, *s)
}
