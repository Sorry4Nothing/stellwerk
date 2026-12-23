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

// Der Originaltext kommt zu einer von aussen bewerteten Stelle (ohne Fingerabdruck): sie wird auch ohne
// Freigabe für alte Bewertungen neu bewertet, der tiefere Match gilt, der Grund steht im Verlauf.
func TestOriginaltextLoestNeubewertungAus(t *testing.T) {
	u := neu(t)
	ctx := context.Background()
	j := u.stelle("Webentwickler", "Zusammenfassung")
	if err := u.st.MatchSetzen(ctx, j.ID, 65, "von aussen", "x"); err != nil {
		t.Fatal(err)
	}
	u.sql(`UPDATE job SET match_bei_bewerbung = 42 WHERE id = ?`, j.ID)
	u.durchlauf()
	if u.fake.anzahl("") != 0 {
		t.Fatal("ohne besseren Text darf die externe Bewertung bleiben")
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
	if err := u.st.MatchSetzen(context.Background(), j.ID, 65, "von aussen", "x"); err != nil {
		t.Fatal(err)
	}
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
	if err := u.st.MatchSetzen(context.Background(), j.ID, 65, "von aussen", "x"); err != nil {
		t.Fatal(err)
	}
	u.textKommt(j, "Der ganze Originaltext.", model.TextRangFirmenseite)
	if err := u.st.StatusSetzen(context.Background(), j.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	u.durchlauf()
	if u.fake.anzahl("") != 0 || u.stand(j.ID).match != 65 {
		t.Fatal("beworbene Stelle neu bewertet")
	}
}
