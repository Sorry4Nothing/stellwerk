// Paket dossier legt Dossier-Texte ab und erzeugt daraus Anschreiben und
// Lebenslauf als Word und PDF. Die Dokumente baut das Python-Skript
// dossier/dossier.py; dieses Paket ruft es auf und verwaltet die Dateien.
package dossier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Befehl führt ein Programm aus. args[0] ist das Programm, der Rest seine
// Argumente. Wird im Test durch eine Attrappe ersetzt.
type Befehl func(ctx context.Context, args ...string) error

// Dienst erfüllt api.DossierDienst.
type Dienst struct {
	store     *store.Store
	ordner    string // Basisordner der Dateien (STELLWERK_DATEN); nichts darin verlässt ihn
	python    string
	skript    string
	vorlage   string
	zeitlimit time.Duration
	befehl    Befehl

	zusammen     string   // Skript, das die Bewerbung zu einer PDF zusammenfügt
	beilagen     Beilagen // nil = ohne Beilagen
	nachErzeugen func(ctx context.Context, dossierID int64)
}

// Neu erstellt den Dienst. ordner ist der Ablageort der Dateien (STELLWERK_DATEN).
// Die Vorlage kommt aus STELLWERK_VORLAGE, sonst ist es ../vorlage.docx neben dem Datenordner.
func Neu(s *store.Store, ordner string) *Dienst {
	vorlage := os.Getenv("STELLWERK_VORLAGE")
	if vorlage == "" {
		vorlage = filepath.Join(ordner, "..", "vorlage.docx")
	}
	return &Dienst{
		store: s, ordner: ordner,
		python: "python3", skript: filepath.Join("dossier", "dossier.py"), vorlage: vorlage,
		zeitlimit: 90 * time.Second, befehl: ausfuehren,
		zusammen: filepath.Join("dossier", "zusammen.py"),
	}
}

// Die With-Methoden ändern die Einstellungen und geben den Dienst zurück,
// damit man sie hintereinander schreiben kann: Neu(s, o).WithPython("python").

func (d *Dienst) WithPython(pfad string) *Dienst  { d.python = pfad; return d }
func (d *Dienst) WithSkript(pfad string) *Dienst  { d.skript = pfad; return d }
func (d *Dienst) WithVorlage(pfad string) *Dienst { d.vorlage = pfad; return d }
func (d *Dienst) WithBefehl(b Befehl) *Dienst     { d.befehl = b; return d }

// ausfuehren startet das Programm mit einer Argumentliste, nie über eine Shell
// (SR-25): so kann kein Text aus dem Dossier als Befehl gelesen werden.
func ausfuehren(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	var ausgabe bytes.Buffer
	cmd.Stdout, cmd.Stderr = &ausgabe, &ausgabe
	if err := cmd.Run(); err != nil {
		meldung := strings.TrimSpace(ausgabe.String())
		if len(meldung) > 500 {
			meldung = meldung[len(meldung)-500:]
		}
		// Ins Log gehört alles, zum Nutzer nur der Satz, den das Skript selbst meldet.
		return &model.DossierGescheitert{Grund: grundAus(meldung), Ursache: fmt.Errorf("%w: %s", err, meldung)}
	}
	return nil
}

// grundAus holt aus der Ausgabe des Skripts die Zeile «Fehler: ...». Das Skript
// schreibt dort nur Sätze ohne Pfade. Alles andere (Absturz, Stacktrace) bleibt
// aussen vor.
func grundAus(ausgabe string) string {
	for _, zeile := range strings.Split(ausgabe, "\n") {
		if grund, ok := strings.CutPrefix(strings.TrimSpace(zeile), "Fehler: "); ok && grund != "" {
			if r := []rune(grund); len(r) > 200 {
				grund = string(r[:200])
			}
			return grund
		}
	}
	return "Skript fehlgeschlagen"
}

// gescheitert macht aus jedem Fehler beim Erzeugen ein DossierGescheitert.
func gescheitert(err error) error {
	var g *model.DossierGescheitert
	if errors.As(err, &g) {
		return err
	}
	grund := "Dokumente konnten nicht erzeugt werden"
	if errors.Is(err, context.DeadlineExceeded) {
		grund = "Zeitlimit überschritten"
	}
	return &model.DossierGescheitert{Grund: grund, Ursache: err}
}

// TextAblegen prüft den JSON-Text und speichert ihn als nächste Version.
func (d *Dienst) TextAblegen(ctx context.Context, jobID int64, jsonText string) (model.Dossier, error) {
	if err := pruefen(jsonText); err != nil {
		return model.Dossier{}, err
	}
	return d.store.DossierAnlegen(ctx, jobID, jsonText)
}

// pruefen kontrolliert nur das Nötigste (gültiges JSON, Pflichtfelder da).
// Die genaue Prüfung der Felder macht das Skript beim Erzeugen.
func pruefen(jsonText string) error {
	var s struct {
		Person struct {
			Name string `json:"name"`
		} `json:"person"`
		Untertitel string          `json:"untertitel"`
		Brief      json.RawMessage `json:"brief"`
		CV         json.RawMessage `json:"cv"`
	}
	if err := json.Unmarshal([]byte(jsonText), &s); err != nil {
		return fmt.Errorf("%w: kein gültiges JSON-Objekt", model.ErrUngueltig)
	}
	switch {
	case strings.TrimSpace(s.Person.Name) == "":
		return fmt.Errorf("%w: person.name fehlt", model.ErrUngueltig)
	case strings.TrimSpace(s.Untertitel) == "":
		return fmt.Errorf("%w: untertitel fehlt", model.ErrUngueltig)
	case !vorhanden(s.Brief):
		return fmt.Errorf("%w: brief fehlt", model.ErrUngueltig)
	case !vorhanden(s.CV):
		return fmt.Errorf("%w: cv fehlt", model.ErrUngueltig)
	}
	return nil
}

func vorhanden(r json.RawMessage) bool {
	t := strings.TrimSpace(string(r))
	return t != "" && t != "null"
}

// ergebnis ist die Datei ergebnis.json, die das Skript in den Ausgabeordner schreibt.
type ergebnis struct {
	AnschreibenDocx string `json:"anschreiben_docx"`
	AnschreibenPDF  string `json:"anschreiben_pdf"`
	LebenslaufDocx  string `json:"lebenslauf_docx"`
	LebenslaufPDF   string `json:"lebenslauf_pdf"`
	GesamtPDF       string `json:"gesamt_pdf"`
	EinspaltigPDF   string `json:"einspaltig_pdf,omitempty"` // nur aus der eigenen Vorlage, dafür ohne Word
}

// dateiname ordnet ein Format aus der API dem Dateinamen zu. «docx» und «pdf»
// sind die Kurzform für das Anschreiben und die Gesamt-PDF.
func (e ergebnis) dateiname(format string) (string, bool) {
	switch format {
	case "docx", "anschreiben-docx":
		return e.AnschreibenDocx, true
	case "anschreiben-pdf":
		return e.AnschreibenPDF, true
	case "lebenslauf-docx":
		return e.LebenslaufDocx, true
	case "lebenslauf-pdf":
		return e.LebenslaufPDF, true
	case "pdf", "gesamt-pdf":
		return e.GesamtPDF, true
	case "einspaltig-pdf":
		return e.EinspaltigPDF, true
	}
	return "", false
}

// Erzeugen macht aus einer Version Word und PDF. Die Dateien entstehen zuerst
// in einem Zwischenordner und ersetzen den Ordner der Version erst, wenn alles
// geklappt hat: ein Fehlschlag lässt nichts Halbes zurück. Andere Versionen
// werden nie angefasst.
func (d *Dienst) Erzeugen(ctx context.Context, jobID int64, version int) (model.Dossier, error) {
	dos, err := d.store.Dossier(ctx, jobID, version)
	if err != nil {
		return model.Dossier{}, err
	}
	if !dos.Word {
		return dos, nil // aus der eigenen Vorlage: die Fassung ist fertig und bleibt genau so
	}
	jobOrdner := filepath.Join(d.ordner, strconv.FormatInt(jobID, 10))
	if err := os.MkdirAll(jobOrdner, 0o750); err != nil {
		return model.Dossier{}, err
	}
	zwischen, err := os.MkdirTemp(jobOrdner, "tmp-")
	if err != nil {
		return model.Dossier{}, err
	}
	defer os.RemoveAll(zwischen) // nach dem Umbenennen ist hier nichts mehr: harmlos

	daten := filepath.Join(zwischen, "stelle.json")
	if err := os.WriteFile(daten, []byte(dos.JSON), 0o600); err != nil {
		return model.Dossier{}, err
	}
	lauf, abbruch := context.WithTimeout(ctx, d.zeitlimit)
	defer abbruch()
	if err := d.befehl(lauf, d.python, d.skript, "--daten", daten, "--vorlage", d.vorlage, "--ziel", zwischen, "--pdf"); err != nil {
		return model.Dossier{}, gescheitert(err)
	}

	erg, err := ergebnisLesen(zwischen)
	if err != nil {
		return model.Dossier{}, gescheitert(err)
	}
	rel := filepath.Join(strconv.FormatInt(jobID, 10), "v"+strconv.Itoa(version))
	ziel := filepath.Join(d.ordner, rel)
	if err := os.RemoveAll(ziel); err != nil { // nur der Ordner dieser Version
		return model.Dossier{}, err
	}
	if err := os.Rename(zwischen, ziel); err != nil {
		return model.Dossier{}, err
	}
	// In der Datenbank stehen Pfade relativ zum Datenordner.
	if err := d.store.DossierDateien(ctx, dos.ID, filepath.Join(rel, erg.AnschreibenDocx), filepath.Join(rel, erg.GesamtPDF)); err != nil {
		return model.Dossier{}, err
	}
	if d.nachErzeugen != nil {
		d.nachErzeugen(ctx, dos.ID)
	}
	if err := d.bereitMelden(ctx, jobID, version); err != nil {
		return model.Dossier{}, err
	}
	return d.store.Dossier(ctx, jobID, version)
}

// ergebnisLesen liest ergebnis.json und prüft, dass alle Namen nur Dateinamen
// sind und die Dateien da sind (SR-24).
func ergebnisLesen(ordner string) (ergebnis, error) {
	var e ergebnis
	b, err := os.ReadFile(filepath.Join(ordner, "ergebnis.json"))
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return e, fmt.Errorf("ergebnis.json ungültig: %w", err)
	}
	namen := []string{e.AnschreibenPDF, e.LebenslaufPDF, e.GesamtPDF}
	if e.EinspaltigPDF != "" {
		namen = append(namen, e.EinspaltigPDF)
	} else {
		namen = append(namen, e.AnschreibenDocx, e.LebenslaufDocx)
	}
	for _, name := range namen {
		if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
			return e, fmt.Errorf("ungültiger Dateiname %q in ergebnis.json", name)
		}
		if info, err := os.Stat(filepath.Join(ordner, name)); err != nil || !info.Mode().IsRegular() {
			return e, fmt.Errorf("Datei %q fehlt: %w", name, err)
		}
	}
	return e, nil
}

// bereitMelden setzt die Stelle auf «dossier_bereit», aber nur von «gefunden» aus:
// war sie schon weiter (beworben, Absage ...), bleibt ihr Status.
func (d *Dienst) bereitMelden(ctx context.Context, jobID int64, version int) error {
	job, err := d.store.Job(ctx, jobID)
	if err != nil {
		return err
	}
	if job.Status != model.StatusGefunden {
		return nil
	}
	return d.store.StatusSetzen(ctx, jobID, model.StatusDossierBereit, "Dossier v"+strconv.Itoa(version)+" erzeugt")
}

// Datei liefert den Pfad einer Datei der Version. format ist "docx", "pdf",
// "anschreiben-docx", "anschreiben-pdf", "lebenslauf-docx", "lebenslauf-pdf" oder
// "gesamt-pdf". Die Namen stehen in ergebnis.json im Ordner der Version.
func (d *Dienst) Datei(ctx context.Context, jobID int64, version int, format string) (string, error) {
	dos, err := d.store.Dossier(ctx, jobID, version)
	if err != nil {
		return "", err
	}
	if _, ok := (ergebnis{}).dateiname(format); !ok && format != "bewerbung-pdf" {
		return "", store.ErrNichtGefunden
	}
	if dos.DocxPfad == "" {
		return "", model.ErrNichtErzeugt
	}
	// Der Ordner der Version ergibt sich aus dem gespeicherten Pfad; jeder Pfad
	// wird einzeln gegen den Datenordner geprüft.
	ordner, err := d.imOrdner(filepath.Dir(dos.DocxPfad))
	if err != nil {
		return "", err
	}
	erg, err := ergebnisLesen(ordner)
	if errors.Is(err, fs.ErrNotExist) {
		return "", model.ErrNichtErzeugt
	}
	if err != nil {
		return "", err
	}
	if format == "bewerbung-pdf" {
		pfad := filepath.Join(ordner, bewerbungDatei)
		if _, err := os.Stat(pfad); errors.Is(err, fs.ErrNotExist) {
			return "", model.ErrNichtErzeugt
		}
		return pfad, nil
	}
	name, _ := erg.dateiname(format)
	if name == "" { // Word gibt es aus der eigenen Vorlage nicht, die einspaltige Fassung nur dort
		return "", model.ErrNichtErzeugt
	}
	return filepath.Join(ordner, name), nil // ordner ist geprüft, name ist ein reiner Dateiname
}

// imOrdner macht aus einem gespeicherten Pfad einen absoluten und stellt sicher,
// dass er im Datenordner liegt (SR-24). Auch ein manipulierter Datenbankeintrag
// wie «../../etc/passwd» führt so nicht aus dem Ordner hinaus.
func (d *Dienst) imOrdner(rel string) (string, error) {
	basis, err := filepath.Abs(d.ordner)
	if err != nil {
		return "", err
	}
	pfad := filepath.Join(basis, filepath.Clean(rel)) // Join säubert auch ".."
	r, err := filepath.Rel(basis, pfad)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("Dossier-Pfad ausserhalb des Datenordners: %q", rel)
	}
	return pfad, nil
}
