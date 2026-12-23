package bewertung

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Ollama-Fake für den Vergleich: kennt geladene Modelle, Zähler und /api/ps. Alles erfunden.
type vglFake struct {
	mu           sync.Mutex
	geladen      map[string]bool
	gleichzeitig int // höchste Zahl gleichzeitig geladener Modelle
	ereignisse   []string
	antwort      func(modell string) (status int, inhalt string)
	beiChat      func() // Haken, zum Beispiel zum Abbrechen
}

func (f *vglFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/api/chat":
		var a chatAnfrage
		_ = json.NewDecoder(r.Body).Decode(&a)
		f.ereignisse = append(f.ereignisse, "chat:"+a.Model)
		if f.beiChat != nil {
			f.beiChat()
		}
		status, inhalt := http.StatusOK, `{"match":80,"passt":"Webentwicklung passt","fehlt":"nichts","muss_fehlt":false}`
		if f.antwort != nil {
			status, inhalt = f.antwort(a.Model)
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"zu wenig Speicher"}`))
			return
		}
		f.geladen[a.Model] = true
		f.gleichzeitig = max(f.gleichzeitig, len(f.geladen))
		b, _ := json.Marshal(map[string]any{
			"message": map[string]string{"role": "assistant", "content": inhalt}, "done": true, "done_reason": "stop",
			"load_duration": 2_000_000_000, "prompt_eval_count": 200, "prompt_eval_duration": 1_000_000_000,
			"eval_count": 100, "eval_duration": 2_000_000_000,
		})
		_, _ = w.Write(b)
	case "/api/generate":
		var a struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&a)
		delete(f.geladen, a.Model)
		f.ereignisse = append(f.ereignisse, "entladen:"+a.Model)
		_, _ = w.Write([]byte(`{"done":true,"done_reason":"unload"}`))
	case "/api/ps":
		var ms []map[string]any
		for m := range f.geladen {
			ms = append(ms, map[string]any{"name": m + ":latest", "model": m + ":latest", "size": 5 << 30, "size_vram": 4 << 30})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": ms})
	default:
		http.NotFound(w, r)
	}
}

type vglEnv struct {
	t    *testing.T
	sql  *sql.DB
	st   *store.Store
	fake *vglFake
	v    *Vergleich
	n    int
}

func vglNeu(t *testing.T, modelle ...string) *vglEnv {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	profil := filepath.Join(t.TempDir(), "profil.md")
	if err := os.WriteFile(profil, []byte(musterProfil), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := &vglFake{geladen: map[string]bool{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	c, err := NeuClient(srv.URL, modelle, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(d)
	return &vglEnv{t: t, sql: d, st: st, fake: fake, v: &Vergleich{Store: st, Client: c, ProfilPfad: profil, Log: slogNull()}}
}

func (e *vglEnv) stelle(titel, text string) int64 {
	e.t.Helper()
	e.n++
	j, _, err := e.st.StelleSpeichern(context.Background(), model.NeueStelle{
		Titel: titel, Firma: fmt.Sprintf("Muster AG %d", e.n), Ort: "Beispielstadt", PensumMin: 80, PensumMax: 100, Text: text,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return j.ID
}

func (e *vglEnv) lauf(ids ...int64) (string, error) {
	var b bytes.Buffer
	err := e.v.Ausfuehren(context.Background(), ids, &b)
	return b.String(), err
}

// dump liest eine Tabelle vollständig als Text, um vorher und nachher zu vergleichen.
func (e *vglEnv) dump(tabelle string) string {
	e.t.Helper()
	rows, err := e.sql.Query("SELECT * FROM " + tabelle + " ORDER BY 1")
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var b strings.Builder
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatal(err)
		}
		fmt.Fprintln(&b, vals...)
	}
	return b.String()
}

func TestVergleichTabelle(t *testing.T) {
	e := vglNeu(t, "klein", "gross")
	a := e.stelle("Webentwickler", "Wir suchen Webentwicklung.")
	b := e.stelle("Entwickler Backend", "Backend in Beispielstadt.")
	c := e.stelle("Ohne Text", "")
	e.v.Erwartet = map[int64]int{a: 76, b: 90}

	aus, err := e.lauf(a, b, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| Stelle | erwartet | klein: Match | Dauer | gross: Match | Dauer |",
		"Webentwickler (Muster AG 1)",
		"| 76 | 80 (+4) |",
		"| 90 | 80 (-10) |",
		"| Inserat-Text fehlt | – | Inserat-Text fehlt | – |",
		"| klein | Webentwicklung passt | nichts |",
		"| klein | 5.0 | 4.0 | 2.0 s | 50.0 | 200.0 |",
		"| gross | 5.0 | 4.0 | 2.0 s | 50.0 | 200.0 |",
	} {
		if !strings.Contains(aus, want) {
			t.Errorf("Ausgabe enthält %q nicht:\n%s", want, aus)
		}
	}
	// Eine Stelle nach der anderen, ein Modell nach dem anderen, dazwischen entladen.
	want := "chat:klein chat:klein entladen:klein chat:gross chat:gross entladen:gross"
	if got := strings.Join(e.fake.ereignisse, " "); got != want {
		t.Errorf("Ablauf = %q, erwartet %q", got, want)
	}
	if e.fake.gleichzeitig != 1 {
		t.Errorf("gleichzeitig geladene Modelle = %d, erwartet 1", e.fake.gleichzeitig)
	}
}

func TestVergleichSchreibtNichts(t *testing.T) {
	e := vglNeu(t, "klein")
	a := e.stelle("Webentwickler", "Text")
	b := e.stelle("Ohne Text", "") // würde im Betrieb den Hinweis «Inserat-Text fehlt» bekommen
	vorher := e.dump("job") + e.dump("bewertung_lauf")
	if vorher == "" {
		t.Fatal("Vorher-Stand leer")
	}
	if _, err := e.lauf(a, b); err != nil {
		t.Fatal(err)
	}
	if nachher := e.dump("job") + e.dump("bewertung_lauf"); nachher != vorher {
		t.Errorf("Datenbank hat sich verändert:\nvorher:\n%s\nnachher:\n%s", vorher, nachher)
	}
	if j, _ := e.st.Job(context.Background(), a); j.Match != nil || j.BewertetVon != "" || j.Vorfilter != "" {
		t.Errorf("Stelle verändert: %+v", j)
	}
}

func TestVergleichUngueltigeAntwort(t *testing.T) {
	e := vglNeu(t, "klein")
	a := e.stelle("Webentwickler", "Text")
	e.fake.antwort = func(string) (int, string) { return 200, `{"match":140,"passt":"x","fehlt":"y","muss_fehlt":false}` }
	aus, err := e.lauf(a)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aus, "| ungültig |") {
		t.Errorf("«ungültig» fehlt:\n%s", aus)
	}
}

func TestVergleichObergrenzeGiltAuch(t *testing.T) {
	e := vglNeu(t, "klein")
	a := e.stelle("Webentwickler", "Text")
	e.fake.antwort = func(string) (int, string) { return 200, `{"match":95,"passt":"x","fehlt":"y","muss_fehlt":true}` }
	aus, _ := e.lauf(a)
	if !strings.Contains(aus, "| 65 |") || !strings.Contains(aus, hinweisObergrenze) {
		t.Errorf("Obergrenze 65 fehlt:\n%s", aus)
	}
}

func TestVergleichNichtLadbaresModellWirdUebersprungen(t *testing.T) {
	e := vglNeu(t, "voll", "klein")
	a := e.stelle("Webentwickler", "Text")
	b := e.stelle("Entwickler", "Text")
	e.fake.antwort = func(m string) (int, string) {
		if m == "voll" {
			return http.StatusInternalServerError, ""
		}
		return 200, `{"match":70,"passt":"x","fehlt":"y","muss_fehlt":false}`
	}
	aus, err := e.lauf(a, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"| Fehler: nicht ladbar | – | 70 |", "| voll | nicht ladbar | – |"} {
		if !strings.Contains(aus, want) {
			t.Errorf("Ausgabe enthält %q nicht:\n%s", want, aus)
		}
	}
	if n := strings.Count(strings.Join(e.fake.ereignisse, " "), "chat:voll"); n != 1 {
		t.Errorf("nicht ladbares Modell %d-mal angefragt, erwartet 1", n)
	}
}

func TestVergleichUnbekannteStelle(t *testing.T) {
	e := vglNeu(t, "klein")
	if _, err := e.lauf(999); err == nil || !strings.Contains(err.Error(), "999") {
		t.Errorf("Fehler = %v", err)
	}
}

func TestVergleichAbbruchEntlaedt(t *testing.T) {
	e := vglNeu(t, "klein", "gross")
	a := e.stelle("Webentwickler", "Text")
	b := e.stelle("Entwickler", "Text")
	ctx, abbrechen := context.WithCancel(context.Background())
	e.fake.beiChat = abbrechen
	var out bytes.Buffer
	err := e.v.Ausfuehren(ctx, []int64{a, b}, &out)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Fehler = %v, erwartet Abbruch", err)
	}
	if got := strings.Join(e.fake.ereignisse, " "); got != "chat:klein entladen:klein" {
		t.Errorf("Ablauf = %q", got)
	}
	if !strings.Contains(out.String(), "abgebrochen") {
		t.Errorf("Ausgabe zeigt den Abbruch nicht:\n%s", out.String())
	}
}

func slogNull() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
