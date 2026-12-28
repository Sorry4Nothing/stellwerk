package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

func TestStatistikLeer(t *testing.T) {
	u := neueUmgebung(t, nil)
	rec := u.anfrage("GET", "/api/v1/stats", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	roh := rec.Body.String()
	// Leere Listen müssen als [] ankommen, nicht als null (die Oberfläche rechnet damit).
	for _, teil := range []string{`"pro_woche":[]`, `"pro_monat":[]`, `"gespraeche":[]`, `"nach_quelle":[]`, `"antwort":{"anzahl":0,"von":0,"prozent":null}`} {
		if !strings.Contains(roh, teil) {
			t.Errorf("Antwort enthält %s nicht: %s", teil, roh)
		}
	}
	var st store.Statistik
	if err := json.Unmarshal([]byte(roh), &st); err != nil {
		t.Fatal(err)
	}
	if st.Zeitraum != "30" || st.Beworben != 0 || !st.WenigDaten || st.Monat.Ziel != 8 || st.MinBewerbungen != 10 {
		t.Fatalf("Statistik = %+v", st)
	}
	u.anfrage("PATCH", "/api/v1/settings", `{"monatsziel":12}`)
	if st := lies[store.Statistik](t, u.anfrage("GET", "/api/v1/stats", "")); st.Monat.Ziel != 12 {
		t.Errorf("Ziel = %d, erwartet das eingestellte", st.Monat.Ziel)
	}
}

func TestStatistikZeitraumStreng(t *testing.T) {
	u := neueUmgebung(t, nil)
	for _, z := range []string{"30", "90", "alle"} {
		if rec := u.anfrage("GET", "/api/v1/stats?zeitraum="+z, ""); rec.Code != http.StatusOK {
			t.Errorf("zeitraum=%s: %d", z, rec.Code)
		}
	}
	for _, z := range []string{"7", "ALLE", "1%3B%20DROP%20TABLE%20job", "30%20", "-1", "alle,30"} {
		if rec := u.anfrage("GET", "/api/v1/stats?zeitraum="+z, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("zeitraum=%s: %d, erwartet 400", z, rec.Code)
		}
	}
}

func TestStatistikMitDaten(t *testing.T) {
	jetzt := time.Date(2027, 3, 22, 9, 0, 0, 0, time.UTC)
	u := neueUmgebung(t, func(d *Deps) { d.Jetzt = func() time.Time { return jetzt } })
	_, _, err := u.store.StelleSpeichern(t.Context(), model.NeueStelle{Titel: "Supporter", Firma: "Muster AG", Ort: "Musterstadt"})
	if err != nil {
		t.Fatal(err)
	}
	// Über die API, wie es die Oberfläche tut: Status setzt Bewerbungsdatum, Match und Quelle.
	if rec := u.anfrage("PATCH", "/api/v1/jobs/1", `{"status":"beworben","beworben_am":"2027-03-20T08:00:00Z"}`); rec.Code != http.StatusOK {
		t.Fatalf("PATCH %d: %s", rec.Code, rec.Body)
	}
	st := lies[store.Statistik](t, u.anfrage("GET", "/api/v1/stats?zeitraum=alle", ""))
	if st.Beworben != 1 || st.Zeitraum != "alle" || st.Monat.Anzahl != 1 {
		t.Fatalf("Statistik = %+v", st)
	}
	if st.NachMatch[3].Von != 1 {
		t.Fatalf("ohne Match gehört die Bewerbung zu «noch nicht bewertet»: %+v", st.NachMatch)
	}
}
