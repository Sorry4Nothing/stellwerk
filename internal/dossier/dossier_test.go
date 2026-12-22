package dossier

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const gueltigerText = `{"person":{"name":"Erika Muster"},"untertitel":"Bewerbung","brief":{"anrede":"Guten Tag"},"cv":[{"titel":"Berufserfahrung"}]}`

// aufbau legt eine echte Test-Datenbank, eine Stelle und einen Dienst mit
// Attrappe statt Python an. aufrufe sammelt die Argumente jedes Aufrufs.
func aufbau(t *testing.T) (d *Dienst, s *store.Store, jobID int64, aufrufe *[][]string) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s = store.New(conn)
	q, err := s.QuelleAnlegen(ctx, "Muster-Portal", model.ArtPortal, "")
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := s.StelleSpeichern(ctx, model.NeueStelle{QuelleID: q.ID, Titel: "Beispiel", Firma: "Muster AG", Ort: "Musterstadt", URL: "https://muster.example/1"})
	if err != nil {
		t.Fatal(err)
	}
	aufrufe = new([][]string)
	d = Neu(s, filepath.Join(t.TempDir(), "daten")).
		WithPython("py").WithSkript("skript.py").WithVorlage("vorlage.docx").
		WithBefehl(attrappe(aufrufe, nil))
	return d, s, job.ID, aufrufe
}

var dateien = []string{"a.docx", "a.pdf", "l.docx", "l.pdf", "gesamt.pdf"}

var ergebnisAttrappe = ergebnis{AnschreibenDocx: "a.docx", AnschreibenPDF: "a.pdf", LebenslaufDocx: "l.docx", LebenslaufPDF: "l.pdf", GesamtPDF: "gesamt.pdf"}

// attrappe tut, als wäre das Skript gelaufen: legt zwei Dateien und ergebnis.json
// in den --ziel-Ordner. Mit fehler != nil scheitert sie stattdessen.
func attrappe(aufrufe *[][]string, fehler error) Befehl {
	return func(ctx context.Context, args ...string) error {
		*aufrufe = append(*aufrufe, slices.Clone(args))
		if fehler != nil {
			return fehler
		}
		ziel := args[slices.Index(args, "--ziel")+1]
		for _, n := range dateien {
			if err := os.WriteFile(filepath.Join(ziel, n), []byte(n+" "+ziel), 0o600); err != nil {
				return err
			}
		}
		b, _ := json.Marshal(ergebnisAttrappe)
		return os.WriteFile(filepath.Join(ziel, "ergebnis.json"), b, 0o600)
	}
}

func TestTextAblegenPrueftUndVersioniert(t *testing.T) {
	ctx := context.Background()
	d, s, id, _ := aufbau(t)

	for _, schlecht := range []string{
		``, `kein json`, `[]`, `{}`,
		`{"untertitel":"x","brief":{},"cv":[]}`,                         // person fehlt
		`{"person":{"name":" "},"untertitel":"x","brief":{},"cv":[]}`,   // Name leer
		`{"person":{"name":"E"},"brief":{},"cv":[]}`,                    // untertitel fehlt
		`{"person":{"name":"E"},"untertitel":"x","cv":[]}`,              // brief fehlt
		`{"person":{"name":"E"},"untertitel":"x","brief":{},"cv":null}`, // cv null
	} {
		if _, err := d.TextAblegen(ctx, id, schlecht); !errors.Is(err, model.ErrUngueltig) {
			t.Errorf("%q: erwartet model.ErrUngueltig, bekam %v", schlecht, err)
		}
	}
	if alle, _ := s.Dossiers(ctx, id); len(alle) != 0 {
		t.Fatalf("ungültige Texte dürfen nicht gespeichert werden, es sind %d", len(alle))
	}

	for want := 1; want <= 2; want++ {
		dos, err := d.TextAblegen(ctx, id, gueltigerText)
		if err != nil || dos.Version != want {
			t.Fatalf("Version %d: %+v %v", want, dos, err)
		}
	}
	if _, err := d.TextAblegen(ctx, 9999, gueltigerText); !errors.Is(err, store.ErrNichtGefunden) {
		t.Errorf("unbekannte Stelle: %v", err)
	}
}

func TestErzeugenLegtDateienAnUndMeldetBereit(t *testing.T) {
	ctx := context.Background()
	d, s, id, aufrufe := aufbau(t)
	d.TextAblegen(ctx, id, gueltigerText)

	if _, err := d.Datei(ctx, id, 1, "pdf"); !errors.Is(err, model.ErrNichtErzeugt) {
		t.Fatalf("vor dem Erzeugen: %v", err)
	}
	dos, err := d.Erzeugen(ctx, id, 1)
	if err != nil {
		t.Fatal(err)
	}
	if dos.DocxPfad == "" || dos.PDFPfad == "" {
		t.Fatalf("Pfade nicht eingetragen: %+v", dos)
	}

	// Das Skript wird mit einer Argumentliste gerufen, ohne Shell.
	a := (*aufrufe)[0]
	if len(*aufrufe) != 1 || !slices.Equal(a[:2], []string{"py", "skript.py"}) || a[len(a)-1] != "--pdf" {
		t.Errorf("Aufruf: %v", a)
	}
	if a[slices.Index(a, "--vorlage")+1] != "vorlage.docx" {
		t.Errorf("Vorlage fehlt im Aufruf: %v", a)
	}

	for _, format := range []string{"docx", "pdf"} {
		pfad, err := d.Datei(ctx, id, 1, format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !strings.HasPrefix(pfad, d.ordner) || !strings.Contains(pfad, filepath.Join("v1")) {
			t.Errorf("%s: Pfad %q liegt nicht in v1 im Datenordner", format, pfad)
		}
		if _, err := os.Stat(pfad); err != nil {
			t.Errorf("%s: %v", format, err)
		}
	}
	if _, err := d.Datei(ctx, id, 1, "exe"); err == nil {
		t.Error("unbekanntes Format muss scheitern")
	}
	if _, err := d.Datei(ctx, id, 7, "pdf"); !errors.Is(err, store.ErrNichtGefunden) {
		t.Errorf("unbekannte Version: %v", err)
	}

	job, _ := s.Job(ctx, id)
	if job.Status != model.StatusDossierBereit {
		t.Errorf("Status %q, erwartet dossier_bereit", job.Status)
	}
	// Kein Zwischenordner bleibt liegen.
	eintraege, _ := os.ReadDir(filepath.Join(d.ordner, "1"))
	if len(eintraege) != 1 || eintraege[0].Name() != "v1" {
		t.Errorf("Inhalt des Stellenordners: %v", eintraege)
	}
}

func TestNeueVersionUeberschreibtAlteNicht(t *testing.T) {
	ctx := context.Background()
	d, _, id, _ := aufbau(t)
	d.TextAblegen(ctx, id, gueltigerText)
	d.TextAblegen(ctx, id, gueltigerText)
	if _, err := d.Erzeugen(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	p1, _ := d.Datei(ctx, id, 1, "pdf")
	vorher, _ := os.ReadFile(p1)

	if _, err := d.Erzeugen(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
	p2, _ := d.Datei(ctx, id, 2, "pdf")
	nachher, _ := os.ReadFile(p1)
	if p1 == p2 || string(vorher) != string(nachher) {
		t.Errorf("v1 wurde verändert oder v2 liegt am selben Ort: %q %q", p1, p2)
	}
}

func TestStatusWeiterBleibtUnveraendert(t *testing.T) {
	ctx := context.Background()
	d, s, id, _ := aufbau(t)
	if err := s.StatusSetzen(ctx, id, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	d.TextAblegen(ctx, id, gueltigerText)
	if _, err := d.Erzeugen(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	if job, _ := s.Job(ctx, id); job.Status != model.StatusBeworben {
		t.Errorf("Status %q, erwartet beworben", job.Status)
	}
}

func TestErzeugenScheitertSauber(t *testing.T) {
	ctx := context.Background()
	d, s, id, aufrufe := aufbau(t)
	d.WithBefehl(attrappe(aufrufe, &model.DossierGescheitert{Grund: "Anschreiben hat 2 Seiten", Ursache: errors.New("exit status 1: /tmp/x/stelle.json")}))
	d.TextAblegen(ctx, id, gueltigerText)

	_, err := d.Erzeugen(ctx, id, 1)
	if !errors.Is(err, model.ErrDossierGescheitert) || err.Error() != "Dossier gescheitert: Anschreiben hat 2 Seiten" {
		t.Fatalf("Fehler: %v", err)
	}
	if _, err := d.Datei(ctx, id, 1, "pdf"); !errors.Is(err, model.ErrNichtErzeugt) {
		t.Errorf("Datei nach Fehlschlag: %v", err)
	}
	if job, _ := s.Job(ctx, id); job.Status != model.StatusGefunden {
		t.Errorf("Status %q, erwartet gefunden", job.Status)
	}
	if eintraege, _ := os.ReadDir(filepath.Join(d.ordner, "1")); len(eintraege) != 0 {
		t.Errorf("Zwischenordner nicht aufgeräumt: %v", eintraege)
	}
}

func TestErzeugenZeitlimit(t *testing.T) {
	ctx := context.Background()
	d, _, id, _ := aufbau(t)
	d.zeitlimit = 20 * time.Millisecond
	d.WithBefehl(func(ctx context.Context, args ...string) error {
		<-ctx.Done()
		return ctx.Err()
	})
	d.TextAblegen(ctx, id, gueltigerText)
	_, err := d.Erzeugen(ctx, id, 1)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, model.ErrDossierGescheitert) || !strings.Contains(err.Error(), "Zeitlimit") {
		t.Fatalf("erwartet Zeitüberschreitung als «gescheitert», bekam %v", err)
	}
}

func TestErgebnisMitFremdemPfadWirdAbgelehnt(t *testing.T) {
	ctx := context.Background()
	d, _, id, aufrufe := aufbau(t)
	d.TextAblegen(ctx, id, gueltigerText)
	for _, name := range []string{"../geheim.pdf", "unter/ordner.pdf", ".."} {
		d.WithBefehl(func(ctx context.Context, args ...string) error {
			*aufrufe = append(*aufrufe, args)
			ziel := args[slices.Index(args, "--ziel")+1]
			b, _ := json.Marshal(ergebnis{AnschreibenDocx: name, AnschreibenPDF: name, LebenslaufDocx: name, LebenslaufPDF: name, GesamtPDF: name})
			return os.WriteFile(filepath.Join(ziel, "ergebnis.json"), b, 0o600)
		})
		if _, err := d.Erzeugen(ctx, id, 1); err == nil {
			t.Errorf("Name %q hätte abgelehnt werden müssen", name)
		}
	}
}

func TestDateiPfadAusserhalbDesOrdnersWirdAbgelehnt(t *testing.T) {
	ctx := context.Background()
	d, s, id, _ := aufbau(t)
	geheim := filepath.Join(filepath.Dir(d.ordner), "geheim.txt")
	os.WriteFile(geheim, []byte("geheim"), 0o600)
	dos, _ := d.TextAblegen(ctx, id, gueltigerText)

	for _, pfad := range []string{"../geheim.txt", "1/../../geheim.txt", geheim} {
		if err := s.DossierDateien(ctx, dos.ID, pfad, pfad); err != nil {
			t.Fatal(err)
		}
		if got, err := d.Datei(ctx, id, 1, "pdf"); err == nil {
			t.Errorf("Pfad %q lieferte %q statt eines Fehlers", pfad, got)
		}
	}
}

func TestAusfuehrenMeldetFehler(t *testing.T) {
	if err := ausfuehren(context.Background(), "programm-das-es-nicht-gibt"); err == nil {
		t.Error("erwartet Fehler")
	}
}

func TestVorlageAusUmgebung(t *testing.T) {
	t.Setenv("STELLWERK_VORLAGE", "/etc/meine-vorlage.docx")
	if d := Neu(nil, "daten"); d.vorlage != "/etc/meine-vorlage.docx" {
		t.Errorf("Vorlage %q", d.vorlage)
	}
	t.Setenv("STELLWERK_VORLAGE", "")
	if d := Neu(nil, filepath.Join("a", "daten")); d.vorlage != filepath.Join("a", "vorlage.docx") {
		t.Errorf("Vorlage %q", d.vorlage)
	}
}

func TestDateiAlleFormate(t *testing.T) {
	ctx := context.Background()
	d, _, id, _ := aufbau(t)
	d.TextAblegen(ctx, id, gueltigerText)
	if _, err := d.Erzeugen(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	erwartet := map[string]string{
		"docx": "a.docx", "anschreiben-docx": "a.docx", "anschreiben-pdf": "a.pdf",
		"lebenslauf-docx": "l.docx", "lebenslauf-pdf": "l.pdf", "pdf": "gesamt.pdf", "gesamt-pdf": "gesamt.pdf",
	}
	for format, name := range erwartet {
		pfad, err := d.Datei(ctx, id, 1, format)
		if err != nil {
			t.Errorf("%s: %v", format, err)
			continue
		}
		if filepath.Base(pfad) != name || filepath.Base(filepath.Dir(pfad)) != "v1" {
			t.Errorf("%s: %q, erwartet v1/%s", format, pfad, name)
		}
	}
	for _, format := range []string{"", "zip", "lebenslauf", "../pdf", "gesamt-docx"} {
		if _, err := d.Datei(ctx, id, 1, format); !errors.Is(err, store.ErrNichtGefunden) {
			t.Errorf("Format %q: erwartet ErrNichtGefunden, bekam %v", format, err)
		}
	}
	// Fehlt eine Einzeldatei, ist die Version nicht brauchbar.
	os.Remove(filepath.Join(d.ordner, "1", "v1", "l.pdf"))
	if _, err := d.Datei(ctx, id, 1, "lebenslauf-pdf"); err == nil {
		t.Error("fehlende Datei muss ein Fehler sein")
	}
}

func TestGrundAus(t *testing.T) {
	for ein, want := range map[string]string{
		"Fehler: Anschreiben hat 2 Seiten, erlaubt ist 1: Text kürzen":                  "Anschreiben hat 2 Seiten, erlaubt ist 1: Text kürzen",
		"Traceback (most recent call last):\n  File \"/x/y.py\", line 3\nValueError: x": "Skript fehlgeschlagen",
		"": "Skript fehlgeschlagen",
		"Warnung\nFehler: Vorlage nicht gefunden\n": "Vorlage nicht gefunden",
		"Fehler: " + strings.Repeat("ä", 300):       strings.Repeat("ä", 200),
	} {
		if got := grundAus(ein); got != want {
			t.Errorf("grundAus(%.40q) = %q, erwartet %q", ein, got, want)
		}
	}
}

func TestAusfuehrenGibtNurDenGrundWeiter(t *testing.T) {
	// Python-Aufruf ist in der CI da; ohne Python wird der Test übersprungen.
	py, err := exec.LookPath("python3")
	if err != nil {
		if py, err = exec.LookPath("python"); err != nil {
			t.Skip("kein Python")
		}
	}
	err = ausfuehren(context.Background(), py, "-c", "import sys; print('Fehler: Anschreiben hat 2 Seiten', file=sys.stderr); sys.exit(1)")
	var g *model.DossierGescheitert
	if !errors.As(err, &g) || g.Grund != "Anschreiben hat 2 Seiten" {
		t.Fatalf("Fehler: %v", err)
	}
	if !strings.Contains(g.Ursache.Error(), "exit status 1") {
		t.Errorf("Ursache fürs Log fehlt: %v", g.Ursache)
	}
}
