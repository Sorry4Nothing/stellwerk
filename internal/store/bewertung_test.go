package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// bewertungStelle legt eine Stelle an und setzt den Vorfilter (erfundene Daten).
func bewertungStelle(t *testing.T, s *Store, titel, text, vorfilter string) model.Job {
	t.Helper()
	j, _, err := s.StelleSpeichern(context.Background(), model.NeueStelle{Titel: titel, Firma: "Muster AG " + titel, Ort: "Musterstadt", Text: text})
	if err != nil {
		t.Fatal(err)
	}
	if vorfilter != "" {
		if err := s.VorfilterSetzen(context.Background(), j.ID, vorfilter, ""); err != nil {
			t.Fatal(err)
		}
	}
	return j
}

func TestBewertungOffenUndZaehlen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	offen := bewertungStelle(t, s, "Offen", "Text", model.VorfilterOK)
	bewertungStelle(t, s, "Aussortiert", "Text", model.VorfilterAus)
	bewertungStelle(t, s, "Ungeprueft", "Text", "")
	abgelaufen := bewertungStelle(t, s, "Abgelaufen", "Text", model.VorfilterOK)
	_ = s.AbgelaufenSetzen(ctx, abgelaufen.ID, true)
	beworben := bewertungStelle(t, s, "Beworben", "Text", model.VorfilterOK)
	_ = s.StatusSetzen(ctx, beworben.ID, model.StatusBeworben, "")
	bewertet := bewertungStelle(t, s, "Bewertet", "Text", model.VorfilterOK)
	_ = s.MatchSetzen(ctx, bewertet.ID, 70, "a", "b")
	ohneText := bewertungStelle(t, s, "OhneText", " \n\t", model.VorfilterOK)

	jobs, err := s.BewertungOffen(ctx, 10)
	if err != nil || len(jobs) != 1 || jobs[0].ID != offen.ID {
		t.Fatalf("offen: %+v %v", jobs, err)
	}
	if n, k, err := s.BewertungZaehlen(ctx); err != nil || n != 1 || k != 1 {
		t.Fatalf("zählen: offen=%d ohneText=%d %v", n, k, err)
	}
	if jobs, _ := s.BewertungOffen(ctx, 0); len(jobs) != 0 {
		t.Fatal("limit 0 liefert nichts")
	}

	// Hinweis «Inserat-Text fehlt»: einmal setzen, danach nicht wieder.
	if n, err := s.TextFehltMarkieren(ctx); err != nil || n != 1 {
		t.Fatalf("markieren: %d %v", n, err)
	}
	if n, _ := s.TextFehltMarkieren(ctx); n != 0 {
		t.Fatalf("zweites Markieren: %d", n)
	}
	if got, _ := s.Job(ctx, ohneText.ID); got.Fehlt != model.HinweisTextFehlt || got.Match != nil {
		t.Fatalf("ohne Text: %+v", got)
	}
	// Die anderen Stellen bleiben unberührt, auch die bewertete.
	if got, _ := s.Job(ctx, bewertet.ID); got.Fehlt != "b" {
		t.Fatalf("bewertete Stelle verändert: %+v", got)
	}

	// Text kommt später: der Hinweis verschwindet und die Stelle ist offen.
	if _, _, err := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "OhneText", Firma: "Muster AG OhneText", Ort: "Musterstadt", Text: "Jetzt da"}); err != nil {
		t.Fatal(err)
	}
	// Der Text war nur Leerraum und wird nicht aufgefüllt: von Hand nachtragen.
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET text = 'Jetzt da' WHERE id = ?`, ohneText.ID); err != nil {
		t.Fatal(err)
	}
	_, _ = s.TextFehltMarkieren(ctx)
	if got, _ := s.Job(ctx, ohneText.ID); got.Fehlt != "" {
		t.Fatalf("Hinweis blieb stehen: %q", got.Fehlt)
	}
	if jobs, _ := s.BewertungOffen(ctx, 10); len(jobs) != 2 {
		t.Fatalf("offen nach Nachtrag: %d", len(jobs))
	}
}

func TestBewertungSetzenUeberschreibtNie(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	s.jetzt = func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	j := bewertungStelle(t, s, "Offen", "Text", model.VorfilterOK)

	if _, err := s.BewertungSetzen(ctx, j.ID, BewertungErgebnis{Match: 101, Passt: "a", Fehlt: "b", Modell: "modell"}); err == nil {
		t.Fatal("Match 101 müsste abgelehnt werden")
	}
	if gesetzt, err := s.BewertungSetzen(ctx, j.ID, BewertungErgebnis{Match: 77, Passt: "passt", Fehlt: "fehlt", Modell: "klein"}); err != nil || !gesetzt {
		t.Fatalf("erste Bewertung: %v %v", gesetzt, err)
	}
	got, _ := s.Job(ctx, j.ID)
	if *got.Match != 77 || got.BewertetVon != "klein" || got.BewertetAm == nil || !got.BewertetAm.Equal(s.jetzt()) {
		t.Fatalf("gespeichert: %+v", got)
	}
	if gesetzt, err := s.BewertungSetzen(ctx, j.ID, BewertungErgebnis{Match: 10, Passt: "x", Fehlt: "y", Modell: "gross"}); err != nil || gesetzt {
		t.Fatalf("zweite Bewertung darf nicht schreiben: %v %v", gesetzt, err)
	}
	if got, _ := s.Job(ctx, j.ID); *got.Match != 77 || got.BewertetVon != "klein" {
		t.Fatalf("überschrieben: %+v", got)
	}

	// Ein Match über die API (MatchSetzen) trägt «extern» und die Zeit ein.
	k := bewertungStelle(t, s, "Zweite", "Text", model.VorfilterOK)
	_ = s.MatchSetzen(ctx, k.ID, 60, "a", "b")
	if got, _ := s.Job(ctx, k.ID); got.BewertetVon != "extern" || got.BewertetAm == nil {
		t.Fatalf("extern: %+v", got)
	}
}

func TestBewertungLaeufeBleibenBegrenzt(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	if l, err := s.BewertungLetzterLauf(ctx); err != nil || l != nil {
		t.Fatalf("ohne Lauf: %+v %v", l, err)
	}
	start := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		ende := start.Add(time.Duration(i) * time.Minute)
		err := s.BewertungLaufSpeichern(ctx, model.BewertungLauf{Start: ende, Ende: &ende, Modell: "m", Geprueft: i, Bewertet: 1, Fehler: fmt.Sprint("f", i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bewertung_lauf`).Scan(&n)
	if n != 50 {
		t.Fatalf("Läufe: %d", n)
	}
	l, _ := s.BewertungLetzterLauf(ctx)
	if l.Geprueft != 59 || l.Fehler != "f59" || l.Ende == nil || !l.Start.Equal(start.Add(59*time.Minute)) {
		t.Fatalf("letzter Lauf: %+v", l)
	}
}
