package runner

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// suchAdapter merkt sich, mit welchen Suchbegriffen er aufgerufen wurde.
type suchAdapter struct{ begriffe chan []string }

func (suchAdapter) Art() string { return model.ArtFirma }
func (s suchAdapter) Suchen(_ context.Context, _ model.Quelle, _ *crawler.Client, su config.Suche) ([]model.NeueStelle, error) {
	s.begriffe <- su.Begriffe
	return nil, nil
}

func TestLaufNimmtDieAktuellenSuchbegriffe(t *testing.T) {
	a := &fakeAdapter{}
	r, _ := neuerRunner(t, a)
	s := suchAdapter{begriffe: make(chan []string, 2)}
	r.Adapter = map[string]crawler.Adapter{model.ArtFirma: s}
	r.Suche = config.Suche{Begriffe: []string{"Vorgabe"}}
	r.durchgang(context.Background(), 0)
	if got := <-s.begriffe; len(got) != 1 || got[0] != "Vorgabe" {
		t.Fatalf("ohne SucheLesen gilt die Vorgabe: %v", got)
	}
	r.SucheLesen = func(context.Context) config.Suche { return config.Suche{Begriffe: []string{"React"}} }
	r.durchgang(context.Background(), 0)
	if got := <-s.begriffe; len(got) != 1 || got[0] != "React" {
		t.Fatalf("mit SucheLesen gelten die Einstellungen: %v", got)
	}
}

func TestPlanenDynamischSuchtNichtWennAus(t *testing.T) {
	a := &fakeAdapter{}
	r, _ := neuerRunner(t, a)
	r.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, stop := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer stop()
	// Aus: auch eine Uhrzeit in der Nähe darf keinen Lauf auslösen.
	r.PlanenDynamisch(ctx, func(context.Context) ([]Uhrzeit, bool) {
		return []Uhrzeit{{Stunde: time.Now().Hour(), Minute: time.Now().Minute()}}, false
	}, time.Local)
	r.Warten()
	if n := a.aufrufe.Load(); n != 0 {
		t.Fatalf("%d Aufrufe trotz ausgeschalteter Suche", n)
	}
}
