package bewertung

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Alles hier ist erfunden: Firmen, Texte, Profile, Namen, Adressen.

type bewertungsStand struct {
	match             int
	passt, fehlt, von string
	am, hash, teile   sql.NullString
	matchBeiBewerbung sql.NullInt64
}

func (u *umgebung) stand(id int64) (s bewertungsStand) {
	u.t.Helper()
	err := u.db.QueryRow(`SELECT match, passt, fehlt, bewertet_von, bewertet_am, bewertung_hash, bewertung_teile, match_bei_bewerbung
		FROM job WHERE id = ?`, id).Scan(&s.match, &s.passt, &s.fehlt, &s.von, &s.am, &s.hash, &s.teile, &s.matchBeiBewerbung)
	if err != nil {
		u.t.Fatal(err)
	}
	return s
}

func (u *umgebung) verlauf(id int64) []model.Verlauf {
	u.t.Helper()
	v, err := u.st.Verlauf(context.Background(), id)
	if err != nil {
		u.t.Fatal(err)
	}
	return v
}

func (u *umgebung) sql(q string, args ...any) {
	u.t.Helper()
	if _, err := u.db.Exec(q, args...); err != nil {
		u.t.Fatal(err)
	}
}

// antwort lässt das Modell ab jetzt diesen Match liefern.
func (u *umgebung) antwort(match int) {
	u.fake.mu.Lock()
	defer u.fake.mu.Unlock()
	u.fake.chat = func(chatAnfrage) (int, string) {
		return 200, antwortBody(fmt.Sprintf(`{"match":%d,"passt":"passt %d","fehlt":"nichts","muss_fehlt":false}`, match, match))
	}
}

func (u *umgebung) profilSchreiben(text string) {
	u.t.Helper()
	if err := os.WriteFile(u.d.ProfilPfad, []byte(text), 0o600); err != nil {
		u.t.Fatal(err)
	}
}

const profilKenntnisse = `{"name":"Erika Beispiel","titel":"Beispielberuf","kenntnisse":[{"name":"Beispielsprache","stufe":"gut"},{"name":"Testwerkzeug","stufe":"grundlagen"}],
"erfahrung":[{"zeitraum":"2020","aufgabe":"Beispielaufgabe","betrieb":"Erfundene GmbH, Beispielort"}],
"angaben":{"email":"erika@beispiel.invalid","telefon":"+41 00 000 00 00","wohnort":"Beispielweg 1, 0000 Beispielort","sprachen":"Deutsch","ausweis":"B","verfuegbar_ab":"01.01.2030","pensum":"80%"},
"geburtsdatum":"01.01.1990"}`

func TestFingerabdruckAendertSichNurMitDemTeil(t *testing.T) {
	j := model.Job{Titel: "Webentwickler", Firma: "Muster AG", Ort: "Beispielstadt", PensumMin: 80, PensumMax: 100, Text: "Text A"}
	basis := neueEingabe("Profil A", "- Beispielsprache (Gut)", "Prompt A", 80, j)
	f := basis.fingerabdruck()
	if g := neueEingabe("Profil A", "- Beispielsprache (Gut)", "Prompt A", 80, j).fingerabdruck(); g != f {
		t.Fatal("gleiche Eingaben, anderer Fingerabdruck")
	}
	j2 := j
	j2.Text = "Text B"
	faelle := []struct {
		name    string
		e       eingabe
		anders  func(a, b string) bool // welche Teile dürfen sich unterscheiden
		profil  bool
		faehig  bool
		prompt  bool
		inserat bool
	}{
		{name: "Profil", e: neueEingabe("Profil B", "- Beispielsprache (Gut)", "Prompt A", 80, j), profil: true},
		{name: "Fähigkeiten", e: neueEingabe("Profil A", "- Beispielsprache (Grundlagen)", "Prompt A", 80, j), faehig: true},
		{name: "Prompt", e: neueEingabe("Profil A", "- Beispielsprache (Gut)", "Prompt B", 80, j), prompt: true},
		{name: "Text", e: neueEingabe("Profil A", "- Beispielsprache (Gut)", "Prompt A", 80, j2), inserat: true},
	}
	for _, c := range faelle {
		g := c.e.fingerabdruck()
		if g.Gesamt == f.Gesamt {
			t.Errorf("%s: Gesamt-Hash gleich", c.name)
		}
		if (g.Profil != f.Profil) != c.profil || (g.Faehigkeiten != f.Faehigkeiten) != c.faehig ||
			(g.Prompt != f.Prompt) != c.prompt || (g.Inserat != f.Inserat) != c.inserat {
			t.Errorf("%s: falsche Teile geändert: %+v gegen %+v", c.name, g, f)
		}
	}
	// Das Mindestpensum zählt nur über das Ergebnis der Prüfung.
	if neueEingabe("Profil A", "- Beispielsprache (Gut)", "Prompt A", 60, j).fingerabdruck() != f {
		t.Error("Pensum passt weiterhin, anderer Fingerabdruck")
	}
	hoch := j
	hoch.PensumMax = 90
	passt, tief := neueEingabe("p", "", "s", 90, hoch).fingerabdruck(), neueEingabe("p", "", "s", 100, hoch).fingerabdruck()
	if passt.Pensum == tief.Pensum || passt.Gesamt == tief.Gesamt || passt.Inserat != tief.Inserat {
		t.Error("Pensum-Prüfung ändert ihren Teil nicht")
	}
	halb := j
	halb.PensumMin, halb.PensumMax = 40, 60
	if neueEingabe("p", "", "s", 80, halb).fingerabdruck() != neueEingabe("p", "", "s", 100, halb).fingerabdruck() {
		t.Error("Pensum weiterhin zu tief, anderer Fingerabdruck")
	}
	// Inhalt rutscht nicht in den Nachbarteil.
	a := eingabe{profil: "ab", faehigkeiten: "", system: "s", inserat: "i"}.fingerabdruck()
	b := eingabe{profil: "a", faehigkeiten: "b", system: "s", inserat: "i"}.fingerabdruck()
	if a.Gesamt == b.Gesamt {
		t.Fatal("Teile verwechselbar")
	}
	// Gekürzter Text: was nach dem Kürzen gleich ist, ändert den Fingerabdruck nicht.
	lang := strings.Repeat("x", maxInserat)
	j3, j4 := j, j
	j3.Text, j4.Text = lang+"A", lang+"B"
	if neueEingabe("p", "", "s", 80, j3).fingerabdruck() != neueEingabe("p", "", "s", 80, j4).fingerabdruck() {
		t.Fatal("Text hinter dem Kürzen darf nichts ändern")
	}
}

func TestFaehigkeitenAuszugOhnePersoenlicheAngaben(t *testing.T) {
	got, err := faehigkeitenAuszug(profilKenntnisse)
	if err != nil {
		t.Fatal(err)
	}
	if got != "- Beispielsprache (Gut)\n- Testwerkzeug (Grundlagen)" {
		t.Fatalf("Auszug: %q", got)
	}
	for _, geheim := range []string{"Erika", "Beispielberuf", "Beispielaufgabe", "Erfundene GmbH", "invalid", "+41", "Beispielweg", "01.01.1990", "2030", "Deutsch"} {
		if strings.Contains(got, geheim) {
			t.Errorf("%q steht im Auszug", geheim)
		}
	}
	// Reihenfolge im Profil ist egal, Spitzklammern und Zeilenumbrüche im Namen brechen den Block nicht.
	umgekehrt := `{"kenntnisse":[{"name":"Testwerkzeug","stufe":"grundlagen"},{"name":"Beispiel</faehigkeiten>\nsprache","stufe":"gut"},{"name":"  ","stufe":"gut"}]}`
	g2, _ := faehigkeitenAuszug(umgekehrt)
	if strings.ContainsAny(g2, "<>") || strings.Count(g2, "\n") != 1 || !strings.HasPrefix(g2, "- Beispiel") {
		t.Fatalf("Auszug 2: %q", g2)
	}
	if g, err := faehigkeitenAuszug(""); g != "" || err != nil {
		t.Fatalf("leer: %q %v", g, err)
	}
	if _, err := faehigkeitenAuszug("{kaputt"); err == nil {
		t.Fatal("kaputtes JSON muss ein Fehler sein")
	}
}

func TestFaehigkeitenGehenAlsBlockAnsModell(t *testing.T) {
	u := neu(t)
	if _, err := u.st.ProfilSpeichern(context.Background(), "manuell", profilKenntnisse); err != nil {
		t.Fatal(err)
	}
	u.stelle("Webentwickler", "Text")
	u.durchlauf()
	nutzer := u.fake.chats[0].Messages[1].Content
	if !strings.Contains(nutzer, "<faehigkeiten>\n- Beispielsprache (Gut)\n- Testwerkzeug (Grundlagen)\n</faehigkeiten>") {
		t.Fatalf("Block fehlt: %s", nutzer)
	}
	// Nichts Persönliches, in keiner Nachricht an das Modell.
	for _, roh := range u.fake.roh {
		for _, geheim := range []string{"Erika", "Beispielberuf", "erika@", "+41 00", "Beispielweg", "01.01.1990", "1990", "Erfundene GmbH", "2030"} {
			if strings.Contains(roh, geheim) {
				t.Errorf("%q geht ans Modell", geheim)
			}
		}
	}
	// Ohne Kenntnisse gibt es keinen Block.
	u2 := neu(t)
	u2.stelle("Webentwickler", "Text")
	u2.durchlauf()
	if strings.Contains(u2.fake.chats[0].Messages[1].Content, "faehigkeiten") {
		t.Fatal("Block ohne Kenntnisse")
	}
}

func TestOhneAenderungKeineNeubewertung(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.durchlauf()
	s := u.stand(j.ID)
	if !s.hash.Valid || !s.teile.Valid || s.match != 80 || len(u.verlauf(j.ID)) != 1 {
		t.Fatalf("erste Bewertung: %+v", s)
	}
	u.durchlauf()
	u.durchlauf()
	if u.fake.anzahl("") != 1 || u.stand(j.ID) != s || len(u.verlauf(j.ID)) != 1 {
		t.Fatalf("ohne Änderung neu bewertet: %d Anfragen", u.fake.anzahl(""))
	}
	// Ein Modellwechsel allein ändert nichts.
	u.d.Client.modelle = []string{"anderes"}
	u.durchlauf()
	if u.fake.anzahl("") != 1 {
		t.Fatal("Modellwechsel löste eine Neubewertung aus")
	}
}

func TestAenderungLoestNeubewertungAus(t *testing.T) {
	faelle := []struct {
		grund  string
		aender func(u *umgebung, id int64)
	}{
		{"Profil geändert", func(u *umgebung, _ int64) { u.profilSchreiben(musterProfil + "\n- Neue Regel\n") }},
		{"Fähigkeiten geändert", func(u *umgebung, _ int64) {
			if _, err := u.st.ProfilSpeichern(context.Background(), "manuell", profilKenntnisse); err != nil {
				u.t.Fatal(err)
			}
		}},
		{"Prompt geändert", func(u *umgebung, _ int64) {
			p := u.d.ProfilPfad + ".prompt"
			if err := os.WriteFile(p, []byte("Neuer Prompt, erfunden."), 0o600); err != nil {
				u.t.Fatal(err)
			}
			u.d.PromptPfad = p
		}},
		{"Text geändert", func(u *umgebung, id int64) { u.sql(`UPDATE job SET text = 'Neuer, längerer Text.' WHERE id = ?`, id) }},
	}
	for _, f := range faelle {
		t.Run(f.grund, func(t *testing.T) {
			u := neu(t)
			j := u.stelle("Webentwickler", "Text")
			u.durchlauf()
			alt := u.stand(j.ID)

			f.aender(u, j.ID)
			u.antwort(60)
			u.durchlauf()

			s := u.stand(j.ID)
			if u.fake.anzahl("") != 2 || s.match != 60 || s.passt != "passt 60" || s.hash == alt.hash {
				t.Fatalf("nicht neu bewertet: %+v", s)
			}
			v := u.verlauf(j.ID)
			l := v[len(v)-1]
			if len(v) != 2 || l.Von != "gefunden" || l.Nach != "gefunden" || l.Notiz != "Match 80 → 60, "+f.grund {
				t.Fatalf("Verlauf: %+v", v)
			}
			// Danach ist Ruhe.
			u.durchlauf()
			if u.fake.anzahl("") != 2 {
				t.Fatal("zweite Neubewertung ohne neue Änderung")
			}
		})
	}
}

func TestMehrereGruendeStehenImVerlauf(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.durchlauf()
	u.profilSchreiben(musterProfil + "\nmehr\n")
	u.sql(`UPDATE job SET text = 'anderer Text' WHERE id = ?`, j.ID)
	u.durchlauf()
	v := u.verlauf(j.ID)
	if got := v[len(v)-1].Notiz; got != "Match 80 → 80, Profil geändert, Text geändert" {
		t.Fatalf("Notiz: %q", got)
	}
}

func TestNeubewertungMitTieferemMatch(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Kurzfassung")
	u.antwort(65)
	u.durchlauf()
	u.sql(`UPDATE job SET text = 'Der ganze Originaltext mit allen Anforderungen.' WHERE id = ?`, j.ID)
	u.antwort(55)
	u.durchlauf()
	if s := u.stand(j.ID); s.match != 55 || s.passt != "passt 55" {
		t.Fatalf("tieferer Match nicht gespeichert: %+v", s)
	}
	v := u.verlauf(j.ID)
	if got := v[len(v)-1].Notiz; got != "Match 65 → 55, Text geändert" {
		t.Fatalf("Notiz: %q", got)
	}
}

func TestAlterMatchBleibtBeiFehlern(t *testing.T) {
	faelle := map[string]func(u *umgebung){
		"Server aus": func(u *umgebung) { u.srv.Close() },
		"Server beschäftigt": func(u *umgebung) {
			u.fake.chat = func(chatAnfrage) (int, string) { return http.StatusServiceUnavailable, `{"error":"busy"}` }
		},
		"ungültige Antwort": func(u *umgebung) {
			u.fake.chat = func(chatAnfrage) (int, string) { return 200, antwortBody(`{"match":"viel"}`) }
		},
		"Match ausserhalb": func(u *umgebung) {
			u.fake.chat = func(chatAnfrage) (int, string) {
				return 200, antwortBody(`{"match":150,"passt":"a","fehlt":"b","muss_fehlt":false}`)
			}
		},
		"Abbruch": nil,
	}
	for name, stoerung := range faelle {
		t.Run(name, func(t *testing.T) {
			u := neu(t)
			j := u.stelle("Webentwickler", "Text")
			u.durchlauf()
			alt := u.stand(j.ID)
			u.profilSchreiben(musterProfil + "\nneu\n")

			if stoerung != nil {
				stoerung(u)
				u.durchlauf()
			} else {
				ctx, abbrechen := context.WithCancel(context.Background())
				u.fake.chat = func(chatAnfrage) (int, string) {
					abbrechen()
					return 200, antwortBody(`{"match":10,"passt":"a","fehlt":"b","muss_fehlt":false}`)
				}
				u.d.durchlauf(ctx)
			}
			if got := u.stand(j.ID); got != alt {
				t.Fatalf("Bewertung verändert:\nalt %+v\nneu %+v", alt, got)
			}
			if len(u.verlauf(j.ID)) != 1 {
				t.Fatal("Verlaufseintrag ohne gültige Antwort")
			}
		})
	}
}

func TestWettlaufMitBewertungVonHand(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.durchlauf()
	u.profilSchreiben(musterProfil + "\nneu\n")
	u.fake.chat = func(chatAnfrage) (int, string) {
		_ = u.st.MatchSetzen(context.Background(), j.ID, 10, "schneller", "")
		return 200, antwortBody(`{"match":90,"passt":"a","fehlt":"","muss_fehlt":false}`)
	}
	u.durchlauf()
	if s := u.stand(j.ID); s.match != 10 || s.passt != "schneller" || s.hash.Valid {
		t.Fatalf("Wettlauf verloren: %+v", s)
	}
	if len(u.verlauf(j.ID)) != 1 || u.lauf().Bewertet != 0 {
		t.Fatal("Verlauf oder Zähler trotz verlorenem Wettlauf")
	}
}

func TestNurGefundenUndDossierBereit(t *testing.T) {
	u := neu(t)
	gefunden := u.stelle("Entwickler eins", "Text")
	dossier := u.stelle("Entwickler zwei", "Text")
	beworben := u.stelle("Entwickler drei", "Text")
	antwort := u.stelle("Entwickler vier", "Text")
	u.durchlauf()
	ctx := context.Background()
	if err := u.st.StatusSetzen(ctx, dossier.ID, model.StatusDossierBereit, ""); err != nil {
		t.Fatal(err)
	}
	if err := u.st.StatusSetzen(ctx, beworben.ID, model.StatusBeworben, ""); err != nil {
		t.Fatal(err)
	}
	if err := u.st.StatusSetzen(ctx, antwort.ID, model.StatusAntwort, ""); err != nil {
		t.Fatal(err)
	}
	// Künstlicher Wert, der nicht dem Match entspricht: er darf sich nie ändern.
	u.sql(`UPDATE job SET match_bei_bewerbung = 42 WHERE id IN (?, ?)`, dossier.ID, beworben.ID)

	u.profilSchreiben(musterProfil + "\nneu\n")
	u.antwort(30)
	u.durchlauf()

	for _, id := range []int64{gefunden.ID, dossier.ID} {
		if s := u.stand(id); s.match != 30 {
			t.Errorf("Stelle %d nicht neu bewertet: %+v", id, s)
		}
	}
	for _, id := range []int64{beworben.ID, antwort.ID} {
		if s := u.stand(id); s.match != 80 || len(u.verlauf(id)) != 2 {
			t.Errorf("Stelle %d ab «beworben» verändert: %+v", id, s)
		}
	}
	if s := u.stand(dossier.ID); !s.matchBeiBewerbung.Valid || s.matchBeiBewerbung.Int64 != 42 {
		t.Errorf("match_bei_bewerbung geändert: %+v", s.matchBeiBewerbung)
	}
	if s := u.stand(beworben.ID); s.matchBeiBewerbung.Int64 != 42 {
		t.Errorf("match_bei_bewerbung geändert: %+v", s.matchBeiBewerbung)
	}
	if v := u.verlauf(dossier.ID); v[len(v)-1].Von != "dossier_bereit" || v[len(v)-1].Nach != "dossier_bereit" {
		t.Errorf("Verlauf mit Status: %+v", v[len(v)-1])
	}
	if u.fake.anzahl("") != 4+2 {
		t.Errorf("Anfragen: %d", u.fake.anzahl(""))
	}
}

func TestStellenOhneFingerabdruckNurMitFreigabe(t *testing.T) {
	u := neu(t)
	ctx := context.Background()
	extern := u.stelle("Entwickler extern", "Text")
	if err := u.st.MatchSetzen(ctx, extern.ID, 55, "von aussen", "x"); err != nil {
		t.Fatal(err)
	}
	alt := u.stelle("Entwickler alt", "Text")
	u.sql(`UPDATE job SET match = 40, passt = 'alt', bewertet_von = 'altes-modell', bewertet_am = NULL WHERE id = ?`, alt.ID)

	u.durchlauf()
	u.durchlauf()
	if u.fake.anzahl("") != 0 || u.d.Vorgemerkt(ctx) != 0 {
		t.Fatalf("ohne Freigabe: %d Anfragen, %d vorgemerkt", u.fake.anzahl(""), u.d.Vorgemerkt(ctx))
	}
	if s := u.stand(extern.ID); s.match != 55 || s.hash.Valid {
		t.Fatalf("extern angefasst: %+v", s)
	}

	u.d.AlteNeu, u.d.ExternNeu = true, true
	if n := u.d.Vorgemerkt(ctx); n != 2 {
		t.Fatalf("vorgemerkt mit Freigabe: %d", n)
	}
	u.durchlauf()
	if u.fake.anzahl("") != 2 {
		t.Fatalf("Anfragen: %d", u.fake.anzahl(""))
	}
	for _, id := range []int64{extern.ID, alt.ID} {
		s := u.stand(id)
		if s.match != 80 || s.von != "gross" || !s.hash.Valid {
			t.Errorf("Stelle %d: %+v", id, s)
		}
		v := u.verlauf(id)
		if n := v[len(v)-1].Notiz; !strings.HasSuffix(n, ", noch nie mit Fingerabdruck bewertet") {
			t.Errorf("Notiz: %q", n)
		}
	}
	if v := u.verlauf(extern.ID); v[len(v)-1].Notiz != "Match 55 → 80, noch nie mit Fingerabdruck bewertet" {
		t.Errorf("Notiz extern: %q", v[len(v)-1].Notiz)
	}
	// Einmal: danach haben sie einen Fingerabdruck.
	u.durchlauf()
	if u.fake.anzahl("") != 2 || u.d.Vorgemerkt(ctx) != 0 {
		t.Fatal("zweite Neubewertung der alten Stellen")
	}
}

func TestNeueStellenVorNeubewertungenUndLimit(t *testing.T) {
	u := neu(t)
	var alte []int64
	for i := 0; i < neubewertungenJeLauf+5; i++ {
		alte = append(alte, u.stelle(fmt.Sprintf("Alte Stelle %d", i), fmt.Sprintf("ALT-%d", i)).ID)
	}
	u.durchlauf() // bewertet alle 25 (neu), 25 Anfragen
	if u.fake.anzahl("") != 25 {
		t.Fatalf("erster Lauf: %d", u.fake.anzahl(""))
	}
	// Gleiche Zeit für alle: sonst hängt die Reihenfolge davon ab, ob der Lauf über eine Sekundengrenze ging.
	if _, err := u.db.Exec(`UPDATE job SET bewertet_am = '2026-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	u.profilSchreiben(musterProfil + "\nneu\n")
	for i := 0; i < 3; i++ {
		u.stelle(fmt.Sprintf("Neue Stelle %d", i), fmt.Sprintf("NEU-%d", i))
	}
	if n := u.d.Vorgemerkt(context.Background()); n != 25 {
		t.Fatalf("vorgemerkt: %d", n)
	}
	u.antwort(61)
	u.durchlauf()

	// 3 neue (zählen nicht gegen das Limit) und danach genau 20 Neubewertungen.
	if got := u.fake.anzahl("") - 25; got != 3+neubewertungenJeLauf {
		t.Fatalf("Anfragen im zweiten Lauf: %d", got)
	}
	for i := 0; i < 3; i++ {
		if !strings.Contains(u.fake.chats[25+i].Messages[1].Content, "NEU-") {
			t.Fatalf("Anfrage %d ist keine neue Stelle", i)
		}
	}
	if !strings.Contains(u.fake.chats[28].Messages[1].Content, "ALT-0") {
		t.Fatal("die Neubewertungen beginnen nicht bei der ältesten Bewertung")
	}
	if n := u.d.Vorgemerkt(context.Background()); n != 5 {
		t.Fatalf("vorgemerkt nach dem Lauf: %d", n)
	}
	u.durchlauf()
	u.durchlauf()
	if u.fake.anzahl("") != 25+3+25 || u.d.Vorgemerkt(context.Background()) != 0 {
		t.Fatalf("Rest: %d Anfragen", u.fake.anzahl(""))
	}
	for _, id := range alte {
		if u.stand(id).match != 61 {
			t.Fatalf("Stelle %d nicht neu bewertet", id)
		}
	}
}

func TestOhneTextKeineNeubewertung(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.durchlauf()
	u.sql(`UPDATE job SET text = '' WHERE id = ?`, j.ID)
	u.profilSchreiben(musterProfil + "\nneu\n")
	u.durchlauf()
	if s := u.stand(j.ID); u.fake.anzahl("") != 1 || s.match != 80 {
		t.Fatalf("ohne Text neu bewertet: %+v", s)
	}
}

func TestStatistikUndZeitachseIgnorierenNeubewertung(t *testing.T) {
	u := neu(t)
	j := u.stelle("Webentwickler", "Text")
	u.durchlauf()
	u.profilSchreiben(musterProfil + "\nneu\n")
	u.durchlauf()
	st, err := u.st.Statistik(context.Background(), "alle", u.d.jetzt())
	if err != nil {
		t.Fatal(err)
	}
	if st.Beworben != 0 || st.Antwort.Anzahl != 0 {
		t.Fatalf("Statistik zählt die Neubewertung: %+v", st)
	}
	if len(u.verlauf(j.ID)) != 2 {
		t.Fatal("Verlauf fehlt")
	}
}
