package dossier

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// bewerbungDatei heisst die eine PDF aus Anschreiben, Lebenslauf und Beilagen im Ordner der Version.
const bewerbungDatei = "bewerbung.pdf"

// Beilagen kopiert die gewählten Beilagen einer Stelle nach ziel und nennt ihre Pfade (ablage.Dienst.Holen).
type Beilagen func(ctx context.Context, jobID int64, ziel string) ([]string, error)

func (d *Dienst) WithZusammen(pfad string) *Dienst { d.zusammen = pfad; return d }
func (d *Dienst) WithBeilagen(b Beilagen) *Dienst  { d.beilagen = b; return d }

// WithNachErzeugen ruft f nach jeder gelungenen Erzeugung mit der ID des Dossiers auf (Kopie in die Ablage).
func (d *Dienst) WithNachErzeugen(f func(ctx context.Context, dossierID int64)) *Dienst {
	d.nachErzeugen = f
	return d
}

// Bewerbung baut die PDF aus Anschreiben, Lebenslauf und den gewählten Beilagen immer neu:
// so stimmt sie mit der aktuellen Wahl und den Dateien in der Ablage überein.
func (d *Dienst) Bewerbung(ctx context.Context, jobID int64, version int) (model.BewerbungPDF, error) {
	out := model.BewerbungPDF{Version: version, Beilagen: []string{}}
	gesamt, err := d.Datei(ctx, jobID, version, "gesamt-pdf")
	if err != nil {
		return out, err
	}
	ordner := filepath.Dir(gesamt)
	zwischen, err := os.MkdirTemp(ordner, "tmp-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(zwischen)

	var teile []string
	if d.beilagen != nil {
		quelle := filepath.Join(zwischen, "beilagen")
		if err := os.Mkdir(quelle, 0o700); err != nil {
			return out, err
		}
		if teile, err = d.beilagen(ctx, jobID, quelle); err != nil {
			return out, gescheitert(err)
		}
	}
	neu := filepath.Join(zwischen, bewerbungDatei)
	lauf, abbruch := context.WithTimeout(ctx, d.zeitlimit)
	defer abbruch()
	// -I: Python lädt keine Module aus dem Arbeitsordner oder der Umgebung.
	if err := d.befehl(lauf, append([]string{d.python, "-I", d.zusammen, "--ziel", neu, gesamt}, teile...)...); err != nil {
		return out, gescheitert(err)
	}
	if out.SHA256, out.Groesse, err = ablage.Pruefsumme(neu); err != nil {
		return out, gescheitert(err)
	}
	if err := os.Rename(neu, filepath.Join(ordner, bewerbungDatei)); err != nil {
		return out, err
	}
	for _, t := range teile {
		out.Beilagen = append(out.Beilagen, filepath.Base(t))
	}
	out.Gross = out.Groesse >= model.GrosseBewerbung
	return out, nil
}
