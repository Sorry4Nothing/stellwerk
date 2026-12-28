package bewertung

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alles hier ist erfunden.

func TestPensumPruefen(t *testing.T) {
	for _, f := range []struct {
		von, bis, min int
		want          pensumErgebnis
		text          string
	}{
		{60, 100, 100, pensumPasst, "Pensum passt"},
		{60, 100, 80, pensumPasst, "Pensum passt"},
		{80, 80, 80, pensumPasst, "Pensum passt"},
		{40, 60, 80, pensumZuTief, "Pensum zu tief: höchstens 60 %, gesucht sind mindestens 80 %"},
		{0, 0, 80, pensumUnbekannt, "Pensum unbekannt"},
		{40, 60, 0, pensumPasst, "Pensum passt"}, // kein Mindestpensum gesetzt
	} {
		if erg, text := pensumPruefen(f.min, model.Job{PensumMin: f.von, PensumMax: f.bis}); erg != f.want || text != f.text {
			t.Errorf("%d–%d ab %d: %v %q", f.von, f.bis, f.min, erg, text)
		}
	}
}

func antwortJSON(match int, passt, fehlt string, muss bool) string {
	return fmt.Sprintf(`{"match":%d,"passt":%q,"fehlt":%q,"muss_fehlt":%v}`, match, passt, fehlt, muss)
}

func TestPensumAlsMangelWirdVerworfen(t *testing.T) {
	spanne := neueEingabe("p", "", "s", 100, model.Job{PensumMin: 60, PensumMax: 100})
	tief := neueEingabe("p", "", "s", 80, model.Job{PensumMin: 40, PensumMax: 60})
	unbekannt := neueEingabe("p", "", "s", 80, model.Job{})
	for _, f := range []struct {
		e            eingabe
		passt, fehlt string
		verworfen    bool
	}{
		{spanne, "Aufgaben passen", "Das Pensum ist mit 60-100% zu flexibel.", true},
		{spanne, "Aufgaben passen", "Erfahrung mit Java fehlt, Pensum unklar", true},
		{spanne, "Aufgaben passen", "Nur 60 bis 100 % ausgeschrieben", true},
		{spanne, "Aufgaben passen", "Das Pensum passt nicht ganz", true},
		{spanne, "Aufgaben passen", "Teilzeit möglich", true},
		{spanne, "Aufgaben passen, das Pensum aber nicht ideal", "nichts", true},
		{spanne, "Pensum passt", "Java fehlt", false},
		{spanne, "Aufgaben passen", "Pensum passt, Java ist nicht vorhanden", false},
		{spanne, "Aufgaben passen", "Das Pensum ist kein Mangel. Java fehlt", false},
		{spanne, "Aufgaben passen", "20-30 % Reisetätigkeit", false},
		{spanne, "Aufgaben passen", "", false},
		{tief, "Aufgaben passen", "Pensum von höchstens 60 % ist zu tief", false},
		{unbekannt, "Aufgaben passen", "Pensum nicht angegeben", true},
		{unbekannt, "Pensum passt", "nichts", true},
		{unbekannt, "Aufgaben passen", "Java fehlt", false},
	} {
		_, err := f.e.lesen(antwortJSON(70, f.passt, f.fehlt, false))
		if errors.Is(err, errPensum) != f.verworfen || (!f.verworfen && err != nil) {
			t.Errorf("%s: passt %q, fehlt %q: %v", f.e.pensum, f.passt, f.fehlt, err)
		}
	}
}

func TestGleichwertigeErfahrungIstKeineFehlendeMussAnforderung(t *testing.T) {
	for _, f := range []struct {
		text, fehlt string
		match       int
	}{
		{"Du hast einen Bachelor in Informatik oder gleichwertige Erfahrung.", "Kein Bachelor", 85},
		{"Abgeschlossenes Studium (FH) oder eine vergleichbare praktische Berufserfahrung", "Der Abschluss fehlt.", 85},
		{"Bachelor's degree or equivalent work experience", "Bachelor fehlt", 85},
		{"Du hast einen Bachelor in Informatik oder gleichwertige Erfahrung.", "Kein Bachelor, Führerausweis fehlt", 65},
		{"Du hast einen Bachelor in Informatik oder gleichwertige Erfahrung.", "Abschluss und Java-Kenntnisse fehlen", 65},
		{"Du hast einen Bachelor in Informatik.", "Kein Bachelor", 65},
		{"Du hast einen Bachelor. Java oder vergleichbare Erfahrung.", "Kein Bachelor", 65},
	} {
		a, err := neueEingabe("p", "", "s", 80, model.Job{Text: f.text}).lesen(antwortJSON(85, "Aufgaben passen", f.fehlt, true))
		if err != nil {
			t.Fatal(err)
		}
		if match, _, _ := a.Regeln(); match != f.match {
			t.Errorf("%q, fehlt %q: Match %d, erwartet %d", f.text, f.fehlt, match, f.match)
		}
	}
}

// Das Modell bekommt das Ergebnis fertig. Nennt es das Pensum trotzdem als Mangel, folgt eine Nachfrage.
func TestPensumErgebnisGehtMitUndNachfrageHilft(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.fake.chat = func(a chatAnfrage) (int, string) {
		if strings.Contains(a.Messages[1].Content, "verworfen") {
			return 200, antwortBody(antwortJSON(90, "Aufgaben passen", "nichts", false))
		}
		return 200, antwortBody(antwortJSON(60, "Aufgaben passen", "Pensum 80–100 % statt 100 %", false))
	}
	u.durchlauf()
	if s := u.stand(j.ID); s.match != 90 || u.fake.anzahl("") != 2 {
		t.Fatalf("Match %d nach %d Anfragen", s.match, u.fake.anzahl(""))
	}
	m := u.fake.chats[0].Messages
	if !strings.Contains(m[1].Content, "<pensum>\nPensum passt\n</pensum>") || !strings.HasSuffix(m[0].Content, festeRegeln) {
		t.Fatalf("Anfrage ohne Ergebnis oder Regeln: %+v", m)
	}
}

// Ein Modell, das beim Pensum stur bleibt, hält die übrigen Stellen nicht auf, und nichts davon wird gespeichert.
func TestPensumMangelBeendetDenDurchlaufNicht(t *testing.T) {
	u := neu(t)
	gut := u.stelle("Gute Stelle", "GUT") // älteste, kommt zuletzt dran
	var stur []int64
	for i := 0; i < verworfenInFolge+1; i++ {
		stur = append(stur, u.stelle(fmt.Sprintf("Sture Stelle %d", i), "STUR").ID)
	}
	u.fake.chat = func(a chatAnfrage) (int, string) {
		fehlt := "nichts"
		if strings.Contains(a.Messages[1].Content, "STUR") {
			fehlt = "Pensum zu tief"
		}
		return 200, antwortBody(antwortJSON(60, "Aufgaben passen", fehlt, false))
	}
	u.d.durchlauf(context.Background())
	if g := u.job(gut.ID); g.Match == nil {
		t.Error("gute Stelle nicht bewertet")
	}
	for _, id := range stur {
		if g := u.job(id); g.Match != nil {
			t.Errorf("Stelle %d trotz Pensum-Mangel bewertet", id)
		}
	}
	if l := u.lauf(); l.Geprueft != len(stur)+1 || l.Bewertet != 1 {
		t.Errorf("Lauf: %+v", l)
	}
}
