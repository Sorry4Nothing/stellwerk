package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// neuerStore öffnet eine frische Datenbank für einen Test.
func neuerStore(t *testing.T) *Store {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return New(d)
}

func beispiel() model.NeueStelle {
	return model.NeueStelle{
		Titel: "ICT Supporter (m/w/d)", Firma: "Muster AG", Ort: "Musterstadt",
		PensumMin: 80, PensumMax: 100, Text: "Du hilfst Kolleginnen und Kollegen.",
		URL: "https://muster.example/jobs/1",
	}
}

func TestStelleSpeichernUndDedupe(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	q1, _ := s.QuelleAnlegen(ctx, "Muster-Portal", model.ArtPortal, "")
	q2, _ := s.QuelleAnlegen(ctx, "Muster-Firma", model.ArtFirma, "")

	a := beispiel()
	a.QuelleID = q1.ID
	j1, neu, err := s.StelleSpeichern(ctx, a)
	if err != nil || !neu {
		t.Fatalf("erste Stelle: neu=%v err=%v", neu, err)
	}

	// Dieselbe Stelle aus einer zweiten Quelle, anders geschrieben.
	b := beispiel()
	b.Titel = "ICT-Supporter 80-100%"
	b.URL = "https://portal.example/job/99"
	b.QuelleID = q2.ID
	j2, neu, err := s.StelleSpeichern(ctx, b)
	if err != nil || neu {
		t.Fatalf("zweite Quelle: neu=%v err=%v", neu, err)
	}
	if j1.ID != j2.ID || len(j2.Fundorte) != 2 {
		t.Fatalf("erwartet 1 Stelle mit 2 Fundorten, bekam id %d/%d mit %d Fundorten", j1.ID, j2.ID, len(j2.Fundorte))
	}
	if j2.Match != nil {
		t.Fatal("ohne Bewertung muss Match nil sein")
	}
	if j2.Status != model.StatusGefunden {
		t.Fatalf("Startstatus %q", j2.Status)
	}
}

func TestStatusUndVerlauf(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j, _, _ := s.StelleSpeichern(ctx, beispiel())

	if err := s.StatusSetzen(ctx, j.ID, model.StatusBeworben, "über das Portal"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Job(ctx, j.ID)
	if got.Status != model.StatusBeworben || got.BeworbenAm == nil {
		t.Fatalf("Status/Datum nicht gesetzt: %+v", got)
	}
	v, _ := s.Verlauf(ctx, j.ID)
	if len(v) != 2 || v[1].Von != "gefunden" || v[1].Nach != "beworben" || v[1].Notiz != "über das Portal" {
		t.Fatalf("Verlauf falsch: %+v", v)
	}
	// Gleicher Status schreibt nichts Neues.
	_ = s.StatusSetzen(ctx, j.ID, model.StatusBeworben, "")
	if v, _ := s.Verlauf(ctx, j.ID); len(v) != 2 {
		t.Fatalf("doppelter Verlaufseintrag: %d", len(v))
	}
	if err := s.StatusSetzen(ctx, j.ID, "quatsch", ""); err == nil {
		t.Fatal("ungültiger Status müsste scheitern")
	}
	if err := s.StatusSetzen(ctx, 9999, model.StatusAbsage, ""); !errors.Is(err, ErrNichtGefunden) {
		t.Fatalf("erwartet ErrNichtGefunden, bekam %v", err)
	}
}

func TestMatchVorfilterUndFilter(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	a, _, _ := s.StelleSpeichern(ctx, beispiel())
	b := beispiel()
	b.Titel, b.Firma = "Chauffeur", "Transport GmbH"
	b.URL = "https://transport.example/1"
	c, _, _ := s.StelleSpeichern(ctx, b)

	if err := s.MatchSetzen(ctx, a.ID, 91, "EFZ, Support", "wenig Praxis"); err != nil {
		t.Fatal(err)
	}
	if err := s.MatchSetzen(ctx, a.ID, 101, "", ""); err == nil {
		t.Fatal("Match über 100 müsste scheitern")
	}
	if err := s.VorfilterSetzen(ctx, c.ID, model.VorfilterAus, "Titel enthält «Chauffeur»"); err != nil {
		t.Fatal(err)
	}

	min := 50
	liste, err := s.Jobs(ctx, JobFilter{MinMatch: &min})
	if err != nil || len(liste) != 1 || liste[0].ID != a.ID {
		t.Fatalf("MinMatch: %v %+v", err, liste)
	}
	liste, _ = s.Jobs(ctx, JobFilter{Vorfilter: model.VorfilterAus})
	if len(liste) != 1 || liste[0].ID != c.ID || liste[0].VorfilterGrund == "" {
		t.Fatalf("Vorfilter aus: %+v", liste)
	}
	liste, _ = s.Jobs(ctx, JobFilter{Suche: "100%"}) // Sonderzeichen dürfen kein Muster sein
	if len(liste) != 0 {
		t.Fatalf("«100%%» darf nichts treffen: %+v", liste)
	}
	liste, _ = s.Jobs(ctx, JobFilter{Suche: "transport", Sortierung: "match"})
	if len(liste) != 1 {
		t.Fatalf("Suche nach Firma: %+v", liste)
	}
}

func TestJobAendern(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j, _, _ := s.StelleSpeichern(ctx, beispiel())
	n := "Gespräch gut"
	tag := time.Date(2026, 12, 28, 14, 0, 0, 0, time.UTC)
	if err := s.JobAendern(ctx, j.ID, JobAenderung{Notizen: &n, GespraechAm: &tag}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Job(ctx, j.ID)
	if got.Notizen != n || got.GespraechAm == nil || !got.GespraechAm.Equal(tag) {
		t.Fatalf("Änderung fehlt: %+v", got)
	}
}

func TestQuellenUndLaeufe(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	q, err := s.QuelleAnlegen(ctx, "Muster AG", model.ArtFirma, "https://muster.example/jobs")
	if err != nil || !q.Aktiv || q.Zustand != model.ZustandOK {
		t.Fatalf("Quelle: %v %+v", err, q)
	}
	again, _ := s.QuelleAnlegen(ctx, "Muster AG", model.ArtFirma, "")
	if again.ID != q.ID {
		t.Fatal("gleicher Name darf keine zweite Quelle geben")
	}
	l, _ := s.LaufStarten(ctx, q.ID)
	if err := s.LaufBeenden(ctx, l.ID, 4, 2, ""); err != nil {
		t.Fatal(err)
	}
	q, _ = s.Quelle(ctx, q.ID)
	if q.LetzterLauf == nil || q.LetzteAnzahl != 4 {
		t.Fatalf("Quelle nicht nachgeführt: %+v", q)
	}
	if err := s.QuelleZustandSetzen(ctx, q.ID, model.ZustandAngehalten, "HTTP 429"); err != nil {
		t.Fatal(err)
	}
	q, _ = s.Quelle(ctx, q.ID)
	if q.Zustand != model.ZustandAngehalten || q.ZustandGrund != "HTTP 429" {
		t.Fatalf("Zustand: %+v", q)
	}
	ls, _ := s.Laeufe(ctx, q.ID, 10)
	if len(ls) != 1 || ls[0].Neu != 2 || ls[0].Ende == nil {
		t.Fatalf("Läufe: %+v", ls)
	}
}

func TestDossierVersionen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	j, _, _ := s.StelleSpeichern(ctx, beispiel())
	d1, err := s.DossierAnlegen(ctx, j.ID, `{"v":1}`)
	if err != nil || d1.Version != 1 {
		t.Fatalf("erste Version: %v %+v", err, d1)
	}
	d2, _ := s.DossierAnlegen(ctx, j.ID, `{"v":2}`)
	if d2.Version != 2 {
		t.Fatalf("zweite Version %d", d2.Version)
	}
	_ = s.DossierDateien(ctx, d1.ID, "a.docx", "a.pdf")
	alle, _ := s.Dossiers(ctx, j.ID)
	if len(alle) != 2 || alle[0].Version != 2 {
		t.Fatalf("Reihenfolge: %+v", alle)
	}
	got, _ := s.Dossier(ctx, j.ID, 1)
	if got.DocxPfad != "a.docx" {
		t.Fatalf("Datei nicht eingetragen: %+v", got)
	}
	if _, err := s.DossierAnlegen(ctx, 9999, "{}"); !errors.Is(err, ErrNichtGefunden) {
		t.Fatalf("unbekannte Stelle: %v", err)
	}
}

func TestAbgelaufenMarkieren(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	t0 := time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)
	s.jetzt = func() time.Time { return t0 }
	q, _ := s.QuelleAnlegen(ctx, "Muster AG", model.ArtFirma, "https://muster.example/jobs")

	alt := beispiel()
	alt.QuelleID = q.ID
	jAlt, _, _ := s.StelleSpeichern(ctx, alt)
	bleibt := beispiel()
	bleibt.Titel, bleibt.URL, bleibt.QuelleID = "Entwickler", "https://muster.example/jobs/2", q.ID
	jBleibt, _, _ := s.StelleSpeichern(ctx, bleibt)
	handeingabe := beispiel()
	handeingabe.Titel, handeingabe.URL, handeingabe.QuelleID = "Von Hand", "https://irgendwo.example/3", 0
	jHand, _, _ := s.StelleSpeichern(ctx, handeingabe)

	// Zweiter Lauf eine Stunde später sieht nur «Entwickler» wieder.
	t1 := t0.Add(time.Hour)
	s.jetzt = func() time.Time { return t1 }
	_, _, _ = s.StelleSpeichern(ctx, bleibt)

	n, err := s.AbgelaufenMarkieren(ctx, q.ID, t1)
	if err != nil || n != 1 {
		t.Fatalf("erwartet 1 abgelaufene Stelle, bekam %d (%v)", n, err)
	}
	for id, erwartet := range map[int64]bool{jAlt.ID: true, jBleibt.ID: false, jHand.ID: false} {
		j, _ := s.Job(ctx, id)
		if j.Abgelaufen != erwartet {
			t.Errorf("Stelle %d: abgelaufen=%v, erwartet %v", id, j.Abgelaufen, erwartet)
		}
	}
	// Taucht die Stelle wieder auf, ist sie wieder offen.
	_, _, _ = s.StelleSpeichern(ctx, alt)
	if j, _ := s.Job(ctx, jAlt.ID); j.Abgelaufen {
		t.Error("wieder gefundene Stelle muss offen sein")
	}
}

func TestJobsMitDossierFilter(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	a, _, _ := s.StelleSpeichern(ctx, beispiel())
	b := beispiel()
	b.Titel, b.URL = "Applikationsbetreuer", "https://muster.example/jobs/2"
	_, _, _ = s.StelleSpeichern(ctx, b)
	if _, err := s.DossierAnlegen(ctx, a.ID, `{"v":1}`); err != nil {
		t.Fatal(err)
	}
	liste, err := s.Jobs(ctx, JobFilter{Status: []model.Status{model.StatusGefunden}, MitDossier: true})
	if err != nil || len(liste) != 1 || liste[0].ID != a.ID {
		t.Fatalf("nur die Stelle mit Dossier-Text: %v %+v", err, liste)
	}
}

func TestGefundeneStellen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	var ids []int64
	for _, titel := range []string{"A", "B", "C"} {
		n := beispiel()
		n.Titel, n.URL = titel, "https://muster.example/jobs/"+titel
		j, _, _ := s.StelleSpeichern(ctx, n)
		ids = append(ids, j.ID)
	}
	if err := s.StatusSetzen(ctx, ids[1], model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	_ = s.AbgelaufenSetzen(ctx, ids[2], true)
	got, err := s.GefundeneStellen(ctx)
	if err != nil || len(got) != 2 || got[0].ID != ids[0] || got[1].ID != ids[2] {
		t.Fatalf("erwartet A und C (auch abgelaufen), bekam %+v (%v)", got, err)
	}
}
