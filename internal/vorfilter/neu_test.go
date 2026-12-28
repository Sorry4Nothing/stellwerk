package vorfilter

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

type neuUmgebung struct {
	t      *testing.T
	st     *store.Store
	regeln config.Vorfilter
	n      *Neupruefer
}

func neueNeuUmgebung(t *testing.T, c config.Vorfilter) *neuUmgebung {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	u := &neuUmgebung{t: t, st: store.New(d), regeln: c}
	u.n = &Neupruefer{
		Speicher: u.st,
		Pruefen:  func(j model.Job) (string, string) { return Pruefen(u.regeln, j) },
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return u
}

// stelle legt eine Stelle an und wendet den Vorfilter wie beim Anlegen an.
func (u *neuUmgebung) stelle(titel, text string) model.Job {
	u.t.Helper()
	j, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: titel, Firma: "Muster AG", Ort: "Musterstadt", Text: text, URL: "https://muster.example/" + titel,
	})
	if err != nil {
		u.t.Fatal(err)
	}
	erg, grund := Pruefen(u.regeln, j)
	if err := u.st.VorfilterSetzen(context.Background(), j.ID, erg, grund); err != nil {
		u.t.Fatal(err)
	}
	return j
}

func (u *neuUmgebung) vorfilter(id int64) string {
	u.t.Helper()
	j, err := u.st.Job(context.Background(), id)
	if err != nil {
		u.t.Fatal(err)
	}
	return j.Vorfilter
}

func TestNeuGeaenderteStichwoerter(t *testing.T) {
	ctx := context.Background()
	u := neueNeuUmgebung(t, config.Vorfilter{Stichworte: []string{"Support"}})
	passt := u.stelle("Mitarbeiter A", "Support im Alltag")
	passtNicht := u.stelle("Mitarbeiter B", "Gartenarbeit")
	if u.vorfilter(passt.ID) != model.VorfilterOK || u.vorfilter(passtNicht.ID) != model.VorfilterAus {
		t.Fatal("Ausgangslage falsch")
	}
	// Match bleibt, auch wenn die Stelle jetzt ausgesiebt wird.
	if err := u.st.MatchSetzen(ctx, passt.ID, 77, "Go", ""); err != nil {
		t.Fatal(err)
	}

	u.regeln.Stichworte = []string{"Garten"}
	if n, err := u.n.Lauf(ctx); err != nil || n != 2 {
		t.Fatalf("erwartet 2 geänderte Stellen, bekam %d (%v)", n, err)
	}
	if u.vorfilter(passt.ID) != model.VorfilterAus || u.vorfilter(passtNicht.ID) != model.VorfilterOK {
		t.Fatal("Ergebnisse müssten getauscht sein")
	}
	if j, _ := u.st.Job(ctx, passt.ID); j.Match == nil || *j.Match != 77 || j.VorfilterGrund == "" {
		t.Fatalf("Match muss bleiben, Grund muss stehen: %+v", j)
	}
	// Zweiter Lauf ohne neue Regeln ändert nichts.
	if n, err := u.n.Lauf(ctx); err != nil || n != 0 {
		t.Fatalf("zweiter Lauf: %d (%v)", n, err)
	}
}

func TestNeuNachgetragenerText(t *testing.T) {
	ctx := context.Background()
	u := neueNeuUmgebung(t, config.Vorfilter{Stichworte: []string{"Support"}})
	j := u.stelle("Mitarbeiter", "") // ohne Text entscheidet der Titel
	if u.vorfilter(j.ID) != model.VorfilterAus {
		t.Fatal("ohne Text und ohne passenden Titel muss die Stelle aus sein")
	}
	// Text kommt nachträglich über eine bekannte Stelle (leeres Feld wird aufgefüllt).
	_, neu, err := u.st.StelleSpeichern(ctx, model.NeueStelle{
		Titel: "Mitarbeiter", Firma: "Muster AG", Ort: "Musterstadt", Text: "Support im Lager", URL: "https://muster.example/Mitarbeiter",
	})
	if err != nil || neu {
		t.Fatalf("bekannte Stelle erwartet: neu=%v err=%v", neu, err)
	}
	if n, _ := u.n.Lauf(ctx); n != 1 || u.vorfilter(j.ID) != model.VorfilterOK {
		t.Fatalf("mit Stichwort im Text muss die Stelle wieder ok sein (geändert: %d)", n)
	}
}

func TestNeuLaesstAndereStatusUnberuehrt(t *testing.T) {
	ctx := context.Background()
	u := neueNeuUmgebung(t, config.Vorfilter{Stichworte: []string{"Support"}})
	beworben := u.stelle("Mitarbeiter A", "Support")
	offen := u.stelle("Mitarbeiter B", "Support")
	if err := u.st.StatusSetzen(ctx, beworben.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	u.regeln.Stichworte = []string{"Garten"}
	if n, _ := u.n.Lauf(ctx); n != 1 {
		t.Fatalf("erwartet 1 geänderte Stelle, bekam %d", n)
	}
	if u.vorfilter(beworben.ID) != model.VorfilterOK || u.vorfilter(offen.ID) != model.VorfilterAus {
		t.Fatal("nur die Stelle im Status «gefunden» darf sich ändern")
	}
}

func TestNeuAbgelaufenUndWiederOffen(t *testing.T) {
	ctx := context.Background()
	u := neueNeuUmgebung(t, config.Vorfilter{})
	j := u.stelle("Mitarbeiter", "Text")
	_ = u.st.AbgelaufenSetzen(ctx, j.ID, true)
	if n, _ := u.n.Lauf(ctx); n != 1 || u.vorfilter(j.ID) != model.VorfilterAus {
		t.Fatalf("abgelaufene Stelle muss aus sein (geändert: %d)", n)
	}
	_ = u.st.AbgelaufenSetzen(ctx, j.ID, false)
	if n, _ := u.n.Lauf(ctx); n != 1 || u.vorfilter(j.ID) != model.VorfilterOK {
		t.Fatalf("wieder offene Stelle muss ok sein (geändert: %d)", n)
	}
}

// gesperrterSpeicher hält den ersten Lauf an, damit ein zweiter Aufruf gleichzeitig kommt.
type gesperrterSpeicher struct {
	Speicher
	mu     sync.Mutex
	lesen  int
	warten chan struct{}
	los    chan struct{}
}

func (g *gesperrterSpeicher) GefundeneStellen(ctx context.Context) ([]model.Job, error) {
	g.mu.Lock()
	g.lesen++
	erster := g.lesen == 1
	g.mu.Unlock()
	if erster {
		close(g.warten)
		<-g.los
	}
	return g.Speicher.GefundeneStellen(ctx)
}

func TestNeuGleichzeitigeAufrufeFallenZusammen(t *testing.T) {
	u := neueNeuUmgebung(t, config.Vorfilter{})
	g := &gesperrterSpeicher{Speicher: u.st, warten: make(chan struct{}), los: make(chan struct{})}
	u.n.Speicher = g
	fertig := make(chan struct{})
	go func() { _, _ = u.n.Lauf(context.Background()); close(fertig) }()
	<-g.warten
	for range 5 { // alle kehren sofort zurück und lösen zusammen genau einen weiteren Durchgang aus
		if n, err := u.n.Lauf(context.Background()); n != 0 || err != nil {
			t.Fatalf("gleichzeitiger Aufruf: %d (%v)", n, err)
		}
	}
	close(g.los)
	<-fertig
	if g.lesen != 2 {
		t.Fatalf("erwartet 2 Durchgänge, bekam %d", g.lesen)
	}
}

// Stellen, die nach der alten Regel wegen des Pensums «aus» waren, werden bei der Neuprüfung zu «vorbehalt»;
// bearbeitete Stellen bleiben unberührt.
func TestNeuAlteAusWegenPensumWirdVorbehalt(t *testing.T) {
	ctx := context.Background()
	u := neueNeuUmgebung(t, config.Vorfilter{Stichworte: []string{"Support"}, MinPensum: 80})
	alt, _, err := u.st.StelleSpeichern(ctx, model.NeueStelle{
		Titel: "Support", Firma: "Muster AG", Ort: "Musterstadt", Text: "Support", PensumMax: 60, URL: "https://muster.example/a",
	})
	if err != nil {
		t.Fatal(err)
	}
	bearbeitet, _, err := u.st.StelleSpeichern(ctx, model.NeueStelle{
		Titel: "Support B", Firma: "Muster AG", Ort: "Musterstadt", Text: "Support", PensumMax: 60, URL: "https://muster.example/b",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Zustand der alten Regel: «aus» mit altem Grundtext.
	for _, id := range []int64{alt.ID, bearbeitet.ID} {
		if err := u.st.VorfilterSetzen(ctx, id, model.VorfilterAus, "Pensum 60 % liegt unter 80 %"); err != nil {
			t.Fatal(err)
		}
	}
	if err := u.st.StatusSetzen(ctx, bearbeitet.ID, model.StatusPasstNicht, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := u.n.Lauf(ctx); err != nil || n != 1 {
		t.Fatalf("geändert: %d, %v", n, err)
	}
	j, _ := u.st.Job(ctx, alt.ID)
	if j.Vorfilter != model.VorfilterVorbehalt || j.VorfilterGrund != "Pensum 60 %, du suchst ab 80 %" {
		t.Fatalf("alt: %q %q", j.Vorfilter, j.VorfilterGrund)
	}
	if u.vorfilter(bearbeitet.ID) != model.VorfilterAus {
		t.Fatal("bearbeitete Stelle bleibt unberührt")
	}
}
