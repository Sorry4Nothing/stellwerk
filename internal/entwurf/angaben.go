package entwurf

import (
	"context"
	"errors"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

// AngabenLesen liefert die neueste Fassung.
func (d *Dienst) AngabenLesen() (angaben.Angaben, error) { return d.Angaben.Aktuell() }

// AngabenFoto liefert das Foto einer Fassung.
func (d *Dienst) AngabenFoto(version int) ([]byte, error) {
	a, err := d.Angaben.Version(version)
	return a.Foto, err
}

// AngabenSpeichern legt eine neue Fassung an, markiert nicht verschickte Dossiers als veraltet und prüft die Seiten.
// Texte in bestehenden Anschreiben ändert es nie.
func (d *Dienst) AngabenSpeichern(ctx context.Context, basis int, neu angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error) {
	d.mu.Lock() // sonst könnte ein Druck, der gerade endet, die Markierung überschreiben
	a, err := d.Angaben.Speichern(basis, neu)
	if err == nil {
		err = d.Store.AnschreibenVeralten(context.WithoutCancel(ctx), a.Version)
	}
	d.mu.Unlock()
	if err != nil {
		return a, model.SeitenPruefung{}, err
	}
	return a, d.seiten(ctx, a), nil
}

// seiten druckt eine Probe mit dem längsten Beispiel und sagt, welche Seite zu lang ist. Gespeichert ist da schon alles.
func (d *Dienst) seiten(ctx context.Context, a angaben.Angaben) model.SeitenPruefung {
	out := model.SeitenPruefung{ZuLang: []string{}}
	switch {
	case d.Drucker == nil:
		out.Grund = "Der Browser-Dienst ist nicht eingerichtet, die Seitenlänge ist nicht geprüft."
		return out
	case a.Lebenslauf == nil || len(a.Foto) == 0:
		out.Grund = "Die Seitenlänge lässt sich erst mit Lebenslauf und Foto prüfen."
		return out
	}
	var brief *model.BriefFertig
	if a.Brief != nil {
		b := anschreiben.Zusammensetzen(d.probe(a))
		brief = &b
	}
	ctx, ende := context.WithTimeout(ctx, druckLimit)
	defer ende()
	_, err := d.Drucker.Erzeugen(ctx, *a.Lebenslauf, brief, a.Foto)
	var lang *vorlage.ZuLang
	var weg *vorlage.NichtErreichbar
	switch {
	case err == nil:
		out.Geprueft = true
	case errors.As(err, &lang):
		out.Geprueft, out.ZuLang = true, lang.Saetze
	case errors.As(err, &weg):
		out.Grund = weg.Grund
	default:
		out.Grund = "Die Seitenlänge liess sich nicht prüfen."
		d.Log.Warn("Angaben: Seiten prüfen", "fehler", err)
	}
	return out
}

func (d *Dienst) probe(a angaben.Angaben) anschreiben.Vorgabe {
	v := anschreiben.Vorgabe{Brief: *a.Brief, Lebenslauf: *a.Lebenslauf, Jetzt: d.Jetzt().In(d.Zone)}
	v.Teile = model.BriefTeile{Form: model.AnredeSie, Empfaenger: []string{"Firma", "Ort"}, Betreff: "Bewerbung", Anrede: "Guten Tag"}
	laenge := 0
	for _, b := range a.Brief.Beispiele {
		if len(b.Text) > laenge {
			laenge, v.Teile.Beispiel = len(b.Text), b.ID
		}
	}
	v.Teile.Technik = laengster(a.Brief.Werdegang.TechnikErlaubt)
	v.Teile.Einstieg.Text = laengster(a.Brief.Einstieg.Muster)
	v.Teile.Firmensatz.Text = laengster(a.Brief.Werdegang.Firmensatz.Muster)
	return v
}

func laengster(l []string) (out string) {
	for _, s := range l {
		if len(s) > len(out) {
			out = s
		}
	}
	return out
}
