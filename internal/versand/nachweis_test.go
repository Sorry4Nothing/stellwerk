package versand

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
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
	// Das zurückgenommene Datum gilt nicht mehr, nur noch der Statuswechsel.
	if j, _ := u.Store.Job(ctx, u.job); j.BeworbenAm == nil || j.BeworbenAm.In(u.Zone).Format(time.DateOnly) == "2026-11-30" {
		t.Errorf("beworben am %v", j.BeworbenAm)
	}
	if n := len(u.monat("2026-11").Ungezaehlte); n != 0 {
		t.Errorf("November zeigt noch %d", n)
	}
	if m := u.monat("2026-12"); len(m.Ungezaehlte) != 1 || m.Ungezaehlte[0].Datum != "2026-12-28" {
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

// Was von Hand verschickt ist, geht nie ein zweites Mal raus, auch wenn die Stelle wieder auf «gefunden» steht.
func TestVonHandGehtNieNochmalsRaus(t *testing.T) {
	ctx := context.Background()
	for _, art := range []string{model.WegMail, model.WegFormular} {
		t.Run(art, func(t *testing.T) {
			bereit := func() (*umgebung, *browser, string) {
				if art == model.WegMail {
					u := nachweisAufbau(t, model.VersandEin)
					return u, &browser{}, u.pruefen()
				}
				u, b := formularAufbau(t, model.VersandEin)
				u.Dienst.Nachweis = func(context.Context) bool { return true }
				u.uhr = time.Date(2026, 12, 28, 9, 0, 0, 0, u.Zone)
				return u, b, u.formularPruefen()
			}
			gesperrt := func(u *umgebung, was string, err error) {
				t.Helper()
				var a *Abgelehnt
				if !errors.As(err, &a) || !strings.Contains(a.Grund, "selbst verschickt") {
					t.Errorf("%s: %v", was, err)
				}
			}
			u, _, summe := bereit()
			v, err := u.Store.VersandLesen(ctx, u.job)
			if err != nil {
				t.Fatal(err)
			}
			for _, err := range []error{u.NachweisVonHand(ctx, u.job, "2026-11-20", "elektronisch"), u.NachweisZustand(ctx, u.job, model.NachweisUebertragen, ""),
				u.Store.StatusSetzen(ctx, u.job, model.StatusGefunden, "")} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if f := u.freigeben(summe, "", ""); !strings.Contains(f, "selbst verschickt") {
				t.Errorf("Freigabe: %q", f)
			}
			if art == model.WegMail {
				gesperrt(u, "prüfen", u.Geprueft(ctx, u.job, "bewerbung@muster-ag.example", "Bewerbung", "Text"))
			} else {
				gesperrt(u, "ausfüllen", u.FormularPruefen(ctx, u.job, model.FormularEingabe{}))
				gesperrt(u, "prüfen", u.FormularGeprueft(ctx, u.job, u.detail().Formular.Pruefsumme))
			}
			// Die Datenbank hält auch ohne die Prüfung davor dicht.
			if err := u.Store.VersandFreigeben(ctx, u.job, summe, model.VersandEin, u.uhr); !errors.Is(err, store.ErrVersandLaeuft) {
				t.Errorf("Store, freigeben: %v", err)
			}
			if err := u.Store.VersandGeprueft(ctx, *v, model.Bewerbungsweg{Art: art, Adresse: v.Empfaenger, Fundstelle: "Test"}); !errors.Is(err, store.ErrVersandLaeuft) {
				t.Errorf("Store, prüfen: %v", err)
			}
			u.zaehlt("2026-11", 1, 1)
			u.zaehlt("2026-12", 0, 0)

			// Schon geplant und trotzdem von Hand eingetragen: es geht nichts raus.
			u, b, summe := bereit()
			if f := u.freigeben(summe, "", ""); f != "" {
				t.Fatal(f)
			}
			if _, err := u.conn.Exec(`INSERT INTO nachweis (job_id, von_hand_am, weg, geaendert) VALUES (?, '2026-11-20T11:00:00Z', 'brieflich', 'g')`, u.job); err != nil {
				t.Fatal(err)
			}
			if v, err = u.Store.VersandLesen(ctx, u.job); err != nil {
				t.Fatal(err)
			}
			if err := u.Store.VersandBeginnen(ctx, *v, "id"); !errors.Is(err, store.ErrVersandLaeuft) {
				t.Errorf("Store, beginnen: %v", err)
			}
			u.runde(ctx)
			if v, _ = u.Store.VersandLesen(ctx, u.job); v.Zustand != model.VersandEntwurf || !strings.Contains(v.Grund, "selbst verschickt") || len(u.post)+len(b.gesendet) != 0 {
				t.Errorf("%s %q, %d Mails, %d Formulare", v.Zustand, v.Grund, len(u.post), len(b.gesendet))
			}
		})
	}
}

// Stellwerk behauptet nichts: weder eine benutzte Adresse noch eine Kontaktperson noch eine vollständige PLZ.
func TestNachweisRaetNicht(t *testing.T) {
	u := nachweisAufbau(t, model.VersandAus)
	if err := u.NachweisVonHand(context.Background(), u.job, "2026-12-03", "elektronisch"); err != nil {
		t.Fatal(err)
	}
	if e := u.monat("").Eintraege[0]; e.Email != "" || e.Link != "" || !slices.Contains(e.Fehlt, "email") {
		t.Errorf("gefundene Adresse gilt als benutzt: %+v", e)
	}
	for kontakt, soll := range map[string]string{
		"Erika Muster": "Erika Muster", "Dr. Erika Muster, HR": "Dr. Erika Muster, HR", "Dr.Muster": "Dr.Muster", "Erika Muster, Büro 12": "Erika Muster, Büro 12",
		"jobs@muster.example": "", "Erika Muster, jobs@muster.example": "", "https://muster.example/kontakt": "", "www.muster.example": "", "muster.example/jobs": "",
		"+41 00 000 00 00": "", "000 000 00 00": "", "Tel. 000/000.00.00": "", "+41 (0)00 000 00 00": "",
	} {
		if e := nachweisEintrag(model.NachweisZeile{Kontakt: kontakt}, time.UTC); e.Kontaktperson != soll {
			t.Errorf("%q: Kontaktperson %q", kontakt, e.Kontaktperson)
		}
	}
	for ort, fehlt := range map[string]bool{"Zürich 5": true, "Zürich": true, "": true, "8005 Zürich": false, "CH-8005 Zürich": false} {
		if e := nachweisEintrag(model.NachweisZeile{Ort: ort}, time.UTC); slices.Contains(e.Fehlt, "plz_ort") != fehlt {
			t.Errorf("%q: %v", ort, e.Fehlt)
		}
	}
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
	// Was nicht mitkommt, bleibt; leerer Text leert. Ein Link darf länger sein als die übrigen Felder.
	lang := "https://muster.example/" + strings.Repeat("a", 1900)
	if err := u.NachweisErgaenzen(ctx, u.job, model.NachweisAngaben{Strasse: p(""), Link: &lang}); err != nil {
		t.Fatal(err)
	}
	if e := u.monat("").Eintraege[0]; e.Strasse != "" || e.Link != lang || e.ZuweisungRAV == nil || e.Pensum != "teilzeit" {
		t.Errorf("%+v", e)
	}
	for name, a := range map[string]model.NachweisAngaben{"Telefonnummer": {Telefon: p(strings.Repeat("0", 201))}, "Link zum Online-Formular": {Link: p(lang + strings.Repeat("a", 100))}, "PLZ und Ort": {PlzOrt: p("a\nb")}} {
		if err := u.NachweisErgaenzen(ctx, u.job, a); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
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
