package bewertung

import (
	"context"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alles hier ist erfunden.

// textKommt speichert dieselbe Stelle noch einmal, diesmal mit Text und Rang einer anderen Herkunft.
func (u *umgebung) textKommt(j model.Job, text string, rang int) {
	u.t.Helper()
	_, _, err := u.st.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: j.Titel, Firma: j.Firma, Ort: j.Ort, PensumMin: 80, PensumMax: 100, Text: text, TextRang: rang,
	})
	if err != nil {
		u.t.Fatal(err)
	}
}

// Der Originaltext kommt zu einer Stelle, die das Modell vor dem Fingerabdruck bewertet hat: sie wird auch ohne
// Freigabe für alte Bewertungen neu bewertet, der tiefere Match gilt, der Grund steht im Verlauf.
func TestOriginaltextLoestNeubewertungAus(t *testing.T) {
	u := neu(t)
	ctx := context.Background()
	j := u.stelle("Webentwickler", "Zusammenfassung")
	if err := u.st.MatchSetzen(ctx, j.ID, 65, "früher", "x"); err != nil {
		t.Fatal(err)
	}
	u.sql(`UPDATE job SET bewertet_von = 'altes-modell' WHERE id = ?`, j.ID)
	u.sql(`UPDATE job SET match_bei_bewerbung = 42 WHERE id = ?`, j.ID)
	u.durchlauf()
	if u.fake.anzahl("") != 0 {
		t.Fatal("ohne besseren Text darf die alte Bewertung bleiben")
	}

	u.textKommt(j, "Der ganze Originaltext der Firmenseite.", model.TextRangFirmenseite)
	if s := u.stand(j.ID); s.match != 65 {
		t.Fatalf("alter Match muss bis zur Neubewertung bleiben: %+v", s)
	}
	if n := u.d.Vorgemerkt(ctx); n != 1 {
		t.Fatalf("vorgemerkt: %d", n)
	}
	u.antwort(55)
	u.durchlauf()

	s := u.stand(j.ID)
	if s.match != 55 || !s.hash.Valid || s.von != "gross" || s.matchBeiBewerbung.Int64 != 42 {
		t.Fatalf("Neubewertung: %+v", s)
	}
	v := u.verlauf(j.ID)
	if got := v[len(v)-1].Notiz; got != "Match 65 → 55, Originaltext gefunden" {
		t.Fatalf("Notiz: %q", got)
	}
	var neuBewerten int
	u.db.QueryRow(`SELECT neu_bewerten FROM job WHERE id = ?`, j.ID).Scan(&neuBewerten)
	if neuBewerten != 0 {
		t.Fatal("Vormerkung nicht zurückgesetzt")
	}
	u.durchlauf()
	if u.fake.anzahl("") != 1 {
		t.Fatal("zweite Neubewertung ohne neue Änderung")
	}
}

// Kommt der bessere Text nicht von der Firmenseite, heisst der Grund «Text geändert».
func TestVormerkungMitPortalTextNenntTextGeaendert(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Zusammenfassung")
	if err := u.st.MatchSetzen(context.Background(), j.ID, 65, "früher", "x"); err != nil {
		t.Fatal(err)
	}
	u.sql(`UPDATE job SET bewertet_von = 'altes-modell' WHERE id = ?`, j.ID)
	u.textKommt(j, "Der Text aus dem Portal.", model.TextRangPortal)
	u.durchlauf()
	v := u.verlauf(j.ID)
	if got := v[len(v)-1].Notiz; got != "Match 65 → 80, Text geändert" {
		t.Fatalf("Notiz: %q", got)
	}
}

// Ab «beworben» bleibt der Match stehen, auch mit Vormerkung.
func TestVormerkungGiltNurVorDerBewerbung(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Zusammenfassung")
	if err := u.st.MatchSetzen(context.Background(), j.ID, 65, "früher", "x"); err != nil {
		t.Fatal(err)
	}
	u.sql(`UPDATE job SET bewertet_von = 'altes-modell' WHERE id = ?`, j.ID)
	u.textKommt(j, "Der ganze Originaltext.", model.TextRangFirmenseite)
	if err := u.st.StatusSetzen(context.Background(), j.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	u.durchlauf()
	if u.fake.anzahl("") != 0 || u.stand(j.ID).match != 65 {
		t.Fatal("beworbene Stelle neu bewertet")
	}
}

// Eine von aussen gesetzte Bewertung überschreibt das Modell nur auf ausdrücklichen Befehl: nicht bei neuem
// Profil, nicht bei besserem Text und nicht mit der Freigabe für alte Modell-Bewertungen.
func TestVonAussenGesetztBleibtOhneBefehl(t *testing.T) {
	u := neu(t)
	ctx := context.Background()
	j := u.stelle("Webentwickler", "Zusammenfassung")
	u.durchlauf() // das Modell bewertet zuerst, danach kommt die Bewertung von aussen
	if err := u.st.MatchSetzen(ctx, j.ID, 91, "von aussen", "x"); err != nil {
		t.Fatal(err)
	}
	unbekannt := u.stelle("Webentwickler alt", "Zusammenfassung")
	u.sql(`UPDATE job SET match = 70, passt = 'früher' WHERE id = ?`, unbekannt.ID) // Herkunft leer
	anfragen := u.fake.anzahl("")

	u.d.AlteNeu = true
	u.profilSchreiben("Ein anderes Suchprofil.")
	u.textKommt(j, "Der ganze Originaltext der Firmenseite.", model.TextRangFirmenseite)
	u.durchlauf()
	if u.fake.anzahl("") != anfragen || u.d.Vorgemerkt(ctx) != 0 {
		t.Fatalf("Anfragen %d statt %d, vorgemerkt %d", u.fake.anzahl(""), anfragen, u.d.Vorgemerkt(ctx))
	}
	if s := u.stand(j.ID); s.match != 91 || s.passt != "von aussen" || s.von != "extern" || s.hash.Valid {
		t.Fatalf("überschrieben: %+v", s)
	}
	if s := u.stand(unbekannt.ID); s.match != 70 {
		t.Fatalf("Herkunft unbekannt, überschrieben: %+v", s)
	}

	u.d.ExternNeu = true
	u.durchlauf()
	for _, id := range []int64{j.ID, unbekannt.ID} {
		if s := u.stand(id); s.match != 80 || s.von != "gross" {
			t.Errorf("mit Befehl nicht neu bewertet: %+v", s)
		}
	}
}
