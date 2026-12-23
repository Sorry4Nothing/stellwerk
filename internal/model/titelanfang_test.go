package model

import "testing"

func TestTitelanfang(t *testing.T) {
	s := func(firma, titel, ort string, pmin, pmax int) TitelanfangStelle {
		return NeueTitelanfangStelle(firma, titel, ort, pmin, pmax)
	}
	const kurz = "Junior Software Engineer"
	const lang = "Junior Software Engineer 80-100% - Schwerpunkt Applikationsbetreuung …"
	faelle := []struct {
		name   string
		a, b   TitelanfangStelle
		anfang bool
		paar   bool
	}{
		{"Beispielpaar", s("Muster AG", kurz, "Zürich", 0, 0), s("Muster AG", lang, "Zürich", 0, 0), true, true},
		{"umgekehrte Reihenfolge", s("Muster AG", lang, "Zürich", 0, 0), s("Muster AG", kurz, "Zürich", 0, 0), true, true},
		{"Firma mit Rechtsform und Ort leer", s("Muster", kurz, "", 0, 0), s("Muster AG", lang, "8000 Zürich", 0, 0), true, true},
		{"Pensum 80-100 gegen 100 überschneidet sich", s("Muster AG", kurz, "Zürich", 100, 100), s("Muster AG", lang, "Zürich", 0, 0), true, true},
		{"Pensum fehlt auf einer Seite", s("Muster AG", kurz, "Zürich", 60, 60), s("Muster AG", "Junior Software Engineer Applikationsbetreuung", "Zürich", 0, 0), true, true},
		{"Stufe im Rest", s("Muster AG", "Software Engineer", "Zürich", 0, 0), s("Muster AG", "Software Engineer Senior Backend", "Zürich", 0, 0), true, false},
		{"Zahl im Rest", s("Muster AG", "Software Engineer", "Zürich", 0, 0), s("Muster AG", "Software Engineer Level 2", "Zürich", 0, 0), true, false},
		{"Stufe vorn ist kein Anfang", s("Muster AG", "Software Engineer", "Zürich", 0, 0), s("Muster AG", "Senior Software Engineer", "Zürich", 0, 0), false, false},
		{"Pensum 60 gegen 100", s("Muster AG", kurz, "Zürich", 60, 60), s("Muster AG", "Junior Software Engineer Applikationsbetreuung", "Zürich", 100, 100), true, false},
		{"Pensum im Titel gegen Pensum der Stelle", s("Muster AG", kurz, "Zürich", 50, 60), s("Muster AG", lang, "Zürich", 0, 0), true, false},
		{"anderer Ort", s("Muster AG", kurz, "Bern", 0, 0), s("Muster AG", lang, "Zürich", 0, 0), false, false},
		{"andere Firma", s("Muster AG", kurz, "Zürich", 0, 0), s("Beispiel Software GmbH", lang, "Zürich", 0, 0), false, false},
		{"Firma leer", s("", kurz, "Zürich", 0, 0), s("", lang, "Zürich", 0, 0), false, false},
		{"ein Wort", s("Muster AG", "Engineer", "Zürich", 0, 0), s("Muster AG", "Engineer Embedded Systems", "Zürich", 0, 0), false, false},
		{"Wörter nur Teilmenge, nicht Anfang", s("Muster AG", "Software Engineer", "Zürich", 0, 0), s("Muster AG", "Backend Software Engineer Embedded", "Zürich", 0, 0), false, false},
		{"gleiche Wörter ist kein Anfang", s("Muster AG", "Software Engineer 80%", "Zürich", 0, 0), s("Muster AG", "Software Engineer (m/w/d)", "Zürich", 0, 0), false, false},
	}
	for _, f := range faelle {
		e := f.a.Titelanfang(f.b)
		if e.Anfang != f.anfang || e.Paar() != f.paar {
			t.Errorf("%s: Anfang=%v Paar=%v (Grund %q), erwartet %v/%v", f.name, e.Anfang, e.Paar(), e.Grund, f.anfang, f.paar)
		}
		if r := f.b.Titelanfang(f.a); r.Anfang != e.Anfang || r.Grund != e.Grund {
			t.Errorf("%s: nicht symmetrisch: %+v gegen %+v", f.name, e, r)
		}
	}
}

func TestTitelanfangKurzeSeite(t *testing.T) {
	a := NeueTitelanfangStelle("Muster AG", "Software Engineer", "Zürich", 0, 0)
	b := NeueTitelanfangStelle("Muster AG", "Software Engineer Embedded", "Zürich", 0, 0)
	if e := a.Titelanfang(b); !e.AKurz || !e.Paar() {
		t.Errorf("a ist kurz: %+v", e)
	}
	if e := b.Titelanfang(a); e.AKurz || !e.Paar() {
		t.Errorf("b ist lang: %+v", e)
	}
}

func TestPensumDesTitels(t *testing.T) {
	faelle := []struct {
		titel    string
		min, max int
	}{
		{"Engineer 80-100%", 80, 100},
		{"Engineer 80%-100%", 80, 100},
		{"Engineer (80–100 %)", 80, 100},
		{"Engineer 80\u0096100 %", 80, 100},
		{"Engineer - 100%", 100, 100},
		{"Engineer 60 bis 80 %", 60, 80},
		{"Engineer", 0, 0},
		{"Engineer 50% oder 100%", 0, 0},
		{"Engineer 120%", 0, 0},
		{"Engineer 100-80%", 0, 0},
		{"ISO27001 Engineer", 0, 0},
	}
	for _, f := range faelle {
		if mn, mx := pensumDesTitels(f.titel); mn != f.min || mx != f.max {
			t.Errorf("%q: %d–%d, erwartet %d–%d", f.titel, mn, mx, f.min, f.max)
		}
	}
}
