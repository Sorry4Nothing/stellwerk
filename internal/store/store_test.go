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
	if err := s.VorfilterSetzen(ctx, a.ID, model.VorfilterVorbehalt, "IT, aber kein Stichwort"); err != nil {
		t.Fatal(err)
	}
	liste, _ = s.Jobs(ctx, JobFilter{Vorfilter: model.VorfilterVorbehalt})
	if len(liste) != 1 || liste[0].ID != a.ID || liste[0].VorfilterGrund == "" {
		t.Fatalf("Vorfilter vorbehalt: %+v", liste)
	}
	if err := s.VorfilterSetzen(ctx, a.ID, "vielleicht", ""); err == nil {
		t.Fatal("unbekanntes Ergebnis müsste scheitern")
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

func TestTextRangNeueStelleUndErsetzen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	mail, _ := s.QuelleAnlegen(ctx, "Job-Mail", model.ArtMail, "")
	firma, _ := s.QuelleAnlegen(ctx, "Muster-Firma", model.ArtFirma, "")

	n := beispiel()
	n.QuelleID, n.Text, n.TextRang = mail.ID, "Text aus der Mail.", model.TextRangPortal
	j, neu, err := s.StelleSpeichern(ctx, n)
	if err != nil || !neu || j.TextRang != model.TextRangPortal {
		t.Fatalf("neue Stelle: neu=%v rang=%d err=%v", neu, j.TextRang, err)
	}

	// Die Firmenseite hat denselben Text im Original: er ersetzt den Mail-Text (Rang 2 -> 3).
	f := beispiel()
	f.QuelleID, f.URL, f.Text, f.TextRang = firma.ID, "https://muster.example/karriere/1", "Originaltext der Firmenseite.", model.TextRangFirmenseite
	j, neu, err = s.StelleSpeichern(ctx, f)
	if err != nil || neu || j.Text != f.Text || j.TextRang != model.TextRangFirmenseite || len(j.Fundorte) != 2 {
		t.Fatalf("Firmentext: neu=%v text=%q rang=%d fundorte=%d err=%v", neu, j.Text, j.TextRang, len(j.Fundorte), err)
	}

	// Ein tieferer Rang ersetzt nie, auch nicht, wenn er länger ist.
	m := beispiel()
	m.QuelleID, m.Text, m.TextRang = mail.ID, "Ein viel längerer Text aus der Mail, der trotzdem nichts ersetzt.", model.TextRangPortal
	if j, _, _ = s.StelleSpeichern(ctx, m); j.Text != f.Text || j.TextRang != model.TextRangFirmenseite {
		t.Fatalf("tieferer Rang hat ersetzt: %q (%d)", j.Text, j.TextRang)
	}
	// Leerer Text ersetzt nie.
	m.Text = ""
	if j, _, _ = s.StelleSpeichern(ctx, m); j.Text != f.Text {
		t.Fatalf("leerer Text hat ersetzt: %q", j.Text)
	}
	// Gleicher Rang: der neuere gilt, ausser er ist klar unvollständig.
	g := beispiel()
	g.URL, g.Text, g.TextRang = "https://muster.example/karriere/1b", "Neuere Fassung der Firmenseite.", model.TextRangFirmenseite
	if j, _, _ = s.StelleSpeichern(ctx, g); j.Text != g.Text {
		t.Fatalf("neuerer Text gleichen Rangs gilt nicht: %q", j.Text)
	}
	g.Text = "Neuere Fassung der Firmenseite, aber abgeschnitten …"
	if j, _, _ = s.StelleSpeichern(ctx, g); j.Text != "Neuere Fassung der Firmenseite." {
		t.Fatalf("unvollständiger Text hat ersetzt: %q", j.Text)
	}
	g.Text = "Kurz."
	if j, _, _ = s.StelleSpeichern(ctx, g); j.Text != "Neuere Fassung der Firmenseite." {
		t.Fatalf("viel kürzerer Text hat ersetzt: %q", j.Text)
	}
}

func TestTextRangOhneAngabeIstTiefster(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	n := beispiel() // TextRang 0: Zusammenfassung oder von aussen
	j, _, err := s.StelleSpeichern(ctx, n)
	if err != nil || j.TextRang != model.TextRangZusammenfassung {
		t.Fatalf("Rang %d, err %v", j.TextRang, err)
	}
	// Eine Stelle ohne Text bekommt Rang 1, auch wenn die Quelle einen höheren angibt;
	// der erste Text setzt dann seinen Rang.
	o := model.NeueStelle{Titel: "Ohne Text", Firma: "Muster AG", Ort: "Musterstadt", TextRang: model.TextRangFirmenseite}
	j, _, _ = s.StelleSpeichern(ctx, o)
	if j.TextRang != model.TextRangZusammenfassung {
		t.Fatalf("ohne Text: Rang %d", j.TextRang)
	}
	o.Text, o.TextRang = "Jetzt mit Text.", model.TextRangPortal
	if j, _, _ = s.StelleSpeichern(ctx, o); j.Text != o.Text || j.TextRang != model.TextRangPortal {
		t.Fatalf("erster Text: %q Rang %d", j.Text, j.TextRang)
	}
}

func TestJobAendernTextFolgtDerRangfolge(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	firma, _ := s.QuelleAnlegen(ctx, "Muster-Firma", model.ArtFirma, "")
	n := beispiel()
	n.QuelleID, n.TextRang = firma.ID, model.TextRangFirmenseite
	j, _, _ := s.StelleSpeichern(ctx, n)

	fremd := "Zusammenfassung von aussen, die den Originaltext nicht ersetzen darf."
	if err := s.JobAendern(ctx, j.ID, JobAenderung{Text: &fremd}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Job(ctx, j.ID); got.Text != n.Text || got.TextRang != model.TextRangFirmenseite {
		t.Fatalf("Text von aussen hat den Originaltext ersetzt: %q (%d)", got.Text, got.TextRang)
	}

	// Ohne Text (Rang 1) nimmt die Stelle den Text von aussen und behält Rang 1.
	o := model.NeueStelle{Titel: "Ohne Text", Firma: "Muster AG", Ort: "Musterstadt"}
	j2, _, _ := s.StelleSpeichern(ctx, o)
	notiz := "Neue Notiz"
	if err := s.JobAendern(ctx, j2.ID, JobAenderung{Text: &fremd, Notizen: &notiz}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Job(ctx, j2.ID); got.Text != fremd || got.TextRang != model.TextRangZusammenfassung || got.Notizen != notiz {
		t.Fatalf("Text von aussen: %+v", got)
	}
	if err := s.JobAendern(ctx, 9999, JobAenderung{Text: &fremd}); !errors.Is(err, ErrNichtGefunden) {
		t.Fatalf("unbekannte Stelle: %v", err)
	}
}

// Bei gleichem Match steht «vorbehalt» hinter «ok»; ein höherer Match geht vor.
func TestSortierungMatchVorbehaltHinterOk(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	titel := []string{"Vorbehalt 80", "Ok 80", "Vorbehalt 90"}
	ergebnis := []string{model.VorfilterVorbehalt, model.VorfilterOK, model.VorfilterVorbehalt}
	match := []int{80, 80, 90}
	for i, ti := range titel {
		n := beispiel()
		n.Titel, n.URL = ti, "https://muster.example/"+ti
		j, _, err := s.StelleSpeichern(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.VorfilterSetzen(ctx, j.ID, ergebnis[i], ""); err != nil {
			t.Fatal(err)
		}
		if err := s.MatchSetzen(ctx, j.ID, match[i], "", ""); err != nil {
			t.Fatal(err)
		}
	}
	liste, err := s.Jobs(ctx, JobFilter{Sortierung: "match"})
	if err != nil || len(liste) != 3 {
		t.Fatalf("%v %+v", err, liste)
	}
	if liste[0].Titel != "Vorbehalt 90" || liste[1].Titel != "Ok 80" || liste[2].Titel != "Vorbehalt 80" {
		t.Fatalf("Reihenfolge: %s, %s, %s", liste[0].Titel, liste[1].Titel, liste[2].Titel)
	}
}
