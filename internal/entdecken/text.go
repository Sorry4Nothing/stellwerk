package entdecken

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

const (
	// textFrist: pro Stelle versuchen wir höchstens einmal in dieser Zeit, den Text zu holen.
	textFrist = 7 * 24 * time.Hour
	// eigeneFrist gilt, wenn die Seite der Stelle bei der Firma bekannt ist: ein Abruf genügt.
	eigeneFrist = 24 * time.Hour
	// textMax: so viele Stellen mit bekannter Firma je Durchgang.
	textMax = 20
	// eigeneMax: so viele bekannte Stellenseiten je Durchgang.
	eigeneMax = 60
)

// TextSpeicher ist, was TextErgaenzer von der Datenbank braucht (store.Store).
type TextSpeicher interface {
	JobsOhneText(ctx context.Context, vor, vorEigene time.Time) ([]model.Job, error)
	Job(ctx context.Context, id int64) (model.Job, error)
	TextVersuchVermerken(ctx context.Context, id int64) error
	FirmenBekannt(ctx context.Context) ([]store.FirmaSeite, error)
	Quellen(ctx context.Context) ([]model.Quelle, error)
	QuelleZustandSetzen(ctx context.Context, id int64, zustand, grund string) error
	FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error
	StelleSpeichern(ctx context.Context, n model.NeueStelle) (model.Job, bool, error)
	BewerbungswegVorschlagen(ctx context.Context, jobID int64, w model.Bewerbungsweg) error
	WegeAusTextNachtragen(ctx context.Context) (int, error)
}

// TextErgaenzer holt den fehlenden Inserat-Text von Stellen bei der Firma: zuerst von der Seite der Stelle,
// wenn eine Firmen-Quelle sie nennt, sonst über die Karriereseite (Stellen aus Job-Mails). Er bestimmt, wohin die Bewerbung geht. Gesucht wird nur bei Firmen,
// die Stellwerk schon kennt (Firmenliste aus OpenStreetMap oder Firmen-Quelle); eine
// Websuche oder geratene Adressen gibt es nicht, und der Link aus der Mail wird nie
// abgerufen. Abgerufen wird nur über Client.
type TextErgaenzer struct {
	Speicher TextSpeicher
	Client   firmen.Holer
	Log      *slog.Logger
	Max      int // Vorgabe 20 Stellen je Durchgang
	Jetzt    func() time.Time
	// NachText läuft, nachdem eine Stelle ihren Text bekam (der Vorfilter prüft sie dann neu). Optional.
	NachText func(ctx context.Context, jobID int64)
	// Passt sagt, ob der Titel zum Suchprofil passt: diese Stellen kommen zuerst dran (optional).
	Passt func(model.Job) bool
}

// firmenseite ist, was Stellwerk von einer Firma kennt: Webseite, Karriereseite oder beides.
// quelleID ist 0, wenn es keine Quelle dazu gibt.
type firmenseite struct {
	name, host, ort, website, karriere string
	m                                  model.Merkmale // Firma und Ort
	quelleID                           int64
	gesperrt                           bool // nicht abrufen
}

// Ergaenzen geht die Stellen ohne Text durch, bei denen die letzte Suche mehr als
// sieben Tage her ist (mit bekannter Stellenseite: ein Tag). Eine Stelle bekommt nur dann Text, wenn auf der Karriereseite
// der Firma genau ein Text zu einer Stelle mit ähnlichem Titel gehört (model.Merkmale.GleicheStelle);
// im Zweifel bleibt sie, wie sie ist. Der Text der Firmenseite hat Rang 3 und ersetzt nach den Regeln aus
// model.TextErsetzt. Ohne Treffer wird eine allgemeine Adresse der Firma vorgeschlagen, sonst gilt der Weg
// als «keiner». Stellen mit Text bekommen ihren Weg aus dem Text, ohne Abruf.
func (t *TextErgaenzer) Ergaenzen(ctx context.Context) {
	if _, err := t.Speicher.WegeAusTextNachtragen(ctx); err != nil && ctx.Err() == nil {
		t.Log.Warn("Bewerbungswege aus Texten bestimmen fehlgeschlagen", "fehler", err)
	}
	jobs, err := t.Speicher.JobsOhneText(ctx, t.jetzt().Add(-textFrist), t.jetzt().Add(-eigeneFrist))
	if err != nil || len(jobs) == 0 {
		if err != nil && ctx.Err() == nil {
			t.Log.Warn("Stellen ohne Text lesen fehlgeschlagen", "fehler", err)
		}
		return
	}
	quellen, err := t.Speicher.Quellen(ctx)
	if err != nil {
		t.Log.Warn("Quellen lesen fehlgeschlagen", "fehler", err)
		return
	}
	eigene := eigeneQuellen(quellen)
	jobs = textReihenfolge(jobs, t.Passt, func(j model.Job) bool { return len(eigeneSeiten(j, eigene)) > 0 })
	bekannt, err := t.firmenseiten(ctx, quellen)
	if err != nil {
		t.Log.Warn("Firmenseiten lesen fehlgeschlagen", "fehler", err)
		return
	}
	grenze := t.Max
	if grenze <= 0 {
		grenze = textMax
	}
	h := &merker{h: t.Client, seiten: map[string]gemerkt{}, zu: map[string]error{}}
	versucht, ergaenzt, gelesen := 0, 0, 0
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		if seiten := eigeneSeiten(j, eigene); len(seiten) > 0 {
			if gelesen >= eigeneMax {
				continue
			}
			gelesen++
			fertig := t.eigeneLesen(ctx, h, j, seiten)
			if ctx.Err() != nil {
				return
			}
			if fertig {
				ergaenzt++
				t.vermerken(ctx, j.ID)
				continue
			}
		}
		if j.Vorfilter == model.VorfilterAus && vorfilter.Art(j.VorfilterGrund) != vorfilter.ArtTitelProfil {
			t.vermerken(ctx, j.ID) // aussortiert: die eigene Seite genügt, gesucht wird nicht
			continue
		}
		gesucht := model.NeueMerkmale(j.Firma, "", j.Ort)
		kandidaten := auswahl(bekannt, func(s *firmenseite) bool { return gesucht.GleicheFirma(s.m) })
		// Firma unbekannt oder gesperrt: nichts abrufen, nichts raten. Das zählt nicht zur Obergrenze.
		// shortcut: kommt die Firma erst danach in die Firmenliste, wartet die Stelle bis zu einer Woche;
		// den Versuch in FirmenErsetzen zurücksetzen, falls das stört.
		if slices.ContainsFunc(kandidaten, func(s *firmenseite) bool { return !s.gesperrt }) {
			if versucht >= grenze {
				continue
			}
			versucht++
		}
		n, weg := t.suchen(ctx, h, j, kandidaten)
		if ctx.Err() != nil {
			return // abgebrochen: keinen Versuch vermerken
		}
		if n.Text != "" {
			if _, _, err := t.Speicher.StelleSpeichern(ctx, n); err != nil {
				t.Log.Error("Text speichern", "stelle", j.ID, "fehler", err)
			} else {
				ergaenzt++
				if t.NachText != nil {
					t.NachText(ctx, j.ID)
				}
			}
		} else if err := t.wegFesthalten(ctx, j.ID, weg); err != nil {
			t.Log.Error("Bewerbungsweg speichern", "stelle", j.ID, "fehler", err)
		}
		t.vermerken(ctx, j.ID)
	}
	if versucht+gelesen > 0 {
		t.Log.Info("Fehlende Inserat-Texte gesucht", "versucht", versucht, "stellenseiten", gelesen, "ergaenzt", ergaenzt)
	}
}

func (t *TextErgaenzer) vermerken(ctx context.Context, id int64) {
	if err := t.Speicher.TextVersuchVermerken(ctx, id); err != nil {
		t.Log.Error("Versuch vermerken", "stelle", id, "fehler", err)
	}
}

// eigeneQuellen sind die Firmen-Quellen, die abgerufen werden dürfen.
func eigeneQuellen(quellen []model.Quelle) map[int64]*firmenseite {
	aus := map[int64]*firmenseite{}
	for _, q := range quellen {
		if q.Art == model.ArtFirma && q.Aktiv && q.Zustand != model.ZustandAngehalten {
			aus[q.ID] = &firmenseite{name: q.Name, host: hostSchluessel(q.Adresse), karriere: q.Adresse, quelleID: q.ID}
		}
	}
	return aus
}

type eigeneSeite struct {
	*firmenseite
	adresse string
}

// eigeneSeiten sind die Seiten der Stelle selbst, die eine Firmen-Quelle genannt hat. Links aus Mails und
// gesperrte Portale gehören nie dazu.
func eigeneSeiten(j model.Job, quellen map[int64]*firmenseite) (aus []eigeneSeite) {
	for _, f := range j.Fundorte {
		if s := quellen[f.QuelleID]; s != nil && !s.gesperrt && f.URL != "" && f.URL != s.karriere && !model.PortalGesperrt(f.URL) {
			aus = append(aus, eigeneSeite{s, f.URL})
		}
	}
	return aus
}

// eigeneLesen holt den Text von der Seite der Stelle. Gehört die Seite zu keiner Stelle, wird ihr Text ebenfalls
// gespeichert: daran erkennt der Vorfilter sie als «Keine ausgeschriebene Stelle», auch in späteren Läufen.
func (t *TextErgaenzer) eigeneLesen(ctx context.Context, h firmen.Holer, j model.Job, seiten []eigeneSeite) bool {
	for _, s := range seiten {
		if s.gesperrt {
			continue
		}
		n, keine, err := firmen.Stellenseite(ctx, h, model.Quelle{ID: s.quelleID, Name: s.name, Adresse: s.karriere}, s.adresse, j.Titel)
		if ctx.Err() != nil {
			return false
		}
		if hart(err) {
			t.sperren(ctx, s.firmenseite, err)
			continue
		}
		if err != nil {
			t.Log.Debug("Stellenseite nicht lesbar", "stelle", j.ID, "fehler", err)
			continue
		}
		if n.Text == "" {
			continue
		}
		neu := model.NeueStelle{Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, Text: n.Text, TextRang: model.TextRangFirmenseite,
			URL: s.adresse, QuelleID: s.quelleID}
		if !keine {
			neu.Weg = n.Weg
		}
		if _, _, err := t.Speicher.StelleSpeichern(ctx, neu); err != nil {
			t.Log.Error("Text speichern", "stelle", j.ID, "fehler", err)
			return false
		}
		if t.NachText != nil {
			t.NachText(ctx, j.ID)
		}
		return true
	}
	return false
}

// wegFesthalten speichert den Vorschlag. Ohne Vorschlag gilt «keiner», mit dem Link der Stelle als Fundstelle,
// damit der Nutzer dort von Hand weiterkommt.
func (t *TextErgaenzer) wegFesthalten(ctx context.Context, id int64, w model.Bewerbungsweg) error {
	if w.Art == "" {
		j, err := t.Speicher.Job(ctx, id)
		if err != nil {
			return err
		}
		w.Art = model.WegKeiner
		if len(j.Fundorte) > 0 {
			w.Fundstelle = j.Fundorte[0].URL
		}
	}
	return t.Speicher.BewerbungswegVorschlagen(ctx, id, w)
}

// suchen sucht die Stelle j bei den Firmen in kandidaten. Findet sich ihr Text, kommt er als n zurück (samt Weg
// von der Stellenseite, falls eindeutig). Sonst ist weg eine allgemeine Adresse der Firma oder leer.
func (t *TextErgaenzer) suchen(ctx context.Context, h firmen.Holer, j model.Job, kandidaten []*firmenseite) (n model.NeueStelle, weg model.Bewerbungsweg) {
	gelesen := map[*firmenseite][]string{}
	for _, s := range kandidaten {
		if s.gesperrt {
			continue
		}
		seiten, err := t.karriereseiten(ctx, h, s)
		for _, adresse := range seiten {
			if n, err = t.lesen(ctx, h, j, s, adresse); err != nil && !hart(err) {
				t.Log.Debug("Karriereseite nicht lesbar", "firma", j.Firma, "fehler", err)
				err = nil
			}
			if err != nil || ctx.Err() != nil {
				break
			}
			if n.Text != "" {
				return model.NeueStelle{Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, Text: n.Text, TextRang: model.TextRangFirmenseite,
					Weg: n.Weg, URL: n.URL, QuelleID: s.quelleID}, weg
			}
		}
		if ctx.Err() != nil {
			return model.NeueStelle{}, weg
		}
		if hart(err) {
			t.sperren(ctx, s, err)
			continue
		}
		gelesen[s] = seiten
	}
	if s := eineFirma(kandidaten, j.Ort); s != nil && !s.gesperrt {
		weg = t.allgemein(ctx, h, s, gelesen[s])
	}
	return model.NeueStelle{}, weg
}

// karriereseiten sind die Seiten, auf denen die Stellen der Firma stehen können: die bekannte Karriereseite,
// sonst die Links der Startseite (wie in der Firmenprüfung).
func (t *TextErgaenzer) karriereseiten(ctx context.Context, h firmen.Holer, s *firmenseite) ([]string, error) {
	if s.karriere != "" {
		return []string{s.karriere}, nil
	}
	start, err := firmen.Abrufen(ctx, h, s.website)
	if err != nil || start.Status != 200 {
		return nil, err
	}
	return karriereLinks(start.URL, start.Body), nil
}

// allgemein sucht eine allgemeine Bewerbungs- oder Kontaktadresse: auf den Karriereseiten, der Startseite und
// ihrer Kontaktseite. Verbietet robots.txt eine davon, bleibt sie ungelesen; eine Sperre beendet die Suche.
func (t *TextErgaenzer) allgemein(ctx context.Context, h firmen.Holer, s *firmenseite, karriere []string) model.Bewerbungsweg {
	lesen := func(adresse string, auchEinzelne bool) (*crawler.Antwort, string) {
		if s.gesperrt || ctx.Err() != nil {
			return nil, ""
		}
		a, err := firmen.Abrufen(ctx, h, adresse)
		if errors.Is(err, crawler.ErrGesperrt) {
			t.sperren(ctx, s, err)
		}
		if err != nil || a.Status != 200 {
			return nil, ""
		}
		return a, firmen.AllgemeineMail(a, s.host, auchEinzelne)
	}
	vorschlag := func(a *crawler.Antwort, mail string) model.Bewerbungsweg {
		return model.Bewerbungsweg{Art: model.WegMail, Adresse: mail, Fundstelle: a.URL}
	}
	for _, k := range karriere {
		// Eine einzelne Adresse auf der Karriereseite gehört oft zu einer anderen Stelle.
		if a, mail := lesen(k, false); mail != "" {
			return vorschlag(a, mail)
		}
	}
	start := s.website
	if start == "" {
		start = s.karriere
	}
	a, mail := lesen(start, s.website != "")
	if mail != "" {
		return vorschlag(a, mail)
	}
	if a == nil {
		return model.Bewerbungsweg{}
	}
	for _, k := range firmen.KontaktLinks(a) {
		if b, mail := lesen(k, true); mail != "" {
			return vorschlag(b, mail)
		}
	}
	return model.Bewerbungsweg{}
}

func auswahl(l []*firmenseite, passt func(*firmenseite) bool) (aus []*firmenseite) {
	for _, s := range l {
		if passt(s) {
			aus = append(aus, s)
		}
	}
	return aus
}

// eineFirma: tragen mehrere Firmen denselben Namen, gilt für einen allgemeinen Vorschlag nur die eine am Ort
// der Stelle. nil: nicht eindeutig. Einträge mit Webseite gehen vor, eine blosse Quelle nennt oft nur das
// Bewerbungssystem.
func eineFirma(kandidaten []*firmenseite, ort string) *firmenseite {
	if mit := auswahl(kandidaten, func(s *firmenseite) bool { return s.website != "" }); len(mit) > 0 {
		kandidaten = mit
	}
	if len(kandidaten) > 1 {
		stadt := model.NeueMerkmale("", "", ort).Stadt
		kandidaten = auswahl(kandidaten, func(s *firmenseite) bool {
			return stadt != "" && model.NeueMerkmale("", "", s.ort).Stadt == stadt
		})
	}
	if len(kandidaten) != 1 {
		return nil
	}
	return kandidaten[0]
}

// lesen sucht auf der Karriereseite adresse die eine Stelle, die zu j passt. Leerer Text heisst: nichts Eindeutiges gefunden.
func (t *TextErgaenzer) lesen(ctx context.Context, h firmen.Holer, j model.Job, s *firmenseite, adresse string) (model.NeueStelle, error) {
	gesucht := model.NeueMerkmale(j.Firma, j.Titel, j.Ort)
	// Die Firma ist über die Liste schon bestimmt; verglichen werden Titel und Ort.
	passt := func(n model.NeueStelle) bool {
		return gesucht.GleicheStelle(model.NeueMerkmale(j.Firma, n.Titel, n.Ort))
	}
	stellen, err := firmen.Stellen(ctx, h, model.Quelle{ID: s.quelleID, Name: s.name, Adresse: adresse}, passt)
	if hart(err) {
		return model.NeueStelle{}, err
	}
	var treffer []model.NeueStelle
	for _, n := range stellen {
		if n.Text != "" && passt(n) {
			treffer = append(treffer, n)
		}
	}
	if len(treffer) == 0 {
		return model.NeueStelle{}, err
	}
	erste := treffer[0]
	for _, n := range treffer[1:] {
		if n.Text != erste.Text {
			return model.NeueStelle{}, nil // mehrere verschiedene Texte: im Zweifel nichts
		}
		if n.Weg.Adresse != erste.Weg.Adresse {
			erste.Weg = model.Bewerbungsweg{} // gleicher Text, verschiedene Wege: keinen still wählen
		}
	}
	if model.AdresseKey(erste.URL) == "" {
		erste.URL = adresse
	}
	return erste, nil
}

// firmenseiten liefert die bekannten Firmen: die Firmen der Prüfung und die Firmen-Quellen. Ist eine Quelle angehalten oder abgeschaltet, wird bei dieser Firma nichts abgerufen.
func (t *TextErgaenzer) firmenseiten(ctx context.Context, quellen []model.Quelle) ([]*firmenseite, error) {
	liste, err := t.Speicher.FirmenBekannt(ctx)
	if err != nil {
		return nil, err
	}
	var aus []*firmenseite
	nachAdresse := map[string]model.Quelle{}
	zu := map[string]bool{} // Name oder Host einer angehaltenen oder abgeschalteten Quelle
	for _, q := range quellen {
		if q.Art != model.ArtFirma {
			continue
		}
		nachAdresse[q.Adresse] = q
		if !q.Aktiv || q.Zustand == model.ZustandAngehalten {
			// Beide Schlüssel: lieber eine Seite zu viel auslassen als eine angehaltene abrufen.
			zu["name "+model.FirmaKey(q.Name, "")] = true
			zu["name "+model.FirmaKeyVoll(q.Name, "")] = true
			zu["host "+hostSchluessel(q.Adresse)] = true
		}
	}
	vergeben := map[string]bool{}
	for _, f := range liste {
		m := model.NeueMerkmale(f.Name, "", f.Ort)
		if m.Firma == "" {
			continue
		}
		q := nachAdresse[f.Karriereseite]
		s := &firmenseite{name: f.Name, m: m, host: f.Host, ort: f.Ort, website: f.Website, karriere: f.Karriereseite, quelleID: q.ID,
			gesperrt: f.Gesperrt || zu["name "+m.Firma] || zu["name "+m.FirmaVoll] || zu["host "+f.Host] || zu["host "+hostSchluessel(f.Karriereseite)]}
		vergeben[m.Firma+"|"+f.Karriereseite], vergeben[m.FirmaVoll+"|"+f.Karriereseite] = true, true
		aus = append(aus, s)
	}
	for _, q := range quellen {
		m := model.NeueMerkmale(q.Name, "", "")
		if q.Art != model.ArtFirma || m.Firma == "" || q.Adresse == "" || zu["name "+m.Firma] || zu["name "+m.FirmaVoll] ||
			zu["host "+hostSchluessel(q.Adresse)] || vergeben[m.Firma+"|"+q.Adresse] || vergeben[m.FirmaVoll+"|"+q.Adresse] {
			continue
		}
		aus = append(aus, &firmenseite{name: q.Name, m: m, host: hostSchluessel(q.Adresse), karriere: q.Adresse, quelleID: q.ID})
	}
	return aus, nil
}

// hart: Sperre oder Verbot. Beides umgehen wir nie.
func hart(err error) bool {
	return errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt)
}

// sperren hält fest, dass die Seite nicht mehr abgerufen werden darf: die Quelle wird
// angehalten (wie im Lauf), eine Firma ohne Quelle bekommt das Ergebnis «gesperrt» oder «verboten»
// und kommt erst nach der langen Frist wieder dran. In diesem Durchgang ruft Stellwerk dort nichts mehr ab.
func (t *TextErgaenzer) sperren(ctx context.Context, s *firmenseite, err error) {
	s.gesperrt = true
	t.Log.Warn("Firmenseite gesperrt", "firma", s.name, "grund", err.Error())
	var e error
	switch {
	case s.quelleID != 0:
		e = t.Speicher.QuelleZustandSetzen(ctx, s.quelleID, model.ZustandAngehalten, err.Error())
	case errors.Is(err, crawler.ErrGesperrt):
		e = t.Speicher.FirmaErgebnis(ctx, s.host, store.PruefGesperrt, "")
	default:
		e = t.Speicher.FirmaErgebnis(ctx, s.host, store.PruefVerboten, "")
	}
	if e != nil {
		t.Log.Error("Sperre festhalten", "firma", s.name, "fehler", e)
	}
}

func (t *TextErgaenzer) jetzt() time.Time {
	if t.Jetzt != nil {
		return t.Jetzt()
	}
	return time.Now()
}

// merker hält die Seiten eines Durchgangs fest: mehrere Stellen derselben Firma und die Suche nach einer
// allgemeinen Adresse holen dieselbe Seite nur einmal.
type merker struct {
	h      firmen.Holer
	seiten map[string]gemerkt
	zu     map[string]error // Hosts, die in diesem Durchgang gesperrt haben: dort fragt nichts mehr an
	bytes  int
}

type gemerkt struct {
	a   *crawler.Antwort
	err error
}

const merkerMax = 32 << 20 // darüber wird nichts Neues festgehalten, nur noch abgerufen

func (m *merker) Holen(ctx context.Context, adresse string) (*crawler.Antwort, error) {
	if g, ok := m.seiten[adresse]; ok {
		return g.a, g.err
	}
	host := hostSchluessel(adresse)
	if err := m.zu[host]; err != nil {
		return nil, err
	}
	a, err := m.h.Holen(ctx, adresse)
	if errors.Is(err, crawler.ErrGesperrt) {
		m.zu[host] = err
	}
	if a != nil {
		m.bytes += len(a.Body)
	}
	if ctx.Err() == nil && m.bytes <= merkerMax {
		m.seiten[adresse] = gemerkt{a, err}
	}
	return a, err
}
