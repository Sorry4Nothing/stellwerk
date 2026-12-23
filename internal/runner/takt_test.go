package runner

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

type stelleSaat struct {
	vorfilter  string
	status     string // leer = «gefunden»
	abgelaufen bool
}

type taktFall struct {
	name       string
	art        string
	sauber     []int // Läufe ohne Fehler, vor so vielen Tagen
	mitFehler  []int // Läufe mit Fehler, vor so vielen Tagen
	stellen    []stelleSaat
	zustand    string
	einzeln    bool
	gelesen    bool
	ohneStelle bool
}

// Zeit in diesen Tests: echte Uhr, die Läufe liegen «vor n Tagen» davor.
func TestWoechentlicherTakt(t *testing.T) {
	aus := stelleSaat{vorfilter: model.VorfilterAus}
	// Läufe über 15 Tage, der jüngste vor 3 Tagen: nur «aus» → wöchentlich, noch nicht dran.
	grundlage := []int{15, 12, 8, 3}
	faelle := []taktFall{
		{name: "nur aus, letzter Lauf vor 3 Tagen: übersprungen", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus, aus}, gelesen: false},
		{name: "nur aus, letzter Lauf vor 8 Tagen: wird gelesen", art: model.ArtFirma, sauber: []int{20, 15, 12, 8}, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "genau 7 Tage: wird gelesen", art: model.ArtFirma, sauber: []int{20, 15, 12, 7}, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "eine ok-Stelle: normal", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus, {vorfilter: model.VorfilterOK}}, gelesen: true},
		{name: "ein Vorbehalt: normal", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus, {vorfilter: "vorbehalt"}}, gelesen: true},
		{name: "bearbeitete Stelle: normal", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{{vorfilter: model.VorfilterAus, status: "beworben"}}, gelesen: true},
		{name: "nur 2 Läufe: normal", art: model.ArtFirma, sauber: []int{15, 3}, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "jünger als 14 Tage: normal", art: model.ArtFirma, sauber: []int{13, 9, 6, 3}, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "Portal ist nie betroffen", art: model.ArtPortal, sauber: grundlage, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "einzelner Lauf liest trotzdem", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus}, einzeln: true, gelesen: true},
		{name: "Läufe mit Fehler zählen nicht", art: model.ArtFirma, sauber: []int{15, 3}, mitFehler: []int{12, 8}, stellen: []stelleSaat{aus}, gelesen: true},
		{name: "ohne jede Stelle: wöchentlich", art: model.ArtFirma, sauber: grundlage, gelesen: false},
		{name: "abgelaufene ok-Stelle zählt nicht", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus, {vorfilter: model.VorfilterOK, abgelaufen: true}}, gelesen: false},
		{name: "Zustand Fehler: wie bisher", art: model.ArtFirma, sauber: grundlage, stellen: []stelleSaat{aus}, zustand: model.ZustandFehler, gelesen: true},
		{name: "angehalten bleibt angehalten", art: model.ArtFirma, sauber: []int{20, 15, 12, 8}, stellen: []stelleSaat{aus}, zustand: model.ZustandAngehalten, gelesen: false},
	}

	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			ctx := context.Background()
			a := &fakeAdapter{}
			r, d, q := taktRunner(t, a, f.art)
			saeen(t, r.Store, d, q, f)

			quelleID := int64(0)
			if f.einzeln {
				quelleID = q.ID
			}
			var vorher int
			_ = d.QueryRow(`SELECT COUNT(*) FROM lauf`).Scan(&vorher)
			r.durchgang(ctx, quelleID)

			gelesen := a.aufrufe.Load() == 1
			if gelesen != f.gelesen {
				t.Fatalf("gelesen = %v, erwartet %v", gelesen, f.gelesen)
			}
			var nachher int
			_ = d.QueryRow(`SELECT COUNT(*) FROM lauf`).Scan(&nachher)
			if (nachher-vorher == 1) != f.gelesen {
				t.Fatalf("Läufe %d → %d, gelesen = %v: ein übersprungener Lauf darf keinen Eintrag hinterlassen", vorher, nachher, f.gelesen)
			}
		})
	}
}

// Nach 7 Tagen wird gelesen. Findet der Lauf eine passende Stelle, ist die Quelle sofort wieder normal.
func TestWoechentlichDannWiederNormal(t *testing.T) {
	ctx := context.Background()
	a := &fakeAdapter{stellen: []model.NeueStelle{stelle("Support")}} // der Testvorfilter gibt «ok»
	r, d, q := taktRunner(t, a, model.ArtFirma)
	saeen(t, r.Store, d, q, taktFall{sauber: []int{20, 15, 12, 8}, stellen: []stelleSaat{{vorfilter: model.VorfilterAus}}})

	r.durchgang(ctx, 0)
	if a.aufrufe.Load() != 1 {
		t.Fatal("nach 8 Tagen muss die Quelle gelesen werden")
	}
	r.durchgang(ctx, 0) // der Lauf von eben liefert eine «ok»-Stelle: normal, wird gleich wieder gelesen
	if a.aufrufe.Load() != 2 {
		t.Fatalf("mit einer passenden Stelle gilt der normale Takt, Aufrufe: %d", a.aufrufe.Load())
	}
}

// Ohne neue passende Stelle gibt der Lauf von eben der Quelle eine Woche Ruhe.
func TestWoechentlichBleibtNachLaufRuhig(t *testing.T) {
	ctx := context.Background()
	a := &fakeAdapter{}
	r, d, q := taktRunner(t, a, model.ArtFirma)
	saeen(t, r.Store, d, q, taktFall{sauber: []int{20, 15, 12, 8}, stellen: []stelleSaat{{vorfilter: model.VorfilterAus}}})
	r.durchgang(ctx, 0)
	r.durchgang(ctx, 0)
	if a.aufrufe.Load() != 1 {
		t.Fatalf("der zweite Durchgang muss überspringen, Aufrufe: %d", a.aufrufe.Load())
	}
}

func taktRunner(t *testing.T, a *fakeAdapter, art string) (*Runner, *sql.DB, model.Quelle) {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	q, err := st.QuelleAnlegen(context.Background(), "Beispiel Technik AG", art, "https://jobs.example.com")
	if err != nil {
		t.Fatal(err)
	}
	r := &Runner{
		Store:   st,
		Adapter: map[string]crawler.Adapter{art: a},
		Vorfilter: func(model.Job) (string, string) {
			return model.VorfilterOK, ""
		},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return r, d, q
}

// saeen legt Läufe und Stellen an, wie sie ein Fall beschreibt.
func saeen(t *testing.T, st *store.Store, d *sql.DB, q model.Quelle, f taktFall) {
	t.Helper()
	ctx := context.Background()
	vor := func(tage int) string {
		return time.Now().UTC().Add(-time.Duration(tage) * 24 * time.Hour).Format(time.RFC3339)
	}
	juengster := 0
	lauf := func(tage int, fehler string) {
		if juengster == 0 || tage < juengster {
			juengster = tage
		}
		if _, err := d.Exec(`INSERT INTO lauf (quelle_id, start, ende, fehler) VALUES (?, ?, ?, ?)`, q.ID, vor(tage), vor(tage), fehler); err != nil {
			t.Fatal(err)
		}
	}
	for _, tage := range f.sauber {
		lauf(tage, "")
	}
	for _, tage := range f.mitFehler {
		lauf(tage, "HTTP 500")
	}
	if juengster > 0 {
		if _, err := d.Exec(`UPDATE quelle SET letzter_lauf = ? WHERE id = ?`, vor(juengster), q.ID); err != nil {
			t.Fatal(err)
		}
	}
	if f.zustand != "" {
		if err := st.QuelleZustandSetzen(ctx, q.ID, f.zustand, ""); err != nil {
			t.Fatal(err)
		}
	}
	ids := make([]int64, len(f.stellen))
	for i := range f.stellen {
		j, _, err := st.StelleSpeichern(ctx, model.NeueStelle{
			Titel: fmt.Sprintf("Stelle %d", i), Firma: "Beispiel Technik AG", Ort: "Musterstadt",
			URL: fmt.Sprintf("https://jobs.example.com/%d", i), QuelleID: q.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = j.ID
	}
	// Den Vorfilter-Wert «vorbehalt» kennt die Datenbank erst mit einer späteren Änderung: Prüfung für diese Verbindung aus.
	// Erst nach dem Speichern, die Datenbank hat nur eine Verbindung.
	conn, err := d.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA ignore_check_constraints = ON`); err != nil {
		t.Fatal(err)
	}
	defer conn.ExecContext(ctx, `PRAGMA ignore_check_constraints = OFF`)
	for i, s := range f.stellen {
		status := s.status
		if status == "" {
			status = "gefunden"
		}
		if _, err := conn.ExecContext(ctx, `UPDATE job SET vorfilter = ?, status = ?, abgelaufen = ? WHERE id = ?`,
			s.vorfilter, status, s.abgelaufen, ids[i]); err != nil {
			t.Fatal(err)
		}
	}
}
