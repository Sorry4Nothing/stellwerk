package dossier

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
)

// Fertig legt eine Fassung aus der eigenen Vorlage als neue Version ab. Die Dateien stehen schon fest und werden
// später nie mehr geändert. In die Ablage kommt sie erst mit Vormerken, nach der Freigabe.
func (d *Dienst) Fertig(ctx context.Context, jobID int64, jsonText string, dateien vorlage.Dateien) (_ model.Dossier, err error) {
	nichts := model.Dossier{}
	jobOrdner := filepath.Join(d.ordner, strconv.FormatInt(jobID, 10))
	if err := os.MkdirAll(jobOrdner, 0o750); err != nil {
		return nichts, err
	}
	zwischen, err := os.MkdirTemp(jobOrdner, "tmp-")
	if err != nil {
		return nichts, err
	}
	defer os.RemoveAll(zwischen) // nach dem Umbenennen ist hier nichts mehr: harmlos

	erg := ergebnis{AnschreibenPDF: "Anschreiben.pdf", LebenslaufPDF: "Lebenslauf.pdf", GesamtPDF: "Bewerbung_ohne_Beilagen.pdf", EinspaltigPDF: "Lebenslauf_einspaltig.pdf"}
	namen, err := json.Marshal(erg)
	if err != nil {
		return nichts, err
	}
	for name, inhalt := range map[string][]byte{erg.AnschreibenPDF: dateien.Anschreiben, erg.LebenslaufPDF: dateien.Lebenslauf,
		erg.GesamtPDF: dateien.Bewerbung, erg.EinspaltigPDF: dateien.Einspaltig, "ergebnis.json": namen} {
		if err := os.WriteFile(filepath.Join(zwischen, name), inhalt, 0o600); err != nil {
			return nichts, err
		}
	}
	dos, err := d.store.DossierAnlegen(ctx, jobID, jsonText)
	if err != nil {
		return nichts, err
	}
	fertig := false
	defer func() {
		if !fertig { // eine Version ohne Dateien wäre sonst die neueste, und der Versand hielte sie für nicht erzeugt
			err = errors.Join(err, d.store.DossierVerwerfen(context.WithoutCancel(ctx), dos.ID))
		}
	}()
	rel := filepath.Join(strconv.FormatInt(jobID, 10), "v"+strconv.Itoa(dos.Version))
	ziel := filepath.Join(d.ordner, rel)
	if err := os.RemoveAll(ziel); err != nil { // Reste einer Version, die es in der Datenbank nicht gibt
		return nichts, err
	}
	if err := os.Rename(zwischen, ziel); err != nil {
		return nichts, err
	}
	if err := d.store.DossierDateien(ctx, dos.ID, filepath.Join(rel, erg.AnschreibenPDF), filepath.Join(rel, erg.GesamtPDF)); err != nil {
		return nichts, err
	}
	fertig = true
	if err := d.bereitMelden(ctx, jobID, dos.Version); err != nil {
		return nichts, err
	}
	return d.store.Dossier(ctx, jobID, dos.Version)
}

// Freigegeben gibt eine Fassung an die Ablage weiter.
func (d *Dienst) Freigegeben(ctx context.Context, dossierID int64) {
	if d.nachErzeugen != nil {
		d.nachErzeugen(ctx, dossierID)
	}
}
