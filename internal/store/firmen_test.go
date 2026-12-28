package store

import (
	"context"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func hosts(ks []Kandidat) []string {
	var out []string
	for _, k := range ks {
		out = append(out, k.Host)
	}
	return out
}

func gleich(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFirmenOffenReihenfolgeUndFristen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	jetzt := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	s.jetzt = func() time.Time { return jetzt }

	liste := []Kandidat{
		{Host: "zeta.example", Name: "Zeta AG", Website: "https://zeta.example/"},
		{Host: "alfa.example", Name: "alfa AG", Website: "https://alfa.example/"},
		{Host: "it-b.example", Name: "Beta IT AG", Website: "https://it-b.example/", Prioritaet: 1},
		{Host: "it-a.example", Name: "Alpha Software AG", Website: "https://it-a.example/", Prioritaet: 1},
	}
	if err := s.FirmenErsetzen(ctx, liste); err != nil {
		t.Fatal(err)
	}
	offen, err := s.FirmenOffen(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	// IT zuerst, dann nach Name ohne Gross-/Kleinschreibung.
	if want := []string{"it-a.example", "it-b.example", "alfa.example", "zeta.example"}; !gleich(hosts(offen), want) {
		t.Fatalf("Reihenfolge = %v, erwartet %v", hosts(offen), want)
	}
	if got, _ := s.FirmenOffen(ctx, 2); len(got) != 2 {
		t.Errorf("limit 2 lieferte %d", len(got))
	}

	// Ergebnisse: keine, verboten, gesperrt, gefunden. Nichts ist mehr fällig.
	for h, e := range map[string]string{"it-a.example": PruefKeine, "it-b.example": PruefVerboten, "alfa.example": PruefGesperrt, "zeta.example": PruefGefunden} {
		if err := s.FirmaErgebnis(ctx, h, e, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.FirmenOffen(ctx, 10); len(got) != 0 {
		t.Fatalf("direkt nach der Prüfung fällig: %v", hosts(got))
	}

	for _, c := range []struct {
		was     string
		spaeter time.Duration
		want    []string
	}{
		{"kurz vor der kurzen Frist", FristKeine - time.Minute, nil},
		{"nach der kurzen Frist: nur «keine»", FristKeine + time.Minute, []string{"it-a.example"}},
		{"kurz vor der langen Frist: Sperre und Verbot noch nicht", FristSperre - time.Minute, []string{"it-a.example"}},
		{"nach der langen Frist: auch Verbot und Sperre, «gefunden» nie", FristSperre + time.Minute, []string{"it-a.example", "it-b.example", "alfa.example"}},
		{"nach einem Jahr: «gefunden» bleibt aussen vor", 365 * 24 * time.Hour, []string{"it-a.example", "it-b.example", "alfa.example"}},
	} {
		s.jetzt = func() time.Time { return jetzt.Add(c.spaeter) }
		got, err := s.FirmenOffen(ctx, 10)
		if err != nil || !gleich(hosts(got), c.want) {
			t.Errorf("%s: %v, %v; erwartet %v", c.was, hosts(got), err, c.want)
		}
	}
}

func TestFirmenErsetzenBehaeltErgebnisseUndRaeumtAuf(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	k := func(h string, p int) Kandidat {
		return Kandidat{Host: h + ".example", Name: h, Website: "https://" + h + ".example/", Prioritaet: p}
	}
	if err := s.FirmenErsetzen(ctx, []Kandidat{k("a", 0), k("b", 0), k("c", 0), k("d", 0)}); err != nil {
		t.Fatal(err)
	}
	_ = s.FirmaErgebnis(ctx, "a.example", PruefKeine, "")
	_ = s.FirmaErgebnis(ctx, "b.example", PruefGefunden, "https://b.example/jobs")
	_ = s.FirmaErgebnis(ctx, "c.example", PruefGesperrt, "")

	// Neue Liste: a bleibt (jetzt IT), d fehlt (offen, fällt weg), c fehlt (gesperrt, fällt weg),
	// b fehlt, bleibt aber wegen «gefunden»; e ist neu.
	if err := s.FirmenErsetzen(ctx, []Kandidat{k("a", 1), k("e", 1)}); err != nil {
		t.Fatal(err)
	}
	z, err := s.FirmenZaehlen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := FirmenZahlen{Gesamt: 3, Offen: 1, Geprueft: 2, Gefunden: 1, Keine: 1, ITGesamt: 2, ITGeprueft: 1}
	if z != want {
		t.Errorf("Zahlen = %+v, erwartet %+v", z, want)
	}
	// a hat sein Ergebnis behalten: nicht fällig; nur e ist offen.
	if got, _ := s.FirmenOffen(ctx, 10); !gleich(hosts(got), []string{"e.example"}) {
		t.Errorf("offen = %v", hosts(got))
	}
	// Eine leere Liste löscht nichts.
	if err := s.FirmenErsetzen(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if z, _ := s.FirmenZaehlen(ctx); z.Gesamt != 3 {
		t.Errorf("leere Liste hat gelöscht: %+v", z)
	}
}

func TestFirmenZaehlenLeer(t *testing.T) {
	if z, err := neuerStore(t).FirmenZaehlen(context.Background()); err != nil || z != (FirmenZahlen{}) {
		t.Errorf("leere Tabelle: %+v, %v", z, err)
	}
}

func TestJobsOhneTextUndVersuch(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	jetzt := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	s.jetzt = func() time.Time { return jetzt }
	mk := func(titel, text string) int64 {
		j, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: titel, Firma: "Beispiel AG", Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	mk("Mit Text", "Inserat")
	ohne, abgelaufen, beworben := mk("Ohne Text", ""), mk("Abgelaufen", ""), mk("Beworben", "")
	if err := s.AbgelaufenSetzen(ctx, abgelaufen, true); err != nil {
		t.Fatal(err)
	}
	if err := s.StatusSetzen(ctx, beworben, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}

	liste := func(vor time.Time) []int64 {
		js, err := s.JobsOhneText(ctx, vor, vor)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, j := range js {
			ids = append(ids, j.ID)
		}
		return ids
	}
	if got := liste(jetzt.Add(-7 * 24 * time.Hour)); len(got) != 1 || got[0] != ohne {
		t.Fatalf("erwartet nur die offene Stelle ohne Text, bekam %v", got)
	}
	if err := s.TextVersuchVermerken(ctx, ohne); err != nil {
		t.Fatal(err)
	}
	if got := liste(jetzt.Add(-7 * 24 * time.Hour)); len(got) != 0 {
		t.Errorf("direkt nach dem Versuch: %v", got)
	}
	if got := liste(jetzt.Add(time.Minute)); len(got) != 1 {
		t.Errorf("nach Ablauf der Frist: %v", got)
	}
}
