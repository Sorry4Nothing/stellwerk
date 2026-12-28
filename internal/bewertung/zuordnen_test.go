package bewertung

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestZuordnen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		roh, _ := io.ReadAll(r.Body)
		if s := string(roh); !strings.Contains(s, `"enum":["","ort","telefon"]`) || !strings.Contains(s, `"f1"`) {
			t.Errorf("Anfrage: %s", s)
		}
		if strings.Contains(string(roh), `"model":"kaputt"`) {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]string{"content": `{"f1":"ort","f2":""}`}})
	}))
	defer srv.Close()
	c, err := NeuClient(srv.URL, []string{"kaputt", "gut"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	z, err := c.Zuordnen(context.Background(), []model.FormularFeld{{ID: "f1", Beschriftung: "Gemeinde"}, {ID: "f2", Beschriftung: "Lohn"}}, []string{"ort", "telefon"})
	if err != nil || len(z) != 1 || z["f1"] != "ort" {
		t.Errorf("%v %v", z, err)
	}
}
