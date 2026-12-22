package store

import (
	"context"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func zeit(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func text(s string) *string { return &s }

func zahl(n int) *int { return &n }

// jetzt: Montag, 22.3.2027, 10:00 Schweizer Zeit (noch Winterzeit).
var jetzt = *zeit("2027-03-22T09:00:00Z")

// zeile baut eine Bewerbung, beworben vor tage Tagen.
func zeile(id int64, tage int, status model.Status) BewerbungsZeile {
	t := jetzt.AddDate(0, 0, -tage)
	return BewerbungsZeile{JobID: id, Firma: "Muster AG", Status: status, BeworbenAm: &t, QuelleArt: text(model.ArtPortal), QuelleName: "Muster-Portal"}
}

func TestStatistikKeineDaten(t *testing.T) {
	for _, z := range []string{Zeitraum30, Zeitraum90, ZeitraumAlle} {
		st := StatistikBerechnen(nil, jetzt, z, zuerich)
		if st.Beworben != 0 || !st.WenigDaten {
			t.Errorf("%s: beworben=%d wenig=%v", z, st.Beworben, st.WenigDaten)
		}
		if st.Antwort.Prozent != nil || st.Gespraech.Prozent != nil || st.Zusage.Prozent != nil {
			t.Errorf("%s: ohne Bewerbung darf es keinen Prozentwert geben", z)
		}
		if st.Antwortdauer.MedianTage != nil {
			t.Errorf("%s: Median ohne Antwort muss nil sein", z)
		}
		if len(st.NachMatch) != 4 || len(st.Stand) != 6 {
			t.Errorf("%s: Gruppen fehlen: %d Bänder, %d Stände", z, len(st.NachMatch), len(st.Stand))
		}
		if st.ProWoche == nil || st.ProMonat == nil || st.Gespraeche == nil || st.NachQuelle == nil {
			t.Errorf("%s: Listen müssen [] sein, nicht null", z)
		}
		if st.Monat.Ziel != MonatsZiel {
			t.Errorf("Ziel = %d", st.Monat.Ziel)
		}
	}
}

func TestStatistikGenauZehnIstGenug(t *testing.T) {
	var zs []BewerbungsZeile
	for i := 1; i <= 9; i++ {
		zs = append(zs, zeile(int64(i), i, model.StatusBeworben))
	}
	if st := StatistikBerechnen(zs, jetzt, ZeitraumAlle, zuerich); !st.WenigDaten || st.Beworben != 9 {
		t.Fatalf("9 Bewerbungen: wenig=%v beworben=%d", st.WenigDaten, st.Beworben)
	}
	zs = append(zs, zeile(10, 10, model.StatusBeworben))
	if st := StatistikBerechnen(zs, jetzt, ZeitraumAlle, zuerich); st.WenigDaten || st.Beworben != 10 {
		t.Fatalf("10 Bewerbungen: wenig=%v beworben=%d", st.WenigDaten, st.Beworben)
	}
}

func TestStatistikQuotenUndRundung(t *testing.T) {
	// 8 Bewerbungen: 1 Antwort (Absage), 1 Gespräch (Verlauf), 1 Zusage. Eine Zusage setzt Gespräch und Antwort voraus.
	zs := []BewerbungsZeile{
		zeile(1, 20, model.StatusBeworben),
		zeile(2, 20, model.StatusBeworben),
		zeile(3, 20, model.StatusBeworben),
		zeile(4, 20, model.StatusBeworben),
		zeile(5, 20, model.StatusBeworben),
		zeile(6, 20, model.StatusAbsage),
		zeile(7, 20, model.StatusGespraech),
		zeile(8, 20, model.StatusZusage),
	}
	st := StatistikBerechnen(zs, jetzt, ZeitraumAlle, zuerich)
	if st.Antwort.Anzahl != 3 || st.Antwort.Von != 8 || *st.Antwort.Prozent != 38 { // 37,5 rundet auf 38
		t.Errorf("Antwort = %+v", st.Antwort)
	}
	if st.Gespraech.Anzahl != 2 || *st.Gespraech.Prozent != 25 {
		t.Errorf("Gespräch = %+v", st.Gespraech)
	}
	if st.Zusage.Anzahl != 1 || *st.Zusage.Prozent != 13 { // 12,5 rundet auf 13
		t.Errorf("Zusage = %+v", st.Zusage)
	}
	stand := map[string]int{}
	for _, s := range st.Stand {
		stand[s.Schluessel] = s.Anzahl
	}
	if stand["wartet"] != 5 || stand["absage"] != 1 || stand["gespraech"] != 1 || stand["zusage"] != 1 {
		t.Errorf("Stand = %v", stand)
	}
}

func TestStatistikAbsageNachGespraechZaehltAlsGespraech(t *testing.T) {
	z := zeile(1, 20, model.StatusAbsage)
	z.VerlaufGespraech = zeit("2027-03-10T09:00:00Z")
	z.VerlaufAbsage = zeit("2027-03-15T09:00:00Z")
	st := StatistikBerechnen([]BewerbungsZeile{z}, jetzt, ZeitraumAlle, zuerich)
	if st.Gespraech.Anzahl != 1 || st.Antwort.Anzahl != 1 || st.Zusage.Anzahl != 0 {
		t.Fatalf("Gespräch %+v, Antwort %+v, Zusage %+v", st.Gespraech, st.Antwort, st.Zusage)
	}
	if len(st.Gespraeche) != 1 || st.Gespraeche[0].Datum == nil || *st.Gespraeche[0].Datum != "2027-03-10" {
		t.Fatalf("Gespräche = %+v", st.Gespraeche)
	}
}

func TestStatistikMedianUngeradeUndGeradeAnzahl(t *testing.T) {
	mk := func(tage ...int) []BewerbungsZeile {
		var zs []BewerbungsZeile
		for i, d := range tage {
			z := zeile(int64(i+1), 60, model.StatusAntwort)
			z.VerlaufAntwort = zeit(z.BeworbenAm.AddDate(0, 0, d).Format(time.RFC3339))
			zs = append(zs, z)
		}
		return zs
	}
	// ungerade: Mitte der sortierten Liste
	d := StatistikBerechnen(mk(9, 2, 4), jetzt, ZeitraumAlle, zuerich).Antwortdauer
	if d.Anzahl != 3 || *d.MedianTage != 4 || *d.MinTage != 2 || *d.MaxTage != 9 {
		t.Errorf("ungerade: %+v", d)
	}
	// gerade: Mittelwert der beiden mittleren
	d = StatistikBerechnen(mk(16, 2, 9, 4), jetzt, ZeitraumAlle, zuerich).Antwortdauer
	if *d.MedianTage != 6.5 || *d.MinTage != 2 || *d.MaxTage != 16 {
		t.Errorf("gerade: %+v", d)
	}
	// eine einzige Antwort
	d = StatistikBerechnen(mk(4), jetzt, ZeitraumAlle, zuerich).Antwortdauer
	if *d.MedianTage != 4 {
		t.Errorf("eine: %+v", d)
	}
}

func TestStatistikAntwortdauerZaehltKalendertage(t *testing.T) {
	// Samstag 23:30 Winterzeit bis Montag 00:30 Sommerzeit: nur 24 Stunden, aber zwei Kalendertage.
	z := zeile(1, 0, model.StatusAntwort)
	z.BeworbenAm = zeit("2027-03-27T22:30:00Z")
	z.VerlaufAntwort = zeit("2027-03-28T22:30:00Z")
	st := StatistikBerechnen([]BewerbungsZeile{z}, *zeit("2027-04-05T10:00:00Z"), ZeitraumAlle, zuerich)
	if got := *st.Antwortdauer.MedianTage; got != 2 {
		t.Fatalf("Median = %v, erwartet 2 Kalendertage", got)
	}
	if got := tageZwischen(*zeit("2027-10-30T21:30:00Z"), *zeit("2027-10-31T23:30:00Z"), zuerich); got != 2 { // Ende der Sommerzeit: 26 Stunden, 2 Kalendertage
		t.Fatalf("Herbst: %d", got)
	}
}

func TestStatistikAntwortVorBewerbungWirdIgnoriert(t *testing.T) {
	z := zeile(1, 10, model.StatusAntwort)
	z.AntwortAm = zeit(z.BeworbenAm.AddDate(0, 0, -3).Format(time.RFC3339)) // Tippfehler im Datum
	st := StatistikBerechnen([]BewerbungsZeile{z}, jetzt, ZeitraumAlle, zuerich)
	if st.Antwortdauer.Anzahl != 0 || st.Antwort.Anzahl != 1 {
		t.Fatalf("Dauer %+v, Antwort %+v", st.Antwortdauer, st.Antwort)
	}
}

func TestStatistikOhneMatchIstNichtBewertet(t *testing.T) {
	a := zeile(1, 5, model.StatusGespraech)
	a.Match = zahl(85)
	b := zeile(2, 5, model.StatusBeworben) // Match nil
	c := zeile(3, 5, model.StatusBeworben)
	c.Match = zahl(0) // 0 ist ein echter Wert: Band «Unter 70», nicht «nicht bewertet»
	d := zeile(4, 5, model.StatusGespraech)
	d.Match = zahl(70)
	e := zeile(5, 5, model.StatusBeworben)
	e.Match = zahl(79)
	st := StatistikBerechnen([]BewerbungsZeile{a, b, c, d, e}, jetzt, ZeitraumAlle, zuerich)
	want := []struct {
		name        string
		anzahl, von int
	}{{"80 und mehr", 1, 1}, {"70 bis 79", 1, 2}, {"Unter 70", 0, 1}, {"Noch nicht bewertet", 0, 1}}
	for i, w := range want {
		g := st.NachMatch[i]
		if g.Name != w.name || g.Anzahl != w.anzahl || g.Von != w.von {
			t.Errorf("Band %d = %+v, erwartet %+v", i, g, w)
		}
	}
	if st.NachMatch[3].Prozent == nil || *st.NachMatch[3].Prozent != 0 {
		t.Errorf("0 von 1 ist 0 %%, nicht «keine»: %+v", st.NachMatch[3])
	}
}

func TestStatistikBandOhneBewerbungenHatKeinenProzentwert(t *testing.T) {
	st := StatistikBerechnen([]BewerbungsZeile{zeile(1, 3, model.StatusBeworben)}, jetzt, ZeitraumAlle, zuerich)
	if st.NachMatch[0].Von != 0 || st.NachMatch[0].Prozent != nil {
		t.Fatalf("leeres Band: %+v", st.NachMatch[0])
	}
}

func TestStatistikNachQuelle(t *testing.T) {
	mk := func(id int64, art *string, name string, st model.Status) BewerbungsZeile {
		z := zeile(id, 5, st)
		z.QuelleArt, z.QuelleName = art, name
		return z
	}
	zs := []BewerbungsZeile{
		mk(1, text(model.ArtPortal), "jobs.ch", model.StatusGespraech),
		mk(2, text(model.ArtPortal), "jobs.ch", model.StatusBeworben),
		mk(3, text(model.ArtFirma), "Muster AG", model.StatusBeworben),
		mk(4, text(model.ArtFirma), "Beispiel GmbH", model.StatusZusage),
		mk(5, text(model.ArtMail), "Job-Mail", model.StatusBeworben),
		mk(6, text(""), "", model.StatusBeworben),
		mk(7, nil, "", model.StatusBeworben),
	}
	st := StatistikBerechnen(zs, jetzt, ZeitraumAlle, zuerich)
	var namen []string
	for _, g := range st.NachQuelle {
		namen = append(namen, g.Name)
	}
	// Firmenseiten zählen als eine Gruppe; gleich grosse Gruppen alphabetisch.
	want := []string{"Firmen in deiner Nähe", "jobs.ch", "Job-Mails", "Quelle nicht festgehalten", "Von Hand eingetragen"}
	if len(namen) != len(want) {
		t.Fatalf("Quellen = %v", namen)
	}
	for i := range want {
		if namen[i] != want[i] {
			t.Fatalf("Quellen = %v, erwartet %v", namen, want)
		}
	}
	if g := st.NachQuelle[0]; g.Von != 2 || g.Anzahl != 1 || *g.Prozent != 50 {
		t.Errorf("Firmen = %+v", g)
	}
}

func TestStatistikZeitraumFiltert(t *testing.T) {
	zs := []BewerbungsZeile{
		zeile(1, 5, model.StatusBeworben),
		zeile(2, 29, model.StatusBeworben),
		zeile(3, 31, model.StatusBeworben),
		zeile(4, 89, model.StatusBeworben),
		zeile(5, 120, model.StatusBeworben),
	}
	for z, want := range map[string]int{Zeitraum30: 2, Zeitraum90: 4, ZeitraumAlle: 5} {
		if got := StatistikBerechnen(zs, jetzt, z, zuerich).Beworben; got != want {
			t.Errorf("%s: %d, erwartet %d", z, got, want)
		}
	}
	// Das Monatsziel zählt den laufenden Monat, egal welcher Zeitraum gewählt ist.
	if got := StatistikBerechnen(zs, jetzt, Zeitraum30, zuerich).Monat; got.Anzahl != 1 || got.Monat != "2027-03" {
		t.Errorf("Monat = %+v", got)
	}
}

func TestStatistikZeitraumMonat(t *testing.T) {
	// jetzt ist Montag, 22.3.2027: der Monat beginnt am 1.3., seine Wochen ab Montag 1.3.
	zs := []BewerbungsZeile{
		zeile(1, 5, model.StatusBeworben),  // 17.3.
		zeile(2, 21, model.StatusBeworben), // 1.3.
		zeile(3, 22, model.StatusBeworben), // 28.2., schon Februar
	}
	if !ZeitraumGueltig(ZeitraumMonat) || ZeitraumGueltig("7") {
		t.Fatal("Gültigkeit der Zeiträume")
	}
	st := StatistikBerechnen(zs, jetzt, ZeitraumMonat, zuerich)
	if st.Beworben != 2 {
		t.Errorf("Beworben = %d, erwartet 2", st.Beworben)
	}
	if got := len(st.ProWoche); got != 4 {
		t.Errorf("Wochen = %d, erwartet 4 (1., 8., 15., 22.3.)", got)
	}
}

func TestStatistikWochenUndMonate(t *testing.T) {
	// jetzt ist Montag, 22.3.2027. Sonntag 21.3. gehört noch zur Woche ab 15.3.,
	// Samstag 27.3. 23:30 Winterzeit (der Tag vor der Zeitumstellung) in die Woche ab 22.3.
	mk := func(id int64, t string) BewerbungsZeile {
		z := zeile(id, 0, model.StatusBeworben)
		z.BeworbenAm = zeit(t)
		return z
	}
	zs := []BewerbungsZeile{
		mk(1, "2027-03-21T22:00:00Z"), // Sonntag 21.3., 23:00 -> Woche ab 15.3.
		mk(2, "2027-03-21T23:30:00Z"), // Montag 22.3., 00:30 -> Woche ab 22.3.
		mk(3, "2027-03-22T08:00:00Z"),
		mk(4, "2027-02-10T08:00:00Z"),
	}
	st := StatistikBerechnen(zs, jetzt, ZeitraumAlle, zuerich)
	if len(st.ProWoche) != 14 || st.ProWoche[13].Start != "2027-03-22" || st.ProWoche[0].Start != "2026-12-21" {
		t.Fatalf("Wochen: %d, erste %s, letzte %s", len(st.ProWoche), st.ProWoche[0].Start, st.ProWoche[len(st.ProWoche)-1].Start)
	}
	if st.ProWoche[13].Anzahl != 2 || st.ProWoche[12].Anzahl != 1 {
		t.Errorf("Wochen: %+v", st.ProWoche[11:])
	}
	if got := len(StatistikBerechnen(zs, jetzt, Zeitraum30, zuerich).ProWoche); got != 6 {
		t.Errorf("30 Tage: %d Wochen", got)
	}
	// Monate: Februar bis März, leere Monate zwischen den Bewerbungen mit 0.
	if len(st.ProMonat) != 2 || st.ProMonat[0] != (Zaehler{"2027-02-01", 1}) || st.ProMonat[1] != (Zaehler{"2027-03-01", 3}) {
		t.Errorf("Monate: %+v", st.ProMonat)
	}
	if st.Monat.Anzahl != 3 {
		t.Errorf("Monatsziel zählt %d", st.Monat.Anzahl)
	}
}

func TestStatistikWochenUeberSommerzeit(t *testing.T) {
	// Wochen im Frühling laufen an der Zeitumstellung (28.3.) nicht auseinander.
	j := *zeit("2027-04-12T10:00:00Z")
	st := StatistikBerechnen([]BewerbungsZeile{zeile(1, 0, model.StatusBeworben)}, j, Zeitraum30, zuerich)
	var starts []string
	for _, w := range st.ProWoche {
		starts = append(starts, w.Start)
	}
	want := []string{"2027-03-08", "2027-03-15", "2027-03-22", "2027-03-29", "2027-04-05", "2027-04-12"}
	for i := range want {
		if starts[i] != want[i] {
			t.Fatalf("Wochen = %v", starts)
		}
	}
}

func TestStatistikOhneJedesDatumWirdNichtGezaehlt(t *testing.T) {
	z := BewerbungsZeile{JobID: 1, Status: model.StatusBeworben}
	if st := StatistikBerechnen([]BewerbungsZeile{z}, jetzt, ZeitraumAlle, zuerich); st.Beworben != 0 {
		t.Fatalf("beworben = %d", st.Beworben)
	}
	// Nur der Verlauf kennt das Datum: das reicht.
	z.VerlaufBeworben = zeit("2027-03-01T09:00:00Z")
	if st := StatistikBerechnen([]BewerbungsZeile{z}, jetzt, ZeitraumAlle, zuerich); st.Beworben != 1 {
		t.Fatalf("beworben = %d", st.Beworben)
	}
}

func TestZeitraumTage(t *testing.T) {
	for z, want := range map[string]int{"30": 30, "90": 90, "alle": 0} {
		if got, ok := ZeitraumTage(z); !ok || got != want {
			t.Errorf("%q: %d %v", z, got, ok)
		}
	}
	for _, z := range []string{"", "7", "ALLE", "30 ", "-1", "30; DROP TABLE job"} {
		if _, ok := ZeitraumTage(z); ok {
			t.Errorf("%q darf nicht gelten", z)
		}
	}
}

// --- mit Datenbank ---

func TestBewerbungHaeltMatchUndQuelleFest(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	q, _ := s.QuelleAnlegen(ctx, "Muster-Portal", model.ArtPortal, "")
	n := beispiel()
	n.QuelleID = q.ID
	job, _, err := s.StelleSpeichern(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MatchSetzen(ctx, job.ID, 82, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.StatusSetzen(ctx, job.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	// Später ändert der Match: die Statistik soll den Wert von damals behalten.
	if err := s.MatchSetzen(ctx, job.ID, 40, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.StatusSetzen(ctx, job.ID, model.StatusAntwort, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.StatusSetzen(ctx, job.ID, model.StatusBeworben, "zurück"); err != nil { // darf nicht neu festhalten
		t.Fatal(err)
	}
	st, err := s.Statistik(ctx, ZeitraumAlle, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.Beworben != 1 || st.NachMatch[0].Von != 1 || st.NachMatch[2].Von != 0 {
		t.Fatalf("Match von damals fehlt: %+v", st.NachMatch)
	}
	if len(st.NachQuelle) != 1 || st.NachQuelle[0].Name != "Muster-Portal" {
		t.Fatalf("Quelle = %+v", st.NachQuelle)
	}
	if st.Gefunden != 1 || st.Antwort.Anzahl != 1 { // der Verlauf behält die Antwort auch nach dem Zurücksetzen
		t.Fatalf("gefunden=%d antwort=%+v", st.Gefunden, st.Antwort)
	}
}

func TestBewerbungOhneMatchUndOhneQuelle(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	n := beispiel()
	n.URL = "" // von Hand eingetragen
	job, _, _ := s.StelleSpeichern(ctx, n)
	if err := s.StatusSetzen(ctx, job.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	st, err := s.Statistik(ctx, Zeitraum30, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.NachMatch[3].Name != "Noch nicht bewertet" || st.NachMatch[3].Von != 1 {
		t.Fatalf("Match = %+v", st.NachMatch)
	}
	if len(st.NachQuelle) != 1 || st.NachQuelle[0].Name != "Von Hand eingetragen" {
		t.Fatalf("Quelle = %+v", st.NachQuelle)
	}
}

func TestStatistikAusDerDatenbank(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	t0 := *zeit("2027-03-01T08:00:00Z")
	setze := func(wann time.Time) { s.jetzt = func() time.Time { return wann } }

	setze(t0)
	a, _, _ := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Supporter", Firma: "A AG", Ort: "X"})
	b, _, _ := s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Admin", Firma: "B AG", Ort: "X"})
	_, _, _ = s.StelleSpeichern(ctx, model.NeueStelle{Titel: "Nicht beworben", Firma: "C AG", Ort: "X"})
	for _, id := range []int64{a.ID, b.ID} {
		if err := s.StatusSetzen(ctx, id, model.StatusBeworben, ""); err != nil {
			t.Fatal(err)
		}
	}
	setze(t0.AddDate(0, 0, 4)) // Antwort nach 4 Tagen, dann Gespräch
	if err := s.StatusSetzen(ctx, a.ID, model.StatusAntwort, ""); err != nil {
		t.Fatal(err)
	}
	setze(t0.AddDate(0, 0, 6))
	if err := s.StatusSetzen(ctx, a.ID, model.StatusGespraech, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DossierAnlegen(ctx, a.ID, `{}`); err != nil {
		t.Fatal(err)
	}

	st, err := s.Statistik(ctx, ZeitraumAlle, t0.AddDate(0, 0, 10))
	if err != nil {
		t.Fatal(err)
	}
	if st.Beworben != 2 || st.Gefunden != 3 || st.Antwort.Anzahl != 1 || st.Gespraech.Anzahl != 1 || *st.Gespraech.Prozent != 50 {
		t.Fatalf("Statistik = %+v", st)
	}
	if st.Antwortdauer.MedianTage == nil || *st.Antwortdauer.MedianTage != 4 {
		t.Fatalf("Dauer = %+v", st.Antwortdauer)
	}
	if len(st.Gespraeche) != 1 || st.Gespraeche[0].JobID != a.ID || *st.Gespraeche[0].Datum != "2027-03-07" {
		t.Fatalf("Gespräche = %+v", st.Gespraeche)
	}
	// Im 30-Tage-Fenster von jetzt+60 Tagen liegt nichts mehr.
	if st, _ := s.Statistik(ctx, Zeitraum30, t0.AddDate(0, 0, 60)); st.Beworben != 0 || st.Gefunden != 0 {
		t.Fatalf("zu alte Bewerbungen im Zeitraum: %+v", st)
	}
	if _, err := s.Statistik(ctx, "7", t0); err != ErrZeitraum {
		t.Fatalf("err = %v", err)
	}
}
