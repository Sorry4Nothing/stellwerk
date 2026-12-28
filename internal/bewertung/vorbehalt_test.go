package bewertung

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alles hier ist erfunden: Firmen, Titel, Texte.

// stelleMit legt eine Stelle mit dem gewünschten Vorfilter-Ergebnis an. Der Text trägt die Marke,
// an der die Tests in den Anfragen an das Modell erkennen, welche Stelle drankam.
func (u *umgebung) stelleMit(marke, vorfilter, grund string, pensumMax int) model.Job {
	u.t.Helper()
	u.n++
	j, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: "Beispiel-Stelle " + marke, Firma: fmt.Sprintf("Beispiel Software GmbH %d", u.n), Ort: "Beispielstadt",
		PensumMin: 40, PensumMax: pensumMax, Text: "TEXT-" + marke,
	})
	if err != nil {
		u.t.Fatal(err)
	}
	if err := u.st.VorfilterSetzen(context.Background(), j.ID, vorfilter, grund); err != nil {
		u.t.Fatal(err)
	}
	return j
}

// reihenfolge nennt die Marken der Anfragen an das Modell, in der Reihenfolge, wie sie ankamen.
func (u *umgebung) reihenfolge() string {
	u.fake.mu.Lock()
	defer u.fake.mu.Unlock()
	var m []string
	for _, c := range u.fake.chats {
		nutzer := c.Messages[1].Content
		i := strings.Index(nutzer, "TEXT-")
		m = append(m, strings.Fields(nutzer[i+len("TEXT-"):])[0])
	}
	return strings.Join(m, ",")
}

func TestVorbehaltKommtNachOk(t *testing.T) {
	u := neu(t)
	u.stelleMit("v1", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	u.stelleMit("o1", model.VorfilterOK, "", 100)
	u.stelleMit("v2", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	aus := u.stelleMit("a1", model.VorfilterAus, "Kein Stichwort aus dem Suchprofil im Inserat", 100)
	u.stelleMit("o2", model.VorfilterOK, "", 100)
	u.durchlauf()

	// «ok» zuerst (neueste zuerst), dann «vorbehalt» (neueste zuerst); «aus» nie.
	if got := u.reihenfolge(); got != "o2,o1,v2,v1" {
		t.Fatalf("Reihenfolge: %s", got)
	}
	if got := u.job(aus.ID); got.Match != nil || got.Vorfilter != model.VorfilterAus {
		t.Fatalf("aus wurde bewertet oder verändert: %+v", got)
	}
	if l := u.lauf(); l.Geprueft != 4 || l.Bewertet != 4 {
		t.Fatalf("Lauf: %+v", l)
	}
}

func TestVorbehaltOhneWartendeOkWirdBewertet(t *testing.T) {
	u := neu(t)
	v := u.stelleMit("v1", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	u.durchlauf()
	got := u.job(v.ID)
	if got.Match == nil || *got.Match != 80 {
		t.Fatalf("nicht bewertet: %+v", got)
	}
	if got.Vorfilter != model.VorfilterVorbehalt || got.VorfilterGrund != "IT, aber kein Stichwort" {
		t.Fatalf("Vorfilter verändert: %q %q", got.Vorfilter, got.VorfilterGrund)
	}
}

func TestVorbehaltWegenPensumWirdBewertetUndBleibt(t *testing.T) {
	u := neu(t) // Mindestpensum 80
	grund := "Pensum 50 %, du suchst ab 80 %"
	v := u.stelleMit("p1", model.VorfilterVorbehalt, grund, 50)
	u.durchlauf()
	u.durchlauf()
	got := u.job(v.ID)
	if got.Match == nil {
		t.Fatal("Pensum-Vorbehalt wurde nicht bewertet")
	}
	if got.Vorfilter != model.VorfilterVorbehalt || got.VorfilterGrund != grund {
		t.Fatalf("Vorfilter verändert: %q %q", got.Vorfilter, got.VorfilterGrund)
	}
	// Das Pensum steht in der Eingabe: das Modell sieht es.
	if n := u.fake.chats[0].Messages[1].Content; !strings.Contains(n, "Pensum: 40–50 %") {
		t.Fatalf("Pensum fehlt in der Eingabe:\n%s", n)
	}
	if u.fake.anzahl("") != 1 {
		t.Fatalf("Anfragen: %d", u.fake.anzahl(""))
	}
}

func TestKoTitelSetztAusAuchBeiVorbehalt(t *testing.T) {
	u := neu(t)
	u.ko = []string{"Praktikum"}
	j := u.stelleMit("k1", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	if _, err := u.db.Exec(`UPDATE job SET titel = 'Praktikum Beispiel-Stelle k1' WHERE id = ?`, j.ID); err != nil {
		t.Fatal(err)
	}
	u.durchlauf()
	got := u.job(j.ID)
	if got.Vorfilter != model.VorfilterAus || got.Match != nil || !strings.Contains(got.VorfilterGrund, "Praktikum") {
		t.Fatalf("K.-o.-Titel müsste aussortieren: %+v", got)
	}
	if u.fake.anzahl("") != 0 {
		t.Fatal("die Stelle ging ans Modell")
	}
}

func TestNeubewertungOkVorVorbehaltUndNeueZuerst(t *testing.T) {
	u := neu(t)
	v := u.stelleMit("v1", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	o := u.stelleMit("o1", model.VorfilterOK, "", 100)
	u.durchlauf() // bewertet beide, vorbehalt hat die ältere Bewertung nicht, aber die Reihenfolge ist o1, v1
	if got := u.reihenfolge(); got != "o1,v1" {
		t.Fatalf("erster Lauf: %s", got)
	}
	// Älteste Bewertung zuerst wäre v1; «ok» gilt vor «vorbehalt».
	u.sql(`UPDATE job SET bewertet_am = '2026-01-01T00:00:00Z' WHERE id = ?`, v.ID)
	u.sql(`UPDATE job SET bewertet_am = '2026-01-02T00:00:00Z' WHERE id = ?`, o.ID)
	u.stelleMit("n1", model.VorfilterVorbehalt, "IT, aber kein Stichwort", 100)
	u.profilSchreiben(musterProfil + "\nneu\n")
	if n := u.d.Vorgemerkt(context.Background()); n != 2 {
		t.Fatalf("vorgemerkt: %d", n)
	}
	u.durchlauf()
	// Neue Stelle zuerst (auch «vorbehalt»), danach die Neubewertungen: «ok» vor «vorbehalt».
	if got := u.reihenfolge(); got != "o1,v1,n1,o1,v1" {
		t.Fatalf("zweiter Lauf: %s", got)
	}
}

func TestMatchBleibtBeiWechselOkVorbehalt(t *testing.T) {
	u := neu(t)
	j := u.stelleMit("w1", model.VorfilterOK, "", 100)
	u.durchlauf()
	vorher := u.stand(j.ID)
	if err := u.st.VorfilterSetzen(context.Background(), j.ID, model.VorfilterVorbehalt, "IT, aber kein Stichwort"); err != nil {
		t.Fatal(err)
	}
	u.durchlauf()
	if err := u.st.VorfilterSetzen(context.Background(), j.ID, model.VorfilterOK, ""); err != nil {
		t.Fatal(err)
	}
	u.durchlauf()
	if nachher := u.stand(j.ID); nachher != vorher {
		t.Fatalf("Bewertung verändert:\nvorher  %+v\nnachher %+v", vorher, nachher)
	}
	if u.fake.anzahl("") != 1 {
		t.Fatalf("allein der Wechsel löste eine Bewertung aus: %d Anfragen", u.fake.anzahl(""))
	}
}

// Der passende Titel kommt vor allen anderen dran, auch wenn er älter ist.
func TestPassenderTitelZuerst(t *testing.T) {
	u := neu(t)
	j, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{Titel: "Linux Administrator", Firma: "Beispiel AG", Ort: "Beispielstadt", PensumMax: 100, Text: "TEXT-linux"})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.st.VorfilterSetzen(context.Background(), j.ID, model.VorfilterOK, ""); err != nil {
		t.Fatal(err)
	}
	u.stelleMit("o1", model.VorfilterOK, "", 100)
	u.durchlauf()
	if got := u.reihenfolge(); got != "linux,o1" {
		t.Fatalf("Reihenfolge: %s", got)
	}
}
