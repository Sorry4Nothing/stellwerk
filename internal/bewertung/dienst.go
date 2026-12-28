package bewertung

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

const (
	stapelGroesse     = 100 // Stellen je Durchlauf; der Rest kommt beim nächsten
	versuche          = 2   // je Stelle und Durchlauf
	verworfenInFolge  = 3   // so viele unbrauchbare Stellen nacheinander beenden den Durchlauf
	keepAliveZwischen = "2m"
)

// Dienst bewertet Stellen im Hintergrund, eine nach der anderen. Er läuft in einer eigenen
// Goroutine, damit der Suchlauf nie auf das langsame Modell wartet.
type Dienst struct {
	Store      *store.Store
	Client     *Client
	ProfilPfad string                                 // Suchprofil (Markdown), Pflicht für die Bewertung
	PromptPfad string                                 // persönlicher System-Prompt, optional
	Regeln     func(context.Context) config.Vorfilter // wirksame K.o.-Wörter und Mindestpensum
	AlteNeu    bool                                   // Modell-Bewertungen ohne Fingerabdruck einmal neu bewerten (STELLWERK_LLM_ALTE_NEU=ja oder alle)
	ExternNeu  bool                                   // auch von aussen gesetzte Bewertungen überschreiben (STELLWERK_LLM_ALTE_NEU=alle)
	Log        *slog.Logger
	Jetzt      func() time.Time // für Tests

	// gescheitert merkt sich je Stelle, wann ihre Antwort zuletzt unbrauchbar war (laufende Nummer). Diese Stellen kommen
	// hinten dran, sonst blockieren sie die Warteschlange. Nur der laufende Durchlauf greift darauf zu.
	// shortcut: nur im Speicher, nach einem Neustart beginnt die Reihe von vorn. In die Datenbank, wenn das stört.
	gescheitert map[int64]int
	nummer      int

	laeuft atomic.Bool
	wg     sync.WaitGroup
}

// Eingerichtet sagt, ob es einen Dienst gibt. Ohne Adresse oder Modelle gibt es keinen.
func (d *Dienst) Eingerichtet() bool { return d != nil && d.Client != nil }

// Laeuft sagt, ob gerade ein Durchlauf arbeitet.
func (d *Dienst) Laeuft() bool { return d != nil && d.laeuft.Load() }

// Warten blockiert, bis ein laufender Durchlauf fertig ist (für Tests und das Herunterfahren).
func (d *Dienst) Warten() {
	if d != nil {
		d.wg.Wait()
	}
}

// Anstossen startet einen Durchlauf im Hintergrund und kehrt sofort zurück.
// Läuft schon einer, passiert nichts: die neuen Stellen holt dieser oder der nächste.
func (d *Dienst) Anstossen(ctx context.Context) {
	if !d.Eingerichtet() || !d.laeuft.CompareAndSwap(false, true) {
		return
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer d.laeuft.Store(false)
		d.durchlauf(ctx)
	}()
}

func (d *Dienst) jetzt() time.Time {
	if d.Jetzt != nil {
		return d.Jetzt()
	}
	return time.Now()
}

func (d *Dienst) log() *slog.Logger {
	if d.Log != nil {
		return d.Log
	}
	return slog.Default()
}

// neubewertungenJeLauf begrenzt, wie viele Stellen mit Match ein Durchlauf neu bewertet. Neue Stellen
// zählen nicht dazu: sie kommen zuerst und ohne diese Grenze.
const neubewertungenJeLauf = 20

// vorlage ist, was für alle Stellen eines Durchlaufs gleich ist.
type vorlage struct {
	profil, faehigkeiten, system string
	minPensum                    int
	promptFehler                 error // Prompt-Datei nicht lesbar, der Standard gilt
}

// vorlageLesen liest Suchprofil, Fähigkeiten (aus dem strukturierten Profil, nur die Kenntnisse) und Prompt.
func (d *Dienst) vorlageLesen(ctx context.Context) (vorlage, error) {
	var v vorlage
	if d.ProfilPfad == "" {
		return v, errKeinProfil
	}
	var err error
	if v.profil, err = dateiLesen(d.ProfilPfad, maxProfilDatei); err != nil || v.profil == "" {
		return v, errKeinProfil
	}
	v.system, v.promptFehler = systemPrompt(d.PromptPfad)
	if d.Regeln != nil {
		v.minPensum = d.Regeln(ctx).MinPensum
	}
	if v.faehigkeiten, err = faehigkeitenLesen(ctx, d.Store); err != nil {
		return v, fmt.Errorf("Fähigkeiten im Profil nicht lesbar: %w", err)
	}
	return v, nil
}

// neuKandidaten liefert alle Stellen mit Match, deren Fingerabdruck nicht mehr stimmt.
// Stellen ohne Fingerabdruck zählen nur mit AlteNeu, von aussen gesetzte nur mit ExternNeu.
func (d *Dienst) neuKandidaten(ctx context.Context, v vorlage) ([]store.NeuKandidat, error) {
	return d.Store.BewertungNeuKandidaten(ctx, d.AlteNeu, d.ExternNeu, -1, func(k store.NeuKandidat) bool {
		return k.Vorgemerkt || k.Alt.Gesamt == "" || neueEingabe(v.profil, v.faehigkeiten, v.system, v.minPensum, k.Job).fingerabdruck().Gesamt != k.Alt.Gesamt
	})
}

// Vorgemerkt sagt, wie viele Stellen mit Match auf eine Neubewertung warten, weil sich Profil, Fähigkeiten,
// Prompt oder Text geändert haben. Ist die Bewertung nicht eingerichtet oder das Profil nicht lesbar, ist es 0.
func (d *Dienst) Vorgemerkt(ctx context.Context) int {
	if !d.Eingerichtet() {
		return 0
	}
	v, err := d.vorlageLesen(ctx)
	if err != nil {
		return 0
	}
	k, err := d.neuKandidaten(ctx, v)
	if err != nil {
		return 0
	}
	return len(k)
}

// aufgabe ist eine Stelle, die zu bewerten ist. alt ist gesetzt, wenn sie schon einen Match hat.
type aufgabe struct {
	job model.Job
	alt *store.NeuKandidat
}

// merken hält fest, ob die Stelle eine brauchbare Antwort bekam.
func (d *Dienst) merken(id int64, brauchbar bool) {
	if brauchbar {
		delete(d.gescheitert, id)
		return
	}
	if d.gescheitert == nil {
		d.gescheitert = map[int64]int{}
	}
	d.nummer++
	d.gescheitert[id] = d.nummer
}

// durchlauf bewertet zuerst alle offenen Stellen, danach einige mit veralteter Bewertung, zuletzt die beim
// letzten Versuch gescheiterten, und hält das Ergebnis fest. Ist nichts zu tun, bleibt er still.
func (d *Dienst) durchlauf(ctx context.Context) {
	log := d.log()
	if _, err := d.Store.TextFehltMarkieren(ctx); err != nil {
		log.Error("Hinweis «Inserat-Text fehlt» setzen", "fehler", err)
	}
	neue, err := d.Store.BewertungOffen(ctx, -1)
	if err != nil {
		log.Error("Offene Stellen lesen", "fehler", err)
		return
	}
	if d.Regeln != nil { // passender Titel zuerst, sonst bleibt die Reihenfolge
		regeln, passt := d.Regeln(ctx), map[int64]bool{}
		for _, j := range neue {
			passt[j.ID] = vorfilter.TitelPasst(regeln, j)
		}
		slices.SortStableFunc(neue, func(a, b model.Job) int {
			switch {
			case passt[a.ID] == passt[b.ID]:
				return 0
			case passt[a.ID]:
				return -1
			}
			return 1
		})
	}
	slices.SortStableFunc(neue, func(a, b model.Job) int { return d.gescheitert[a.ID] - d.gescheitert[b.ID] })
	neue = neue[:min(stapelGroesse, len(neue))]
	v, verr := d.vorlageLesen(ctx)
	var alte []store.NeuKandidat
	if verr == nil {
		if alte, err = d.neuKandidaten(ctx, v); err != nil {
			log.Error("Stellen für die Neubewertung lesen", "fehler", err)
			alte = nil
		}
		slices.SortStableFunc(alte, func(a, b store.NeuKandidat) int { return d.gescheitert[a.Job.ID] - d.gescheitert[b.Job.ID] })
		alte = alte[:min(neubewertungenJeLauf, len(alte))]
	}
	if len(neue)+len(alte) == 0 {
		return
	}
	if verr != nil {
		log.Warn("Profil für die Bewertung nicht lesbar", "fehler", verr)
	} else if v.promptFehler != nil {
		log.Warn("Prompt-Datei nicht lesbar, der Standard gilt", "fehler", v.promptFehler)
	}
	aufgaben := make([]aufgabe, 0, len(neue)+len(alte))
	for _, j := range neue {
		aufgaben = append(aufgaben, aufgabe{job: j})
	}
	for i := range alte {
		aufgaben = append(aufgaben, aufgabe{job: alte[i].Job, alt: &alte[i]})
	}
	slices.SortStableFunc(aufgaben, func(a, b aufgabe) int { return d.gescheitert[a.job.ID] - d.gescheitert[b.job.ID] })

	lauf := model.BewertungLauf{Start: d.jetzt().UTC()}
	abbruch := verr
	if abbruch == nil {
		abbruch = d.stapel(ctx, v, aufgaben, &lauf)
	}
	ende := d.jetzt().UTC()
	lauf.Ende = &ende
	lauf.Fehler = fehlerText(abbruch, lauf.Geprueft-lauf.Bewertet)
	if err := d.Store.BewertungLaufSpeichern(context.WithoutCancel(ctx), lauf); err != nil {
		log.Error("Bewertungslauf speichern", "fehler", err)
	}
	// Eine Störung des Modell-Servers ist hier keine Störung der Suche: nur ein Hinweis im Log.
	log.Info("Bewertung beendet", "geprueft", lauf.Geprueft, "bewertet", lauf.Bewertet, "neu_bewertet", len(alte), "modell", lauf.Modell,
		"dauer", ende.Sub(lauf.Start).Round(time.Second).String(), "fehler", lauf.Fehler)
}

// fehlerText macht aus dem Abbruchgrund einen kurzen Satz fürs Dashboard (nie Inhalt von Inseraten).
func fehlerText(abbruch error, offengeblieben int) string {
	switch {
	case errors.Is(abbruch, ErrNichtErreichbar):
		return "Modell-Server nicht erreichbar"
	case errors.Is(abbruch, ErrNichtLadbar):
		return "Kein Modell ladbar (zu wenig freier Speicher?)"
	case errors.Is(abbruch, errKeinProfil):
		return "Suchprofil fehlt oder ist nicht lesbar"
	case errors.Is(abbruch, errZuVieleVerworfen):
		return "Mehrere Antworten in Folge unbrauchbar"
	case errors.Is(abbruch, context.Canceled):
		return "abgebrochen"
	case abbruch != nil:
		return "Bewertung gescheitert"
	case offengeblieben > 0:
		return "Einzelne Antworten unbrauchbar, neuer Versuch beim nächsten Lauf"
	}
	return ""
}

var (
	errKeinProfil       = errors.New("Suchprofil fehlt")
	errZuVieleVerworfen = errors.New("zu viele unbrauchbare Antworten")
)

// stapel ist der Zustand eines Durchlaufs: welches Modell gerade dran ist und welches geladen wurde.
type stapel struct {
	index   int    // Platz in der Modellliste; steigt, wenn ein Modell nicht ladbar ist
	geladen string // zuletzt angesprochenes Modell, das sich laden liess
}

// stapel bewertet die Aufgaben nacheinander. Der Rückgabewert sagt, warum der Durchlauf vorzeitig endete.
// Eine vorhandene Bewertung ändert sich erst, wenn eine gültige Antwort vorliegt: bei Fehler,
// unbrauchbarer Antwort oder Abbruch bleibt sie, wie sie war.
func (d *Dienst) stapel(ctx context.Context, v vorlage, aufgaben []aufgabe, lauf *model.BewertungLauf) error {
	log := d.log()
	var hart config.Vorfilter // nur K.o.-Wörter im Titel und Mindestpensum: Region und Stichwörter bleiben beim Vorfilter
	if d.Regeln != nil {
		r := d.Regeln(ctx)
		hart = config.Vorfilter{KoTitel: r.KoTitel, MinPensum: r.MinPensum}
	}

	st := &stapel{}
	defer func() { d.entladen(st.geladen) }()
	inFolge := 0
	for _, t := range aufgaben {
		j := t.job
		if err := ctx.Err(); err != nil {
			return err
		}
		lauf.Geprueft++
		// Harte Regeln prüft der Code, bevor das Modell etwas sieht, und nie danach dem Modell zuliebe.
		// Nur ein hartes «aus» (K.-o.-Wort im Titel) überspringt die Stelle. «vorbehalt» (etwa Pensum zu tief)
		// wird bewertet und bleibt «vorbehalt»: nie in «aus» umschreiben, sonst kippt sie nach jeder Neuprüfung.
		if erg, grund := vorfilter.Pruefen(hart, j); erg == model.VorfilterAus {
			if err := d.Store.VorfilterSetzen(ctx, j.ID, model.VorfilterAus, grund); err != nil {
				log.Error("Vorfilter speichern", "stelle", j.ID, "fehler", err)
			}
			continue
		}

		ein := neueEingabe(v.profil, v.faehigkeiten, v.system, v.minPensum, j)
		a, modell, err := d.fragen(ctx, st, ein)
		if err == nil || errors.Is(err, ErrUnbrauchbar) || errors.Is(err, ErrNichtLadbar) { // HTTP 500 kann auch an dieser einen Stelle liegen
			d.merken(j.ID, err == nil)
		}
		switch {
		case errors.Is(err, errPensum):
			log.Warn("Antwort verworfen: Pensum als Mangel genannt", "stelle", j.ID, "modell", st.geladen)
			continue
		case errors.Is(err, ErrUnbrauchbar):
			log.Warn("Antwort verworfen", "stelle", j.ID, "modell", st.geladen)
			if inFolge++; inFolge >= verworfenInFolge {
				return errZuVieleVerworfen
			}
			continue
		case err != nil:
			return err
		}
		inFolge = 0
		lauf.Modell = modell

		match, passt, fehlt := a.Regeln()
		e := store.BewertungErgebnis{Match: match, Passt: passt, Fehlt: fehlt, Modell: modell, Fingerabdruck: ein.fingerabdruck()}
		var gesetzt bool
		if t.alt == nil {
			gesetzt, err = d.Store.BewertungSetzen(ctx, j.ID, e)
		} else {
			gesetzt, err = d.Store.BewertungErsetzen(ctx, *t.alt, e, grundNeu(*t.alt, e.Fingerabdruck))
		}
		if err != nil {
			log.Error("Bewertung speichern", "stelle", j.ID, "fehler", err)
			continue
		}
		if gesetzt {
			lauf.Bewertet++
		}
	}
	return nil
}

// fragen stellt die Frage höchstens zweimal. Ein Modell, das sich nicht laden lässt (zu wenig Speicher),
// kostet keinen Versuch: das nächste, kleinere kommt dran und bleibt es für den Rest des Durchlaufs.
// Der nächste Durchlauf beginnt wieder beim grössten, denn bis dahin ist vielleicht wieder Platz.
func (d *Dienst) fragen(ctx context.Context, st *stapel, ein eingabe) (Antwort, string, error) {
	var letzter error
	nutzer := ein.nutzerText()
	for versuch := 0; versuch < versuche; {
		if st.index >= len(d.Client.modelle) {
			return Antwort{}, "", ErrNichtLadbar
		}
		modell := d.Client.modelle[st.index]
		roh, err := d.Client.chat(ctx, modell, ein.system, nutzer, keepAliveZwischen)
		if errors.Is(err, ErrNichtLadbar) {
			d.log().Warn("Modell nicht ladbar, das nächste kommt dran", "modell", modell, "fehler", err)
			st.index++
			continue
		}
		if !errors.Is(err, ErrNichtErreichbar) {
			st.geladen = modell // auch nach Zeitlimit oder Abbruch kann das Modell noch geladen sein
		}
		if err == nil {
			var a Antwort
			if a, err = ein.lesen(roh); err == nil {
				return a, modell, nil
			}
		}
		if !errors.Is(err, ErrUnbrauchbar) {
			return Antwort{}, "", err // Server weg oder Abbruch: der Durchlauf endet
		}
		if errors.Is(err, errPensum) {
			nutzer = ein.nutzerText() + nachfrage
		}
		versuch++
		letzter = err
	}
	return Antwort{}, "", letzter
}

// entladen wirft das Modell aus dem Speicher, damit der RAM für anderes frei wird. Ein Fehler hier
// ist harmlos: das Modell läuft nach keep_alive ohnehin aus.
func (d *Dienst) entladen(modell string) {
	if modell == "" {
		return
	}
	ctx, abbrechen := context.WithTimeout(context.Background(), 30*time.Second)
	defer abbrechen()
	if err := d.Client.entladen(ctx, modell); err != nil {
		d.log().Warn("Modell entladen fehlgeschlagen", "modell", modell, "fehler", err)
	}
}
