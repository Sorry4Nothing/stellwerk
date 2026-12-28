// Paket einstellungen verbindet die Angaben aus dem Dashboard (Datenbank) mit
// dem Suchprofil und den Vorgaben aus config.yaml. Der Runner und der Vorfilter
// fragen hier bei jedem Lauf nach.
//
// Reihenfolge der Regeln, die erste Quelle mit einer Angabe gewinnt:
// Einstellungen (Datenbank, im Dashboard geändert), dann Profil-Datei
// (STELLWERK_PROFIL), dann config.yaml.
package einstellungen

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// Schlüssel in der Tabelle einstellung.
const (
	KeyAdresse      = "adresse"
	KeyZuhause      = "zuhause"
	KeyUmkreis      = "umkreis_km"
	KeyStichwoerter = "stichwoerter"
	KeyPensum       = "pensum_min"
	KeyStartDatum   = "start_datum"
	KeySucheAktiv   = "suche_aktiv"
	KeySucheZeiten  = "suche_zeiten"
	KeyBeilagen     = "beilagen_standard"
	KeyMonatsziel   = "monatsziel"
	KeyDossiersAb   = "dossiers_ab_match"
	KeyFloskeln     = "floskeln"
	KeySperrwoerter = "sperrwoerter"
	KeyNachweis     = "nachweis"
	KeyClaude       = "claude_zuletzt" // letzter Zugriff über den API-Port, nur zur Anzeige
)

// StandardUmkreisKm gilt, solange keiner gespeichert ist.
const StandardUmkreisKm = 20

// StandardMonatsziel gilt, bis der Nutzer ein eigenes setzt.
const StandardMonatsziel = 8

// StandardZeiten gelten, wenn config.yaml keine nennt (wie runner.UhrzeitenLesen).
var StandardZeiten = []string{"06:00", "10:00", "14:00", "18:00"}

// Dienst liest die wirksamen Einstellungen.
type Dienst struct {
	Store *store.Store
	Datei config.Datei // Vorgaben
	Log   *slog.Logger

	// Profil ist das Suchprofil; nil oder ohne Pfad = nicht eingerichtet.
	// Es ersetzt die Vorgaben aus config.yaml, wo es etwas Eindeutiges sagt.
	Profil *vorfilter.ProfilDatei
}

// datei sind die Vorgaben: config.yaml, überlagert vom Suchprofil.
// Die Profil-Datei wird bei jedem Aufruf auf Änderung geprüft (siehe ProfilDatei).
func (d *Dienst) datei() config.Datei {
	p := d.Profil.Lesen()
	datei := d.Datei
	if len(p.KoTitel) > 0 {
		datei.Vorfilter.KoTitel = p.KoTitel
	}
	if p.MinPensum > 0 {
		datei.Vorfilter.MinPensum = p.MinPensum
	}
	return datei
}

// Gespeichert sind die Schlüssel, die in der Datenbank stehen.
type Gespeichert map[string]string

// Lesen gibt die wirksamen Einstellungen zurück: gespeichert, sonst die Vorgabe.
func (d *Dienst) Lesen(ctx context.Context) (model.Einstellungen, error) {
	e, _, err := d.lesen(ctx)
	return e, err
}

func (d *Dienst) lesen(ctx context.Context) (model.Einstellungen, Gespeichert, error) {
	roh, err := d.Store.EinstellungenLesen(ctx)
	if err != nil {
		return model.Einstellungen{}, nil, err
	}
	e := Vorgaben(d.datei())
	json.Unmarshal([]byte(roh[KeyAdresse]), &e.Adresse)
	if v, ok := roh[KeyZuhause]; ok {
		var p *model.Punkt
		if json.Unmarshal([]byte(v), &p) == nil {
			e.Zuhause = p
		}
	}
	lies(roh, KeyUmkreis, &e.UmkreisKm)
	lies(roh, KeyStichwoerter, &e.Stichwoerter)
	lies(roh, KeyPensum, &e.PensumMin)
	lies(roh, KeyStartDatum, &e.StartDatum)
	lies(roh, KeySucheAktiv, &e.Suche.Aktiv)
	lies(roh, KeySucheZeiten, &e.Suche.Zeiten)
	lies(roh, KeyBeilagen, &e.BeilagenStandard)
	lies(roh, KeyMonatsziel, &e.Monatsziel)
	lies(roh, KeyDossiersAb, &e.DossiersAbMatch)
	lies(roh, KeyFloskeln, &e.Floskeln)
	lies(roh, KeySperrwoerter, &e.Sperrwoerter)
	lies(roh, KeyNachweis, &e.Nachweis)
	return e, roh, nil
}

// lies setzt ziel nur, wenn der Schlüssel da ist und sich als JSON lesen lässt.
func lies(roh map[string]string, key string, ziel any) {
	if v, ok := roh[key]; ok {
		_ = json.Unmarshal([]byte(v), ziel)
	}
}

// Vorgaben sind die Einstellungen aus config.yaml, wie das Dashboard sie zeigt.
func Vorgaben(d config.Datei) model.Einstellungen {
	zeiten := d.Lauf.Zeiten
	if len(zeiten) == 0 {
		zeiten = StandardZeiten
	}
	sw := slices.Clone(d.Suche.Begriffe)
	for _, s := range d.Vorfilter.Stichworte {
		if !enthaelt(sw, s) {
			sw = append(sw, s)
		}
	}
	for _, s := range d.Vorfilter.KoTitel {
		if s = strings.TrimSpace(s); s != "" {
			sw = append(sw, "-"+s)
		}
	}
	return model.Einstellungen{
		UmkreisKm:    StandardUmkreisKm,
		Monatsziel:   StandardMonatsziel,
		Floskeln:     slices.Clone(anschreiben.StandardFloskeln),
		Sperrwoerter: slices.Clone(anschreiben.StandardSperrwoerter),
		Stichwoerter: bereinigt(sw),
		PensumMin:    d.Vorfilter.MinPensum,
		Suche:        model.SucheZeiten{Aktiv: true, Zeiten: slices.Clone(zeiten)},
	}
}

func enthaelt(liste []string, s string) bool {
	return slices.ContainsFunc(liste, func(x string) bool { return strings.EqualFold(x, s) })
}

func bereinigt(l []string) []string {
	out := []string{}
	for _, s := range l {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Trennen teilt die Stichwörter in suchen («React») und ausschliessen («-Senior», ohne Minus).
func Trennen(stichwoerter []string) (suchen, ausschliessen []string) {
	for _, s := range stichwoerter {
		s = strings.TrimSpace(s)
		switch {
		case s == "" || s == "-":
		case strings.HasPrefix(s, "-"):
			ausschliessen = append(ausschliessen, strings.TrimSpace(s[1:]))
		default:
			suchen = append(suchen, s)
		}
	}
	return suchen, ausschliessen
}

// Suche sind die Suchbegriffe und Orte für die Adapter.
func (d *Dienst) Suche(ctx context.Context) config.Suche {
	e, roh, err := d.lesen(ctx)
	if err != nil {
		d.log().Error("Einstellungen lesen", "fehler", err)
		return d.Datei.Suche
	}
	s := d.Datei.Suche // die Orte bleiben aus config.yaml
	if _, ok := roh[KeyStichwoerter]; ok {
		s.Begriffe, _ = Trennen(e.Stichwoerter)
	}
	return s
}

// Vorfilter sind die Regeln des Vorfilters: config.yaml, überlagert vom Profil, darüber die Einstellungen.
func (d *Dienst) Vorfilter(ctx context.Context) config.Vorfilter {
	e, roh, err := d.lesen(ctx)
	if err != nil {
		d.log().Error("Einstellungen lesen", "fehler", err)
		return d.datei().Vorfilter
	}
	return RegelnAus(e, roh, d.datei())
}

// RegelnAus legt gespeicherte Einstellungen über die Vorfilter-Regeln aus config.yaml.
func RegelnAus(e model.Einstellungen, roh Gespeichert, datei config.Datei) config.Vorfilter {
	v := datei.Vorfilter
	if _, ok := roh[KeyStichwoerter]; ok {
		v.Stichworte, v.KoTitel = Trennen(e.Stichwoerter)
	}
	if _, ok := roh[KeyPensum]; ok {
		v.MinPensum = e.PensumMin
	}
	return v
}

// Regeln gibt die wirksamen Einstellungen und Vorfilter-Regeln in einem Zug zurück.
func (d *Dienst) Regeln(ctx context.Context) (model.Einstellungen, config.Vorfilter, error) {
	e, roh, err := d.lesen(ctx)
	if err != nil {
		return e, config.Vorfilter{}, err
	}
	return e, RegelnAus(e, roh, d.datei()), nil
}

// Zeiten sind die Suchzeiten (HH:MM) und ob der Server überhaupt selbst sucht.
func (d *Dienst) Zeiten(ctx context.Context) (zeiten []string, aktiv bool) {
	e, err := d.Lesen(ctx)
	if err != nil {
		d.log().Error("Einstellungen lesen", "fehler", err)
		return d.Datei.Lauf.Zeiten, true
	}
	return e.Suche.Zeiten, e.Suche.Aktiv
}

func (d *Dienst) log() *slog.Logger {
	if d.Log != nil {
		return d.Log
	}
	return slog.Default()
}

// VorfilterFunc ist die Prüffunktion für neue Stellen. Sie liest die Regeln bei
// jedem Aufruf neu, damit eine Änderung im Dashboard sofort gilt.
func (d *Dienst) VorfilterFunc() func(model.Job) (ergebnis, grund string) {
	return func(j model.Job) (string, string) {
		return vorfilter.Pruefen(d.Vorfilter(context.Background()), j)
	}
}
