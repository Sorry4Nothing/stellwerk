package bewertung

import (
	"context"
	"errors"
	"log/slog"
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
	Log        *slog.Logger
	Jetzt      func() time.Time // für Tests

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

// durchlauf bewertet alle offenen Stellen und hält das Ergebnis fest. Ist nichts offen, bleibt er still.
func (d *Dienst) durchlauf(ctx context.Context) {
	log := d.log()
	if _, err := d.Store.TextFehltMarkieren(ctx); err != nil {
		log.Error("Hinweis «Inserat-Text fehlt» setzen", "fehler", err)
	}
	jobs, err := d.Store.BewertungOffen(ctx, stapelGroesse)
	if err != nil {
		log.Error("Offene Stellen lesen", "fehler", err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	lauf := model.BewertungLauf{Start: d.jetzt().UTC()}
	abbruch := d.stapel(ctx, jobs, &lauf)
	ende := d.jetzt().UTC()
	lauf.Ende = &ende
	lauf.Fehler = fehlerText(abbruch, lauf.Geprueft-lauf.Bewertet)
	if err := d.Store.BewertungLaufSpeichern(context.WithoutCancel(ctx), lauf); err != nil {
		log.Error("Bewertungslauf speichern", "fehler", err)
	}
	// Eine Störung des Modell-Servers ist hier keine Störung der Suche: nur ein Hinweis im Log.
	log.Info("Bewertung beendet", "geprueft", lauf.Geprueft, "bewertet", lauf.Bewertet, "modell", lauf.Modell,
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

// stapel bewertet die Stellen nacheinander. Der Rückgabewert sagt, warum der Durchlauf vorzeitig endete.
func (d *Dienst) stapel(ctx context.Context, jobs []model.Job, lauf *model.BewertungLauf) error {
	log := d.log()
	if d.ProfilPfad == "" {
		return errKeinProfil
	}
	profil, err := dateiLesen(d.ProfilPfad, maxProfilDatei)
	if err != nil || profil == "" {
		log.Warn("Suchprofil nicht lesbar", "fehler", err)
		return errKeinProfil
	}
	system, err := systemPrompt(d.PromptPfad)
	if err != nil {
		log.Warn("Prompt-Datei nicht lesbar, der Standard gilt", "fehler", err)
	}
	var hart config.Vorfilter // nur K.o.-Wörter im Titel und Mindestpensum: Region und Stichwörter bleiben beim Vorfilter
	if d.Regeln != nil {
		r := d.Regeln(ctx)
		hart = config.Vorfilter{KoTitel: r.KoTitel, MinPensum: r.MinPensum}
	}

	st := &stapel{}
	defer func() { d.entladen(st.geladen) }()
	inFolge := 0
	for _, j := range jobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		lauf.Geprueft++
		// Harte Regeln prüft der Code, bevor das Modell etwas sieht, und nie danach dem Modell zuliebe.
		if erg, grund := vorfilter.Pruefen(hart, j); erg == model.VorfilterAus {
			if err := d.Store.VorfilterSetzen(ctx, j.ID, erg, grund); err != nil {
				log.Error("Vorfilter speichern", "stelle", j.ID, "fehler", err)
			}
			continue
		}

		a, modell, err := d.fragen(ctx, st, system, nutzerText(profil, j))
		switch {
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
		gesetzt, err := d.Store.BewertungSetzen(ctx, j.ID, match, passt, fehlt, modell)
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
func (d *Dienst) fragen(ctx context.Context, st *stapel, system, nutzer string) (Antwort, string, error) {
	var letzter error
	for versuch := 0; versuch < versuche; {
		if st.index >= len(d.Client.modelle) {
			return Antwort{}, "", ErrNichtLadbar
		}
		modell := d.Client.modelle[st.index]
		roh, err := d.Client.chat(ctx, modell, system, nutzer, keepAliveZwischen)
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
			if a, err = antwortLesen(roh); err == nil {
				return a, modell, nil
			}
		}
		if !errors.Is(err, ErrUnbrauchbar) {
			return Antwort{}, "", err // Server weg oder Abbruch: der Durchlauf endet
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
