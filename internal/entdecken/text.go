package entdecken

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	// textFrist: pro Stelle versuchen wir höchstens einmal in dieser Zeit, den Text zu holen.
	textFrist = 7 * 24 * time.Hour
	// textMax: so viele Stellen mit bekannter Karriereseite je Durchgang.
	textMax = 20
)

// TextSpeicher ist, was TextErgaenzer von der Datenbank braucht (store.Store).
type TextSpeicher interface {
	JobsOhneText(ctx context.Context, vor time.Time) ([]model.Job, error)
	TextVersuchVermerken(ctx context.Context, id int64) error
	FirmenMitKarriereseite(ctx context.Context) ([]store.FirmaSeite, error)
	Quellen(ctx context.Context) ([]model.Quelle, error)
	QuelleZustandSetzen(ctx context.Context, id int64, zustand, grund string) error
	FirmaErgebnis(ctx context.Context, host, ergebnis, karriereseite string) error
	StelleSpeichern(ctx context.Context, n model.NeueStelle) (model.Job, bool, error)
}

// TextErgaenzer holt den fehlenden Inserat-Text von Stellen (meist aus Job-Mails)
// bei der Karriereseite der Firma. Gesucht wird nur bei Firmen, deren Karriereseite
// Stellwerk schon kennt (Firmenprüfung oder Firmen-Quelle); eine Websuche oder
// geratene Adressen gibt es nicht. Abgerufen wird nur über Client.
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

// karriereseite ist eine Seite, die zu einer Firma gehört. quelleID ist 0, wenn es keine Quelle dazu gibt.
type karriereseite struct {
	adresse, name, host string
	quelleID            int64
}

// Ergaenzen geht die Stellen ohne Text durch, bei denen die letzte Suche mehr als
// sieben Tage her ist. Eine Stelle bekommt nur dann Text, wenn auf der Karriereseite
// der Firma genau ein Text zu einer Stelle mit ähnlichem Titel gehört (model.Merkmale.GleicheStelle);
// im Zweifel bleibt sie, wie sie ist. Gesucht wird nur bei Stellen ohne Text; der Text der Firmenseite hat Rang 3 und ersetzt nach den Regeln aus model.TextErsetzt.
func (t *TextErgaenzer) Ergaenzen(ctx context.Context) {
	jobs, err := t.Speicher.JobsOhneText(ctx, t.jetzt().Add(-textFrist))
	if err != nil || len(jobs) == 0 {
		if err != nil && ctx.Err() == nil {
			t.Log.Warn("Stellen ohne Text lesen fehlgeschlagen", "fehler", err)
		}
		return
	}
	jobs = textReihenfolge(jobs, t.Passt)
	seiten, err := t.seiten(ctx)
	if err != nil {
		t.Log.Warn("Karriereseiten lesen fehlgeschlagen", "fehler", err)
		return
	}
	grenze := t.Max
	if grenze <= 0 {
		grenze = textMax
	}
	versucht, ergaenzt := 0, 0
	blockiert := map[string]bool{}
	for _, j := range jobs {
		if ctx.Err() != nil || versucht >= grenze {
			break
		}
		var kandidaten []karriereseite
		for _, s := range seiten[model.FirmaKey(j.Firma, j.Ort)] {
			if !blockiert[s.adresse] {
				kandidaten = append(kandidaten, s)
			}
		}
		if len(kandidaten) == 0 {
			continue // Firma unbekannt: nichts suchen, nichts raten
		}
		versucht++
		for _, s := range kandidaten {
			text, url, err := t.lesen(ctx, j, s)
			if ctx.Err() != nil {
				return // abgebrochen: keinen Versuch vermerken
			}
			if hart(err) {
				blockiert[s.adresse] = true
				t.sperren(ctx, s, err)
				continue
			}
			if err != nil {
				t.Log.Debug("Karriereseite nicht lesbar", "firma", j.Firma, "fehler", err)
				continue
			}
			if text == "" {
				continue
			}
			if _, _, err := t.Speicher.StelleSpeichern(ctx, model.NeueStelle{
				Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, Text: text, TextRang: model.TextRangFirmenseite, URL: url, QuelleID: s.quelleID,
			}); err != nil {
				t.Log.Error("Text speichern", "stelle", j.ID, "fehler", err)
				break
			}
			ergaenzt++
			if t.NachText != nil {
				t.NachText(ctx, j.ID)
			}
			break
		}
		if err := t.Speicher.TextVersuchVermerken(ctx, j.ID); err != nil {
			t.Log.Error("Versuch vermerken", "stelle", j.ID, "fehler", err)
		}
	}
	if versucht > 0 {
		t.Log.Info("Fehlende Inserat-Texte gesucht", "versucht", versucht, "ergaenzt", ergaenzt)
	}
}

// lesen sucht auf der Karriereseite die eine Stelle, die zu j passt, und gibt ihren
// Text und ihre Adresse zurück. Leerer Text heisst: nichts Eindeutiges gefunden.
func (t *TextErgaenzer) lesen(ctx context.Context, j model.Job, s karriereseite) (text, url string, err error) {
	gesucht := model.NeueMerkmale(j.Firma, j.Titel, j.Ort)
	// Die Firma ist über die Liste schon bestimmt; verglichen werden Titel und Ort.
	passt := func(n model.NeueStelle) bool {
		return gesucht.GleicheStelle(model.NeueMerkmale(j.Firma, n.Titel, n.Ort))
	}
	stellen, err := firmen.Stellen(ctx, t.Client, model.Quelle{ID: s.quelleID, Name: s.name, Adresse: s.adresse}, passt)
	if hart(err) {
		return "", "", err
	}
	var treffer []model.NeueStelle
	for _, n := range stellen {
		if n.Text != "" && passt(n) {
			treffer = append(treffer, n)
		}
	}
	for _, n := range treffer {
		if n.Text != treffer[0].Text {
			return "", "", nil // mehrere verschiedene Texte: im Zweifel nichts
		}
	}
	if len(treffer) == 0 {
		return "", "", err
	}
	url = treffer[0].URL
	if model.AdresseKey(url) == "" {
		url = s.adresse
	}
	return treffer[0].Text, url, nil
}

// seiten ordnet die bekannten Karriereseiten den Firmen zu (nach model.FirmaKey):
// Firmen-Quellen, die laufen dürfen, und die Firmen der Prüfung mit gefundener Karriereseite.
// Angehaltene oder abgeschaltete Quellen bleiben aussen vor.
func (t *TextErgaenzer) seiten(ctx context.Context) (map[string][]karriereseite, error) {
	quellen, err := t.Speicher.Quellen(ctx)
	if err != nil {
		return nil, err
	}
	liste, err := t.Speicher.FirmenMitKarriereseite(ctx)
	if err != nil {
		return nil, err
	}
	aus := map[string][]karriereseite{}
	gesehen := map[string]bool{}
	nimm := func(key string, s karriereseite) {
		if key != "" && s.adresse != "" && !gesehen[key+"|"+s.adresse] {
			gesehen[key+"|"+s.adresse] = true
			aus[key] = append(aus[key], s)
		}
	}
	nachAdresse := map[string]model.Quelle{}
	for _, q := range quellen {
		if q.Art != model.ArtFirma {
			continue
		}
		nachAdresse[q.Adresse] = q
		if q.Aktiv && q.Zustand != model.ZustandAngehalten {
			nimm(model.FirmaKey(q.Name, ""), karriereseite{adresse: q.Adresse, name: q.Name, quelleID: q.ID})
		}
	}
	for _, f := range liste {
		s := karriereseite{adresse: f.Karriereseite, name: f.Name, host: f.Host}
		if q, ok := nachAdresse[f.Karriereseite]; ok {
			if !q.Aktiv || q.Zustand == model.ZustandAngehalten {
				continue // die Quelle ist angehalten oder abgeschaltet: nicht anfassen
			}
			s.quelleID = q.ID
		}
		nimm(model.FirmaKey(f.Name, f.Ort), s)
	}
	return aus, nil
}

// hart: Sperre oder Verbot. Beides umgehen wir nie.
func hart(err error) bool {
	return errors.Is(err, crawler.ErrGesperrt) || errors.Is(err, crawler.ErrNichtErlaubt)
}

// sperren hält fest, dass die Seite nicht mehr abgerufen werden darf: die Quelle wird
// angehalten (wie im Lauf), eine Firma ohne Quelle bekommt das Ergebnis «gesperrt» oder «verboten»
// und kommt erst nach der langen Frist wieder dran.
func (t *TextErgaenzer) sperren(ctx context.Context, s karriereseite, err error) {
	t.Log.Warn("Karriereseite gesperrt", "firma", s.name, "grund", err.Error())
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
