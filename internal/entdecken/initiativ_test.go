package entdecken

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// Alte Einträge neu einstufen: «aus», IT-Firmen zusätzlich nach «Initiativ möglich». Match und Status bleiben.
func TestJobseitenNeuEinstufen(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	st := store.New(d)
	lege := func(titel, firma, url, text string) model.Job {
		j, _, err := st.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: firma, URL: url, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.VorfilterSetzen(ctx, j.ID, model.VorfilterOK, "")
		return j
	}
	it := lege("Werde Teil unseres Teams", "Muster GmbH", "https://a.example/jobs", "Zurzeit ist keine Stelle ausgeschrieben.\nWir freuen uns über deine Initiativbewerbung!\nFrontend Engineer")
	pflege := lege("Spontanbewerbung", "Pflegeheim Muster", "https://b.example/jobs", "")
	echt := lege("Software Engineer", "Muster AG", "https://c.example/1", "Werde Teil unseres Teams\nDeine Aufgaben\nGo\nDein Profil\nGo")
	if err := st.MatchSetzen(ctx, it.ID, 30, "", ""); err != nil {
		t.Fatal(err)
	}
	i := &Initiativ{Speicher: st, Log: slog.New(slog.DiscardHandler)}
	n := &vorfilter.Neupruefer{Speicher: st, Pruefen: vorfilter.Neu(config.Vorfilter{Stichworte: []string{"Go"}}), Log: i.Log, KeineStelle: i.AusStelle}
	if _, err := n.Lauf(ctx); err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		id  int64
		erg string
	}{{it.ID, "aus"}, {pflege.ID, "aus"}, {echt.ID, "ok"}} {
		if j, _ := st.Job(ctx, f.id); j.Vorfilter != f.erg || j.Status != model.StatusGefunden {
			t.Errorf("%s: %s «%s»", j.Titel, j.Vorfilter, j.VorfilterGrund)
		}
	}
	if j, _ := st.Job(ctx, it.ID); j.Match == nil || *j.Match != 30 {
		t.Error("Match verändert")
	}
	l, err := st.InitiativListe(ctx)
	if err != nil || len(l) != 1 || l[0].Firma != "Muster GmbH" || l[0].URL != "https://a.example/jobs" {
		t.Errorf("Initiativ = %+v, %v", l, err)
	}
	// Eine Firma ohne IT-Bezug kommt auch über den Crawler nicht hinein.
	i.Melden(ctx, firmen.Einladung{Firma: "Gärtnerei Muster", Karriereseite: "https://d.example/jobs"})
	if l, _ := st.InitiativListe(ctx); len(l) != 1 {
		t.Errorf("Initiativ = %+v", l)
	}
}

func TestTextReihenfolge(t *testing.T) {
	jobs := textReihenfolge([]model.Job{
		{ID: 1, Titel: "Maurer", Vorfilter: "aus", VorfilterGrund: "Titel passt nicht zum Suchprofil"},
		{ID: 2, Titel: "Senior", Vorfilter: "aus", VorfilterGrund: "Titel enthält «Senior»"},
		{ID: 3, Titel: "Mitarbeiter", Vorfilter: "ok"},
		{ID: 4, Titel: "Software Engineer", Vorfilter: "ok"},
		{ID: 5, Titel: "Senior", Vorfilter: "aus", VorfilterGrund: "Titel enthält «Senior»"},
		{ID: 6, Titel: "Jobs", Vorfilter: "aus", VorfilterGrund: "Keine ausgeschriebene Stelle"},
	}, func(j model.Job) bool { return j.ID == 4 }, func(j model.Job) bool { return j.ID >= 5 })
	// 5 kommt trotz «aus» dran, weil ihre eigene Seite bekannt ist, aber zuletzt.
	if len(jobs) != 4 || jobs[0].ID != 4 || jobs[1].ID != 3 || jobs[2].ID != 1 || jobs[3].ID != 5 {
		t.Errorf("Reihenfolge: %+v", jobs)
	}
}
