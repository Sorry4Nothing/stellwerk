package versand

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func nachweisAufbau(t *testing.T, modus string) *umgebung {
	u := aufbau(t, modus)
	u.Dienst.Nachweis = func(context.Context) bool { return true }
	u.Dienst.Ziel = func(context.Context) int { return 10 }
	u.uhr = time.Date(2026, 12, 28, 9, 0, 0, 0, u.Zone)
	return u
}

func (u *umgebung) monat(m string) model.NachweisMonat {
	u.t.Helper()
	out, err := u.NachweisMonat(context.Background(), m)
	if err != nil {
		u.t.Fatal(err)
	}
	return out
}

func (u *umgebung) zaehlt(m string, verschickt, uebertragen int) {
	u.t.Helper()
	if s := u.monat(m); s.Verschickt != verschickt || s.Uebertragen != uebertragen || len(s.Eintraege) != verschickt {
		u.t.Errorf("%s: %d verschickt (%d Zeilen), %d übertragen, erwartet %d und %d", m, s.Verschickt, len(s.Eintraege), s.Uebertragen, verschickt, uebertragen)
	}
}

func abgelehnt(t *testing.T, err error, konflikt bool) {
	t.Helper()
	var a *Abgelehnt
	if !errors.As(err, &a) || a.Konflikt != konflikt {
		t.Errorf("nicht wie erwartet abgelehnt: %v", err)
	}
}

func TestNachweisVonHand(t *testing.T) {
	ctx := context.Background()
	u := nachweisAufbau(t, model.VersandAus)
	u.zaehlt("", 0, 0)
	// Abhaken geht erst, wenn die Bewerbung wirklich verschickt ist.
	abgelehnt(t, u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, ""), true)
	for _, f := range [][2]string{{"2026-12-29", "brieflich"}, {"2025-12-01", "brieflich"}, {"3.12.2026", "brieflich"}, {"2026-12-03", ""}, {"2026-12-03", "fax"}, {"", "brieflich"}, {"2026-02-30", "brieflich"}} {
		abgelehnt(t, u.NachweisVonHand(ctx, u.job, f[0], f[1]), false)
	}
	u.zaehlt("", 0, 0)
	if err := u.NachweisVonHand(ctx, u.job, "2026-12-03", "brieflich"); err != nil {
		t.Fatal(err)
	}
	u.zaehlt("", 1, 0)
	j, _ := u.Store.Job(ctx, u.job)
	if j.Status != model.StatusBeworben || j.BeworbenAm == nil || j.BeworbenAm.In(u.Zone).Format(time.DateOnly) != "2026-12-03" {
		t.Errorf("Stelle: %s %v", j.Status, j.BeworbenAm)
	}
	e := u.monat("").Eintraege[0]
	if e.Datum != "2026-12-03" || !e.VonHand || e.Form != "brieflich" || e.Email != "" || e.PlzOrt != "Musterstadt" || e.Zustand != model.NachweisOffen ||
		!slices.Equal(e.Fehlt, []string{"strasse", "plz_ort", "zuweisung_rav", "pensum"}) {
		t.Errorf("%+v", e)
	}
	// Korrigieren geht, solange sie nicht übertragen ist. Sie zählt weiter nur einmal.
	if err := u.NachweisVonHand(ctx, u.job, "2026-11-30", "telefonisch"); err != nil {
		t.Fatal(err)
	}
	u.zaehlt("2026-12", 0, 0)
	u.zaehlt("2026-11", 1, 0)
	if err := u.NachweisZustand(ctx, u.job, model.NachweisFehlgeschlagen, "Seite nicht\nerreichbar"); err != nil {
		t.Fatal(err)
	}
	if e := u.monat("2026-11").Eintraege[0]; e.Zustand != model.NachweisFehlgeschlagen || e.Grund != "Seite nicht erreichbar" {
		t.Errorf("%+v", e)
	}
	for range 2 {
		if err := u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, "egal"); err != nil {
			t.Fatal(err)
		}
	}
	u.zaehlt("2026-11", 1, 1)
	if e := u.monat("2026-11").Eintraege[0]; e.Grund != "" || e.UebertragenAm == nil {
		t.Errorf("%+v", e)
	}
	// Was im Job-Room steht, ändert sich hier nicht mehr still.
	abgelehnt(t, u.NachweisVonHand(ctx, u.job, "2026-12-03", "brieflich"), true)
	abgelehnt(t, u.NachweisVonHand(ctx, u.job, "", ""), true)
	if err := u.NachweisZustand(ctx, u.job, model.NachweisOffen, ""); err != nil {
		t.Fatal(err)
	}
	if err := u.NachweisVonHand(ctx, u.job, "", ""); err != nil {
		t.Fatal(err)
	}
	u.zaehlt("2026-11", 0, 0)
	if m := u.monat("2026-11"); len(m.Ungezaehlte) != 1 || m.Ungezaehlte[0].Datum != "2026-11-30" {
		t.Errorf("zurückgenommen, aber nirgends mehr zu sehen: %+v", m.Ungezaehlte)
	}
}

// Nur wirklich Verschicktes zählt: kein Test, nichts Geplantes, nichts Unklares.
func TestNachweisNurVerschickt(t *testing.T) {
	ctx := context.Background()
	u := nachweisAufbau(t, model.VersandTest)
	if grund := u.freigeben(u.pruefen(), "", ""); grund != "" {
		t.Fatal(grund)
	}
	u.runde(ctx)
	if len(u.mails) != 1 {
		t.Fatalf("%d Testmails", len(u.mails))
	}
	u.zaehlt("", 0, 0)

	u = nachweisAufbau(t, model.VersandEin)
	u.antwort, u.postfach = &unklarFehler{errors.New("weg")}, errors.New("nicht erreichbar")
	if grund := u.freigeben(u.pruefen(), "", ""); grund != "" {
		t.Fatal(grund)
	}
	abgelehnt(t, u.NachweisVonHand(ctx, u.job, "2026-12-03", "brieflich"), true) // geplant
	u.runde(ctx)
	if s := u.detail().Stand; s != model.VersandUnklar {
		t.Fatal(s)
	}
	u.zaehlt("", 0, 0)
	abgelehnt(t, u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, ""), true)
	abgelehnt(t, u.NachweisVonHand(ctx, u.job, "2026-12-03", "brieflich"), true)
	if err := u.Klaeren(ctx, u.job, true); err != nil {
		t.Fatal(err)
	}
	u.zaehlt("", 1, 0)
	if e := u.monat("").Eintraege[0]; e.VonHand || e.Form != "elektronisch" || e.Email != "bewerbung@muster-ag.example" || e.Datum != "2026-12-28" {
		t.Errorf("%+v", e)
	}
	abgelehnt(t, u.NachweisVonHand(ctx, u.job, "2026-12-03", "brieflich"), true) // nie doppelt
}

func TestNachweisMonatsgrenzeUndFrist(t *testing.T) {
	ctx := context.Background()
	u := nachweisAufbau(t, model.VersandEin)
	// 23:30 UTC am 30. November ist in Zürich schon der 1. Dezember.
	u.uhr = time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)
	if grund := u.freigeben(u.pruefen(), "", ""); grund != "" {
		t.Fatal(grund)
	}
	u.runde(ctx)
	u.zaehlt("2026-11", 0, 0)
	u.zaehlt("2026-12", 1, 0)

	u.uhr = time.Date(2027, 1, 5, 23, 59, 0, 0, u.Zone)
	m, err := u.Monat(ctx)
	if err != nil || m.Monat != "2027-01" || m.Verschickt != 0 || m.Nachweis == nil || m.Nachweis.Frist != "2027-02-05" ||
		m.Vormonat == nil || *m.Vormonat != (model.NachweisStand{Monat: "2026-12", Verschickt: 1, Frist: "2027-01-05"}) {
		t.Fatalf("%+v %+v %+v %v", m, m.Nachweis, m.Vormonat, err)
	}
	if err := u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, ""); err != nil {
		t.Fatal(err)
	}
	if m, _ = u.Monat(ctx); m.Vormonat != nil {
		t.Errorf("alles übertragen, trotzdem gemahnt: %+v", m.Vormonat)
	}
	_ = u.NachweisZustand(ctx, u.job, model.NachweisOffen, "")
	u.uhr = u.uhr.Add(time.Hour)
	if m, _ = u.Monat(ctx); m.Vormonat != nil {
		t.Error("Frist vorbei, trotzdem gemahnt")
	}
	if _, err := u.NachweisMonat(ctx, "2026-13"); err == nil {
		t.Error("Monat 13 angenommen")
	}
	// Ausgeschaltet: keine neuen Angaben, der Monatsstand sieht aus wie vorher.
	u.Dienst.Nachweis = nil
	if m, _ = u.Monat(ctx); m.Nachweis != nil || m.Vormonat != nil {
		t.Errorf("%+v", m)
	}
	abgelehnt(t, u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, ""), true)
}

func TestNachweisErgaenzen(t *testing.T) {
	ctx := context.Background()
	u := nachweisAufbau(t, model.VersandAus)
	if err := u.NachweisVonHand(ctx, u.job, "2026-12-03", "elektronisch"); err != nil {
		t.Fatal(err)
	}
	p := func(s string) *string { return &s }
	ja := true
	for _, a := range []model.NachweisAngaben{{Email: p("kaputt")}, {Link: p("javascript:alert(1)")}, {Pensum: p("halb")}, {Strasse: p("a\nb")}} {
		abgelehnt(t, u.NachweisErgaenzen(ctx, u.job, a), false)
	}
	if err := u.NachweisErgaenzen(ctx, u.job, model.NachweisAngaben{Strasse: p(" Beispielweg 1 "), Email: p(""), Link: p("https://muster.example/form"), ZuweisungRAV: &ja, Pensum: p("teilzeit")}); err != nil {
		t.Fatal(err)
	}
	e := u.monat("").Eintraege[0]
	if e.Strasse != "Beispielweg 1" || e.Email != "" || e.Link == "" || e.ZuweisungRAV == nil || !*e.ZuweisungRAV || e.Pensum != "teilzeit" || !slices.Equal(e.Fehlt, []string{"plz_ort"}) {
		t.Errorf("%+v", e)
	}
	if err := u.Store.StatusSetzen(ctx, u.job, model.StatusAbsage, ""); err != nil {
		t.Fatal(err)
	}
	if e := u.monat("").Eintraege[0]; e.Ergebnis != "absage" {
		t.Errorf("Ergebnis %q", e.Ergebnis)
	}
	if err := u.NachweisErgaenzen(ctx, 999, model.NachweisAngaben{}); err == nil {
		t.Error("unbekannte Stelle angenommen")
	}
	for _, f := range []struct {
		min, max int
		soll     string
	}{{100, 100, "vollzeit"}, {80, 100, ""}, {60, 80, "teilzeit"}, {0, 0, ""}} {
		if got := pensumArt(f.min, f.max); got != f.soll {
			t.Errorf("%d–%d: %q", f.min, f.max, got)
		}
	}
}
