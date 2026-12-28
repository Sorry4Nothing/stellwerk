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
		{spanne, "Aufgaben passen", "Pensum unbekannt", true},
		{spanne, "Das Pensum passt und Java ist nicht zwingend", "nichts", false},
		{spanne, "Aufgaben passen", "Das Pensum passt und Java ist nicht vorhanden", false},
		{spanne, "Pensum und Ort passen und der Arbeitsweg liegt unter 30 Minuten", "nichts", false},
		{spanne, "Aufgaben passen", "Pensum und Ort passen, Java fehlt", false},
		{spanne, "Aufgaben passen", "Pensum und Ort passen nicht", true},
		{spanne, "Pensum und Ort passen nicht", "nichts", true},
		{spanne, "Aufgaben passen", "Nichts, auch das Pensum stimmt", false},
		{spanne, "Aufgaben passen", "Das Pensum stimmt nicht", true},
		{spanne, "Aufgaben passen", "Fix 100 % sind nicht zugesichert", true},
		{spanne, "Aufgaben passen", "Fix 100\u00a0% sind nicht zugesichert", true},
		{spanne, "Aufgaben passen", "Stelle evtl. nur 60 %", true},
		{spanne, "Pensum: 60–100 %, was zu tief sein kann", "nichts", true},
		{spanne, "Pensum: 60–100 %, Ort passt", "nichts", false},
		{spanne, "Aufgaben passen", "100 % Homeoffice nicht möglich", false},
		{spanne, "Aufgaben passen", "Homeoffice nur 60 %", false},
		{spanne, "Aufgaben passen", "Nicht 100 % der Anforderungen erfüllt", false},
		{spanne, "Aufgaben passen", "Das Profil passt nicht zu 100 %", false},
		{unbekannt, "Aufgaben passen", "Pensum unbekannt", false},
		{unbekannt, "Pensum unbekannt", "Java fehlt", false},
		{unbekannt, "Aufgaben passen", "Pensum nicht angegeben", false}, // stimmt, ist keine Behauptung
		{unbekannt, "Aufgaben passen", "Angabe zum Pensum fehlt", false},
		{unbekannt, "Aufgaben passen", "Arbeitspensum fehlt im Inserat", false},
		{unbekannt, "Pensum offen", "", false},
		{unbekannt, "Pensum unklar", "", false},
		{unbekannt, "Aufgaben passen", "Pensum zu tief", true},
		{unbekannt, "Aufgaben passen", "Stelle evtl. nur 80 %", true},
		{unbekannt, "Pensum passt", "nichts", true},
		{unbekannt, "Aufgaben passen", "Java fehlt", false},
	} {
		_, err := f.e.lesen(antwortJSON(70, f.passt, f.fehlt, false))
		if errors.Is(err, errPensum) != f.verworfen || (!f.verworfen && err != nil) {
			t.Errorf("%s: passt %q, fehlt %q: %v", f.e.pensum, f.passt, f.fehlt, err)
		}
	}
}

const oderErfahrung = "Du hast einen Bachelor in Informatik oder gleichwertige Erfahrung."

func TestGleichwertigeErfahrungIstKeineFehlendeMussAnforderung(t *testing.T) {
	for _, f := range []struct {
		text, fehlt string
		match       int
	}{
		{oderErfahrung, "Bachelor fehlt, aber gleichwertige Erfahrung vorhanden", 85},
		{oderErfahrung, "Kein Bachelor. Berufserfahrung kann das ausgleichen.", 85},
		{oderErfahrung, "Kein Bachelor in Informatik, der verlangt wird", 85},
		{oderErfahrung, "Kein Abschluss (FH/HF)", 85},
		{oderErfahrung, "Kein Bachelor oder Master", 85},
		{oderErfahrung, "Bachelor fehlt, gleichwertige Erfahrung fehlt", 65},
		{oderErfahrung, "Kein Bachelor, Berufserfahrung", 65},
		{oderErfahrung, "Kein Bachelor oder gleichwertige Erfahrung", 65},
		{oderErfahrung, "Kein Bachelor. Berufserfahrung kann das nicht ausgleichen.", 65},
		{oderErfahrung, "Weder Bachelor noch Führerausweis", 65},
		{oderErfahrung, "Bachelor/Führerausweis fehlen", 65},
		{oderErfahrung, "Kein Bachelor (Führerausweis ebenfalls nicht vorhanden)", 65},
		{oderErfahrung, "Bachelor fehlt ebenso wie Java", 65},
		{oderErfahrung, "Kein Scrum Master", 65},
		{oderErfahrung, "Diplomatisches Geschick fehlt", 65},
		{oderErfahrung, "nichts", 65},
		{"Abschluss in Informatik … (z.B. Bachelor, dipl. Inf.) oder gleichwertige Erfahrung", "Kein Bachelor", 85},
		{"Studium, z.B. dipl. Inf. oder gleichwertige Erfahrung", "Kein Studium", 85},
		{"Informatiker EFZ oder gleichwertige Ausbildung/Erfahrung", "Kein EFZ", 85},
		{"Bachelor oder gleichwertige, mehrjährige Berufserfahrung", "Kein Bachelor", 85},
		{"Abschluss (FH/HF) oder mehrjährige gleichwertige Berufserfahrung", "Kein Abschluss", 85},
		{"Studium in Informatik, Elektrotechnik oder vergleichbare Erfahrung", "Kein Studium", 85},
		{"Master in Informatik oder vergleichbare Erfahrung", "Kein Master", 85},
		{"Bachelor in Informatik sowie Java oder vergleichbare Programmiererfahrung", "Kein Bachelor", 65},
		{"Bachelor in Informatik sowie Java oder vergleichbare Erfahrung", "Kein Bachelor", 65},
		{"Bachelor in Informatik, Java oder vergleichbare Erfahrung", "Kein Bachelor", 65},
		{"Bachelor oder gleichwertige Ausbildung mit Berufserfahrung", "Kein Bachelor", 65},
		{"Bachelor verlangt; Scrum Master in Teams oder vergleichbare Erfahrung", "Kein Bachelor", 65},
		{"Bachelor verlangt. Diplomatisch oder vergleichbare Erfahrung", "Kein Bachelor", 65},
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

// Das wirksame Mindestpensum kommt bis in die Anfrage.
func TestMindestpensumStehtInDerAnfrage(t *testing.T) {
	u := neu(t) // Minimum 80
	u.stelleMit("A", model.VorfilterVorbehalt, "Pensum 60 %, du suchst ab 80 %", 60)
	u.durchlauf()
	if n := u.fake.anzahl(""); n != 1 {
		t.Fatalf("%d Anfragen", n)
	}
	if m := u.fake.chats[0].Messages[1].Content; !strings.Contains(m, "Pensum zu tief: höchstens 60 %, gesucht sind mindestens 80 %") {
		t.Fatalf("Mindestpensum fehlt: %s", m)
	}
}

// Stellen mit unbrauchbarer Antwort kommen im nächsten Durchlauf hinten dran, neue wie alte.
func TestGescheiterteBlockierenDieWarteschlangeNicht(t *testing.T) {
	stur := func(roh string) func(chatAnfrage) (int, string) {
		return func(a chatAnfrage) (int, string) {
			if strings.Contains(a.Messages[1].Content, "STUR") {
				return 200, antwortBody(roh)
			}
			return 200, antwortBody(antwortJSON(90, "Aufgaben passen", "nichts", false))
		}
	}
	pensum := antwortJSON(60, "Aufgaben passen", "Pensum zu tief", false)

	t.Run("neue Stellen", func(t *testing.T) {
		u := neu(t)
		gut := u.stelle("Gute Stelle", "GUT") // älteste, sonst immer zuletzt
		for i := 0; i < stapelGroesse; i++ {
			u.stelle(fmt.Sprintf("Sture Stelle %d", i), "STUR")
		}
		u.fake.chat = stur(pensum)
		u.durchlauf()
		if u.job(gut.ID).Match != nil {
			t.Fatal("der erste Durchlauf sollte nur die sturen Stellen erreichen")
		}
		u.durchlauf()
		if u.job(gut.ID).Match == nil {
			t.Fatal("gute Stelle kommt nie dran")
		}
	})

	t.Run("Serverfehler bei einer Stelle", func(t *testing.T) {
		u := neu(t)
		gut := u.stelle("Gute Stelle", "GUT")
		u.stelle("Sture Stelle", "STUR")
		u.fake.chat = func(a chatAnfrage) (int, string) {
			if strings.Contains(a.Messages[1].Content, "STUR") {
				return 500, `{"error":"interner Fehler"}`
			}
			return 200, antwortBody(antwortJSON(90, "Aufgaben passen", "nichts", false))
		}
		u.durchlauf()
		u.durchlauf()
		if u.job(gut.ID).Match == nil {
			t.Fatal("gute Stelle kommt nie dran")
		}
	})

	t.Run("Neubewertungen", func(t *testing.T) {
		u := neu(t)
		for i := 0; i < neubewertungenJeLauf; i++ {
			u.stelle(fmt.Sprintf("Sture Stelle %d", i), "STUR")
		}
		gut := u.stelle("Gute Stelle", "GUT")
		u.durchlauf()
		u.sql(`UPDATE job SET bewertet_am = '2026-01-01T00:00:00Z'`) // gleiche Zeit: die Reihenfolge ist die der ID
		u.profilSchreiben(musterProfil + "\nneu\n")
		u.fake.chat = stur(pensum)
		u.durchlauf()
		if u.stand(gut.ID).match != 80 {
			t.Fatal("der erste Durchlauf sollte nur die sturen Stellen erreichen")
		}
		u.durchlauf()
		if u.stand(gut.ID).match != 90 {
			t.Fatal("gute Stelle kommt nie dran")
		}
	})

	// Drei unbrauchbare in Folge beenden den Durchlauf. Auch dann kommen Neubewertungen dahinter noch dran.
	t.Run("unbrauchbar", func(t *testing.T) {
		u := neu(t)
		alt := u.stelle("Alte Stelle", "GUT")
		u.durchlauf()
		u.profilSchreiben(musterProfil + "\nneu\n")
		for i := 0; i < verworfenInFolge; i++ {
			u.stelle(fmt.Sprintf("Sture Stelle %d", i), "STUR")
		}
		u.fake.chat = stur("kein JSON")
		u.durchlauf()
		if u.stand(alt.ID).match != 80 {
			t.Fatal("der erste Durchlauf sollte vorher enden")
		}
		u.durchlauf()
		if u.stand(alt.ID).match != 90 {
			t.Fatal("alte Stelle kommt nie dran")
		}
		// Taugt die Antwort wieder, ist nichts mehr gemerkt.
		u.fake.chat = nil
		u.durchlauf()
		if n := len(u.d.gescheitert); n != 0 {
			t.Fatalf("%d Stellen noch als gescheitert gemerkt", n)
		}
	})
}
