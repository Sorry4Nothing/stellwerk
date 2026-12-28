package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func fp(g string) Fingerabdruck {
	return Fingerabdruck{Gesamt: g, Profil: "p" + g, Faehigkeiten: "f" + g, Prompt: "s" + g, Inserat: "i" + g}
}

func alle(NeuKandidat) bool { return true }

// bewertet legt eine bewertete Stelle mit Fingerabdruck an (erfundene Daten).
func bewertet(t *testing.T, s *Store, titel string, match int, f Fingerabdruck) model.Job {
	t.Helper()
	ctx := context.Background()
	j := bewertungStelle(t, s, titel, "Text", model.VorfilterOK)
	if ok, err := s.BewertungSetzen(ctx, j.ID, BewertungErgebnis{Match: match, Passt: "passt", Fehlt: "nichts", Modell: "klein", Fingerabdruck: f}); err != nil || !ok {
		t.Fatalf("bewerten: %v %v", ok, err)
	}
	return j
}

func neukandidaten(t *testing.T, s *Store, alteNeu bool) []NeuKandidat {
	t.Helper()
	k, err := s.BewertungNeuKandidaten(context.Background(), alteNeu, alteNeu, -1, alle)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestBewertungErsetzenSchreibtAllesUndVerlauf(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	t0 := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	s.jetzt = func() time.Time { return t0 }
	j := bewertet(t, s, "Offen", 65, fp("1"))
	if _, err := s.db.ExecContext(ctx, `UPDATE job SET match_bei_bewerbung = 42 WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}

	k := neukandidaten(t, s, false)
	if len(k) != 1 || k[0].Alt != fp("1") {
		t.Fatalf("Kandidaten: %+v", k)
	}
	t1 := t0.Add(time.Hour)
	s.jetzt = func() time.Time { return t1 }
	if ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 101, Modell: "gross", Fingerabdruck: fp("2")}, "x"); err == nil || ok {
		t.Fatal("Match 101 müsste abgelehnt werden")
	}
	ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 78, Passt: "neu", Fehlt: "weniger", Modell: "gross", Fingerabdruck: fp("2")}, "Profil geändert")
	if err != nil || !ok {
		t.Fatalf("ersetzen: %v %v", ok, err)
	}

	got, _ := s.Job(ctx, j.ID)
	if *got.Match != 78 || got.Passt != "neu" || got.Fehlt != "weniger" || got.BewertetVon != "gross" || !got.BewertetAm.Equal(t1) {
		t.Fatalf("Felder: %+v", got)
	}
	if neu := neukandidaten(t, s, false); len(neu) != 1 || neu[0].Alt != fp("2") {
		t.Fatalf("Fingerabdruck nicht gespeichert: %+v", neu)
	}
	var bwb int
	_ = s.db.QueryRowContext(ctx, `SELECT match_bei_bewerbung FROM job WHERE id = ?`, j.ID).Scan(&bwb)
	if bwb != 42 {
		t.Fatalf("match_bei_bewerbung geändert: %d", bwb)
	}
	v, _ := s.Verlauf(ctx, j.ID)
	l := v[len(v)-1]
	if len(v) != 2 || l.Von != "gefunden" || l.Nach != "gefunden" || l.Notiz != "Match 65 → 78, Profil geändert" || !l.Zeit.Equal(t1) {
		t.Fatalf("Verlauf: %+v", v)
	}

	// Tieferer Match: wird genauso gespeichert.
	k = neukandidaten(t, s, false)
	if ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 55, Passt: "p", Modell: "gross", Fingerabdruck: fp("3")}, "Text geändert"); err != nil || !ok {
		t.Fatalf("tiefer: %v %v", ok, err)
	}
	v, _ = s.Verlauf(ctx, j.ID)
	if got, _ := s.Job(ctx, j.ID); *got.Match != 55 || v[len(v)-1].Notiz != "Match 78 → 55, Text geändert" {
		t.Fatalf("tiefer: %+v %+v", got, v)
	}
}

func TestBewertungErsetzenSchuetztVorWettlaufUndStatus(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j := bewertet(t, s, "Offen", 65, fp("1"))
	k := neukandidaten(t, s, false)

	// Jemand setzt zwischendurch einen Match von aussen: der gewinnt, der Verlauf bleibt leer.
	if err := s.MatchSetzen(ctx, j.ID, 10, "von Hand", ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 90, Passt: "p", Fingerabdruck: fp("2")}, "x"); err != nil || ok {
		t.Fatalf("Wettlauf: %v %v", ok, err)
	}
	if got, _ := s.Job(ctx, j.ID); *got.Match != 10 || got.Passt != "von Hand" {
		t.Fatalf("überschrieben: %+v", got)
	}
	if v, _ := s.Verlauf(ctx, j.ID); len(v) != 1 {
		t.Fatalf("Verlauf: %+v", v)
	}

	// Ab «beworben» bleibt der Match stehen, auch wenn der Kandidat noch von vorher stammt.
	b := bewertet(t, s, "Beworben", 70, fp("1"))
	k = neukandidaten(t, s, true)
	var kb NeuKandidat
	for _, x := range k {
		if x.Job.ID == b.ID {
			kb = x
		}
	}
	if err := s.StatusSetzen(ctx, b.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.BewertungErsetzen(ctx, kb, BewertungErgebnis{Match: 20, Passt: "p", Fingerabdruck: fp("2")}, "x"); err != nil || ok {
		t.Fatalf("beworben: %v %v", ok, err)
	}
	var m, bwb int
	_ = s.db.QueryRowContext(ctx, `SELECT match, match_bei_bewerbung FROM job WHERE id = ?`, b.ID).Scan(&m, &bwb)
	if m != 70 || bwb != 70 {
		t.Fatalf("match=%d bei_bewerbung=%d", m, bwb)
	}
	for _, x := range neukandidaten(t, s, true) {
		if x.Job.ID == b.ID {
			t.Fatal("beworbene Stelle ist Kandidat")
		}
	}
}

func TestBewertungNeuKandidatenAuswahlReihenfolgeLimit(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	t0 := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	zeit := func(h int) { s.jetzt = func() time.Time { return t0.Add(time.Duration(h) * time.Hour) } }

	zeit(3)
	spaet := bewertet(t, s, "Spaet", 60, fp("1"))
	zeit(1)
	frueh := bewertet(t, s, "Frueh", 60, fp("1"))
	zeit(2)
	mitte := bewertet(t, s, "Mitte", 60, fp("1"))
	dossier := bewertet(t, s, "Dossier", 60, fp("1"))
	if err := s.StatusSetzen(ctx, dossier.ID, model.StatusDossierBereit, ""); err != nil {
		t.Fatal(err)
	}
	// Nicht dabei: ohne Fingerabdruck (ohne Freigabe), Vorfilter aus, abgelaufen, ohne Text, ohne Match, Status «antwort».
	extern := bewertungStelle(t, s, "Extern", "Text", model.VorfilterOK)
	_ = s.MatchSetzen(ctx, extern.ID, 50, "a", "b")
	aus := bewertet(t, s, "Aus", 60, fp("1"))
	_ = s.VorfilterSetzen(ctx, aus.ID, model.VorfilterAus, "x")
	abgelaufen := bewertet(t, s, "Abgelaufen", 60, fp("1"))
	_ = s.AbgelaufenSetzen(ctx, abgelaufen.ID, true)
	ohneText := bewertet(t, s, "OhneText", 60, fp("1"))
	_, _ = s.db.ExecContext(ctx, `UPDATE job SET text = '  ' WHERE id = ?`, ohneText.ID)
	bewertungStelle(t, s, "OhneMatch", "Text", model.VorfilterOK)
	antwort := bewertet(t, s, "Antwort", 60, fp("1"))
	_ = s.StatusSetzen(ctx, antwort.ID, model.StatusAntwort, "")

	ids := func(k []NeuKandidat) (out []int64) {
		for _, x := range k {
			out = append(out, x.Job.ID)
		}
		return
	}
	k := neukandidaten(t, s, false)
	if got := ids(k); len(got) != 4 || got[0] != frueh.ID || got[3] != spaet.ID {
		t.Fatalf("Reihenfolge: %v (früh %d, mitte %d, dossier %d, spät %d)", got, frueh.ID, mitte.ID, dossier.ID, spaet.ID)
	}
	if k := neukandidaten(t, s, true); len(k) != 5 || k[3].Job.ID != extern.ID || k[3].Alt.Gesamt != "" {
		t.Fatalf("mit Freigabe: %v", ids(k))
	}
	got, err := s.BewertungNeuKandidaten(ctx, false, false, 2, alle)
	if err != nil || len(got) != 2 || got[0].Job.ID != frueh.ID {
		t.Fatalf("Limit: %v %v", ids(got), err)
	}
	// Das Limit zählt nur, was behalten wird.
	got, _ = s.BewertungNeuKandidaten(ctx, false, false, 1, func(k NeuKandidat) bool { return k.Job.ID == spaet.ID })
	if len(got) != 1 || got[0].Job.ID != spaet.ID {
		t.Fatalf("Filter vor Limit: %v", ids(got))
	}
}

func TestMatchSetzenLoeschtFingerabdruck(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j := bewertet(t, s, "Offen", 65, fp("1"))
	if err := s.MatchSetzen(ctx, j.ID, 50, "a", "b"); err != nil {
		t.Fatal(err)
	}
	var h, teile sql.NullString
	_ = s.db.QueryRowContext(ctx, `SELECT bewertung_hash, bewertung_teile FROM job WHERE id = ?`, j.ID).Scan(&h, &teile)
	if h.Valid || teile.Valid {
		t.Fatalf("Fingerabdruck blieb: %v %v", h, teile)
	}
}

// Die Neubewertung steht im Verlauf, ist aber kein Statuswechsel: Statistik und Bewerbungsdatum bleiben.
func TestNeubewertungZaehltNichtAlsStatuswechsel(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j := bewertet(t, s, "Offen", 65, fp("1"))
	ersetzen := func(n string) {
		k := neukandidaten(t, s, false)
		if ok, err := s.BewertungErsetzen(ctx, k[0], BewertungErgebnis{Match: 70, Passt: "p", Fingerabdruck: fp(n)}, "Prompt geändert"); err != nil || !ok {
			t.Fatalf("ersetzen: %v %v", ok, err)
		}
	}
	ersetzen("2")
	st, err := s.Statistik(ctx, ZeitraumAlle, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.Beworben != 0 || st.Antwort.Anzahl != 0 || st.Gefunden != 1 {
		t.Fatalf("Statistik zählt den Verlaufseintrag: %+v", st)
	}

	if err := s.StatusSetzen(ctx, j.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Verlauf(ctx, j.ID)
	st, _ = s.Statistik(ctx, ZeitraumAlle, time.Now())
	if st.Beworben != 1 || st.NachMatch[1].Von != 1 { // Match 70 bei der Bewerbung
		t.Fatalf("Statistik nach Bewerbung: %+v", st)
	}
	if n := len(v); n != 3 || v[1].Von != v[1].Nach || v[2].Nach != "beworben" {
		t.Fatalf("Verlauf: %+v", v)
	}
}
