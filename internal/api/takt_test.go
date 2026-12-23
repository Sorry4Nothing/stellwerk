package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Die Liste der Quellen nennt den Takt: wöchentlich nur bei einer Firma ohne passende Stellen, mit dem Tag des nächsten Laufs.
func TestQuellenListeNenntTakt(t *testing.T) {
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	h, err := Handler(Deps{Store: st, Token: testToken, MaxFehlversuche: 1000, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	u := &testUmgebung{t: t, h: h, store: st}

	ruhig, _ := st.QuelleAnlegen(ctx, "Muster AG", model.ArtFirma, "https://muster.example/jobs")
	portal, _ := st.QuelleAnlegen(ctx, "Portal Beispiel", model.ArtPortal, "https://jobs.example.com")
	vor := func(tage int) string {
		return time.Now().UTC().Add(-time.Duration(tage) * 24 * time.Hour).Format(time.RFC3339)
	}
	for _, q := range []model.Quelle{ruhig, portal} {
		for _, tage := range []int{20, 15, 12, 3} {
			if _, err := d.Exec(`INSERT INTO lauf (quelle_id, start, ende) VALUES (?, ?, ?)`, q.ID, vor(tage), vor(tage)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := d.Exec(`UPDATE quelle SET letzter_lauf = ? WHERE id = ?`, vor(3), q.ID); err != nil {
			t.Fatal(err)
		}
	}

	rec := u.anfrage("GET", "/api/v1/sources", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Liste: %d", rec.Code)
	}
	liste := lies[[]quelleMitTakt](t, rec)
	if len(liste) != 2 {
		t.Fatalf("Quellen: %+v", liste)
	}
	for _, q := range liste {
		switch q.ID {
		case ruhig.ID:
			if q.Takt != store.TaktWoechentlich || q.NaechsterLauf == nil {
				t.Fatalf("Firma ohne passende Stellen: %+v", q)
			}
			if tage := time.Until(*q.NaechsterLauf).Hours() / 24; tage < 3.9 || tage > 4.1 {
				t.Fatalf("nächster Lauf in %.1f Tagen, erwartet 4", tage)
			}
		case portal.ID:
			if q.Takt != store.TaktNormal || q.NaechsterLauf != nil {
				t.Fatalf("Portal ist nie wöchentlich: %+v", q)
			}
		}
	}
}
