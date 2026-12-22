package einstellungen

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

func datei() config.Datei {
	return config.Datei{
		Suche:     config.Suche{Begriffe: []string{"ICT Support"}, Orte: []string{"Musterstadt"}},
		Vorfilter: config.Vorfilter{KoTitel: []string{"Senior"}, MinPensum: 80, Stichworte: []string{"Support", "ict support"}},
		Lauf:      config.Lauf{Zeiten: []string{"07:30"}},
	}
}

func neuerDienst(t *testing.T) *Dienst {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return &Dienst{Store: store.New(d), Datei: datei()}
}

func TestOhneGespeichertesGiltConfigYaml(t *testing.T) {
	ctx := context.Background()
	d := neuerDienst(t)
	e, err := d.Lesen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if e.UmkreisKm != StandardUmkreisKm || e.PensumMin != 80 || !e.Suche.Aktiv || !slices.Equal(e.Suche.Zeiten, []string{"07:30"}) {
		t.Fatalf("Vorgaben: %+v", e)
	}
	// Anzeige: Begriffe, Stichworte (ohne Doppelte) und ausgeschlossene Titelwörter.
	if want := []string{"ICT Support", "Support", "-Senior"}; !slices.Equal(e.Stichwoerter, want) {
		t.Fatalf("Stichwörter %v", e.Stichwoerter)
	}
	// Wirksam bleibt genau die Konfiguration, nichts wird dazugemischt.
	if v := d.Vorfilter(ctx); !slices.Equal(v.Stichworte, []string{"Support", "ict support"}) || !slices.Equal(v.KoTitel, []string{"Senior"}) || v.MinPensum != 80 {
		t.Fatalf("Vorfilter: %+v", v)
	}
	if s := d.Suche(ctx); !slices.Equal(s.Begriffe, []string{"ICT Support"}) || !slices.Equal(s.Orte, []string{"Musterstadt"}) {
		t.Fatalf("Suche: %+v", s)
	}
}

func TestGespeichertesGehtVor(t *testing.T) {
	ctx := context.Background()
	d := neuerDienst(t)
	err := d.Store.EinstellungenSchreiben(ctx, map[string]string{
		KeyStichwoerter: `["React","-Praktikum"]`, KeyPensum: `60`, KeySucheAktiv: `false`, KeySucheZeiten: `["06:00","18:00"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	v := d.Vorfilter(ctx)
	if !slices.Equal(v.Stichworte, []string{"React"}) || !slices.Equal(v.KoTitel, []string{"Praktikum"}) || v.MinPensum != 60 {
		t.Fatalf("Vorfilter: %+v", v)
	}
	if s := d.Suche(ctx); !slices.Equal(s.Begriffe, []string{"React"}) || !slices.Equal(s.Orte, []string{"Musterstadt"}) {
		t.Fatalf("Suche: %+v", s)
	}
	if z, aktiv := d.Zeiten(ctx); aktiv || !slices.Equal(z, []string{"06:00", "18:00"}) {
		t.Fatalf("Zeiten: %v %v", z, aktiv)
	}
	// Die Prüffunktion liest bei jedem Aufruf neu.
	pruefen := d.VorfilterFunc()
	if erg, _ := pruefen(model.Job{Titel: "Praktikum Support", Text: "React"}); erg != model.VorfilterAus {
		t.Fatalf("Praktikum müsste ausgeschlossen sein: %q", erg)
	}
	_ = d.Store.EinstellungenSchreiben(ctx, map[string]string{KeyStichwoerter: `["Support"]`})
	if erg, _ := pruefen(model.Job{Titel: "Praktikum Support"}); erg != model.VorfilterOK {
		t.Fatalf("nach der Änderung müsste es passen: %q", erg)
	}
}

func TestTrennen(t *testing.T) {
	such, aus := Trennen([]string{"React", " -Senior ", "-", "", "SQL"})
	if !slices.Equal(such, []string{"React", "SQL"}) || !slices.Equal(aus, []string{"Senior"}) {
		t.Fatalf("%v %v", such, aus)
	}
}

// Vorrang: Einstellungen vor Profil-Datei vor config.yaml. Das Profil ist erfunden.
func TestProfilVorConfigAberNachEinstellungen(t *testing.T) {
	ctx := context.Background()
	d := neuerDienst(t)
	pfad := filepath.Join(t.TempDir(), "profil.md")
	text := "## Gesucht\n- Webentwicklung, Betriebsinformatik\n\n## K.o.\n- Praktikum, Pensum unter 60 %\n"
	if err := os.WriteFile(pfad, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d.Profil = &vorfilter.ProfilDatei{Pfad: pfad}

	// Profil ersetzt K.o. und Pensum aus config.yaml (Senior, 80 %), die Stichwörter bleiben ...
	v := d.Vorfilter(ctx)
	if !slices.Equal(v.KoTitel, []string{"Praktikum"}) || v.MinPensum != 60 || !slices.Equal(v.Stichworte, []string{"Support", "ict support"}) {
		t.Fatalf("Profil: %+v", v)
	}
	// ... und das Dashboard zeigt, was wirklich gilt.
	if e, _ := d.Lesen(ctx); e.PensumMin != 60 || !slices.Contains(e.Stichwoerter, "-Praktikum") {
		t.Fatalf("Anzeige: %+v", e)
	}

	// Nur das Pensum gespeichert: die übrigen Regeln bleiben beim Profil.
	_ = d.Store.EinstellungenSchreiben(ctx, map[string]string{KeyPensum: `90`})
	if v := d.Vorfilter(ctx); v.MinPensum != 90 || !slices.Equal(v.KoTitel, []string{"Praktikum"}) {
		t.Fatalf("Pensum gespeichert: %+v", v)
	}

	// Stichwörter gespeichert: Einstellungen gewinnen, das Profil steuert nichts mehr bei.
	_ = d.Store.EinstellungenSchreiben(ctx, map[string]string{KeyStichwoerter: `["React"]`})
	if v := d.Vorfilter(ctx); !slices.Equal(v.Stichworte, []string{"React"}) || len(v.KoTitel) != 0 {
		t.Fatalf("Einstellungen: %+v", v)
	}
}

func TestProfilDateiFehltConfigYamlGilt(t *testing.T) {
	d := neuerDienst(t)
	d.Profil = &vorfilter.ProfilDatei{Pfad: filepath.Join(t.TempDir(), "gibt-es-nicht.md")}
	if v := d.Vorfilter(context.Background()); !slices.Equal(v.KoTitel, []string{"Senior"}) || v.MinPensum != 80 {
		t.Fatalf("Vorfilter: %+v", v)
	}
}
