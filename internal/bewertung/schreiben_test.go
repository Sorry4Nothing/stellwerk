package bewertung

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/anschreiben"
)

var _ anschreiben.Schreiber = (*Client)(nil)

func TestSchreiben(t *testing.T) {
	fake := &vglFake{geladen: map[string]bool{}, antwort: func(m string) (int, string) {
		if m == "gross" {
			return http.StatusInternalServerError, ""
		}
		return http.StatusOK, `{"x":1}`
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	neu := func(modelle ...string) *Client {
		c, err := NeuClient(srv.URL, modelle, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ctx := context.Background()
	text, modell, err := neu("gross", "klein").Schreiben(ctx, `{}`, "s", "n")
	if err != nil || text != `{"x":1}` || modell != "klein" {
		t.Errorf("%q %q %v", text, modell, err)
	}
	if _, _, err := neu("gross").Schreiben(ctx, `{}`, "s", "n"); !errors.Is(err, ErrNichtLadbar) || !errors.Is(err, anschreiben.ErrNichtErreichbar) {
		t.Errorf("nicht ladbar: %v", err)
	}
	if _, _, err := neu().Schreiben(ctx, `{}`, "s", "n"); !errors.Is(err, ErrNichtLadbar) {
		t.Errorf("ohne Modelle: %v", err)
	}
	if _, _, err := neu("klein").Schreiben(ctx, `{}`, "s", strings.Repeat("ä", maxEingabe)); !errors.Is(err, ErrUnbrauchbar) || errors.Is(err, anschreiben.ErrNichtErreichbar) {
		t.Errorf("zu lang: %v", err)
	}
	c := neu("a", "b")
	srv.Close()
	if _, _, err := c.Schreiben(ctx, `{}`, "s", "n"); !errors.Is(err, ErrNichtErreichbar) || !errors.Is(err, anschreiben.ErrNichtErreichbar) {
		t.Errorf("Server weg: %v", err)
	}
}
