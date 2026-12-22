package importer

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Erfundene Liste im Format der echten Stellenliste.
const liste = `# Stellenliste

Beschreibung, die keine Tabelle ist.

| Match | Stelle | Firma | Ort | Pensum | Passt | Fehlt | Status | Gefunden | Link |
|---|---|---|---|---|---|---|---|---|---|
| 91 | Junior Entwickler | Muster AG | Musterstadt | 100 % | EFZ, Python | wenig Praxis | Dossier | 22.12.2026 | https://muster.example/jobs/1 |
| 64 | IT Supporter:in | Beispiel Personal AG (Vermittler) | Beispieldorf | 80–100 % | EFZ | Ticketsystem | neu | 22.12.2026 | https://beispiel.example/job/2 |
| 50 | Kaputte Zeile | Muster AG | Musterstadt | 100 % | | | Quatsch | | https://muster.example/jobs/3 |
|  |  | Leere Stelle | | | | | neu | | |
`

func TestLesen(t *testing.T) {
	zeilen, fehler := Lesen(strings.NewReader(liste))
	if len(zeilen) != 2 || len(fehler) != 2 {
		t.Fatalf("erwartet 2 Zeilen und 2 Fehler, bekam %d und %d: %v", len(zeilen), len(fehler), fehler)
	}
	a, b := zeilen[0], zeilen[1]
	if a.Titel != "Junior Entwickler" || *a.Match != 91 || a.Status != model.StatusDossierBereit || a.PensumMin != 100 {
		t.Errorf("erste Zeile: %+v", a)
	}
	if !b.IstVermittler || b.Firma != "Beispiel Personal AG" || b.PensumMin != 80 || b.PensumMax != 100 || b.Status != model.StatusGefunden {
		t.Errorf("zweite Zeile: %+v", b)
	}
}

func TestImportierenIstWiederholbar(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	st := store.New(d)
	zeilen, _ := Lesen(strings.NewReader(liste))

	e, err := Importieren(ctx, st, zeilen, nil)
	if err != nil || e.Neu != 2 || e.Bekannt != 0 {
		t.Fatalf("erster Import: %+v %v", e, err)
	}
	jobs, _ := st.Jobs(ctx, store.JobFilter{Sortierung: "match"})
	if len(jobs) != 2 || *jobs[0].Match != 91 || jobs[0].Status != model.StatusDossierBereit {
		t.Fatalf("Stellen: %+v", jobs)
	}
	v, _ := st.Verlauf(ctx, jobs[0].ID)
	if len(v) != 2 {
		t.Fatalf("Verlauf nach Import: %+v", v)
	}

	// Der Status ist inzwischen weiter; ein zweiter Import darf ihn nicht zurücksetzen.
	_ = st.StatusSetzen(ctx, jobs[0].ID, model.StatusBeworben, "")
	e, _ = Importieren(ctx, st, zeilen, nil)
	if e.Neu != 0 || e.Bekannt != 2 {
		t.Fatalf("zweiter Import: %+v", e)
	}
	if j, _ := st.Job(ctx, jobs[0].ID); j.Status != model.StatusBeworben {
		t.Fatalf("Status überschrieben: %s", j.Status)
	}
}

func TestBeworbenAmAusDerListe(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	st := store.New(d)
	text := "| Stelle | Firma | Ort | Status | Beworben am |\n|---|---|---|---|---|\n" +
		"| Entwickler | Muster AG | Musterstadt | beworben | 15.12.2026 |\n" +
		"| Supporter | Beispiel AG | Beispieldorf | beworben | |\n"
	zeilen, fehler := Lesen(strings.NewReader(text))
	if len(zeilen) != 2 || len(fehler) != 0 {
		t.Fatalf("Zeilen %d, Fehler %v", len(zeilen), fehler)
	}
	if _, err := Importieren(ctx, st, zeilen, nil); err != nil {
		t.Fatal(err)
	}
	jobs, _ := st.Jobs(ctx, store.JobFilter{})
	for _, j := range jobs {
		if j.BeworbenAm == nil {
			t.Fatalf("%s ohne Datum", j.Titel)
		}
		if j.Titel == "Entwickler" && j.BeworbenAm.Format("02.01.2006") != "15.12.2026" {
			t.Errorf("Datum aus der Liste verloren: %v", j.BeworbenAm)
		}
	}
	if _, fehler := Lesen(strings.NewReader("| Stelle | Beworben am |\n|---|---|\n| X | gestern |\n")); len(fehler) != 1 {
		t.Errorf("ungültiges Datum nicht gemeldet: %v", fehler)
	}
}
