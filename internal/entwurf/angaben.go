package entwurf

import (
	"context"

	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// AngabenLesen liefert die neueste Fassung.
func (d *Dienst) AngabenLesen() (angaben.Angaben, error) { return d.Angaben.Aktuell() }

// AngabenFoto liefert das Foto einer Fassung.
func (d *Dienst) AngabenFoto(version int) ([]byte, error) {
	a, err := d.Angaben.Version(version)
	return a.Foto, err
}

// AngabenSpeichern legt eine neue Fassung an und markiert nicht verschickte Dossiers als veraltet.
// Texte in bestehenden Anschreiben ändert es nie.
func (d *Dienst) AngabenSpeichern(ctx context.Context, basis int, neu angaben.Angaben) (angaben.Angaben, model.SeitenPruefung, error) {
	seiten := model.SeitenPruefung{ZuLang: []string{}, Grund: "Die Seitenlänge ist noch nicht geprüft."}
	a, err := d.Angaben.Speichern(basis, neu)
	if err != nil {
		return a, seiten, err
	}
	return a, seiten, d.Store.AnschreibenVeralten(ctx, a.Version)
}
