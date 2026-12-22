package crawler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testServer bietet robots.txt und ein paar Seiten. Er zählt die Anfragen.
func testServer(t *testing.T, robots string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if robots == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(robots))
	})
	mux.HandleFunc("/jobs", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if !strings.Contains(r.UserAgent(), "Stellwerk") {
			http.Error(w, "falscher User-Agent", 400)
			return
		}
		w.Write([]byte("<html><title>Stellen</title></html>"))
	})
	mux.HandleFunc("/privat/x", func(w http.ResponseWriter, r *http.Request) { n.Add(1) })
	mux.HandleFunc("/limit", func(w http.ResponseWriter, r *http.Request) { n.Add(1); w.WriteHeader(429) })
	mux.HandleFunc("/verboten", func(w http.ResponseWriter, r *http.Request) { n.Add(1); w.WriteHeader(403) })
	mux.HandleFunc("/captcha", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Write([]byte("<html><head><title>Just a moment...</title></head></html>"))
	})
	mux.HandleFunc("/normal-mit-captcha-skript", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		// Ein Skript, das «captcha» nennt, ist keine Sperre (so sehen normale Inserate aus).
		w.Write([]byte("<html><title>Stelle</title><script>var recaptcha=1</script></html>"))
	})
	mux.HandleFunc("/weg", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.Redirect(w, r, "http://anderer-host.example/", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &n
}

func testClient() *Client {
	c := newClient(true)
	c.Abstand = 0
	return c
}

func TestHolenErfolgUndUserAgent(t *testing.T) {
	srv, _ := testServer(t, "")
	a, err := testClient().Holen(context.Background(), srv.URL+"/jobs")
	if err != nil || a.Status != 200 || !strings.Contains(string(a.Body), "Stellen") {
		t.Fatalf("Holen: %v %+v", err, a)
	}
	if !strings.HasPrefix(a.ContentType, "text/html") {
		t.Errorf("ContentType = %q, erwartet text/html", a.ContentType)
	}
}

func TestRobotsVerbotWirdBeachtet(t *testing.T) {
	srv, n := testServer(t, "User-agent: *\nDisallow: /privat/\n")
	c := testClient()
	_, err := c.Holen(context.Background(), srv.URL+"/privat/x")
	if !errors.Is(err, ErrNichtErlaubt) {
		t.Fatalf("erwartet ErrNichtErlaubt, bekam %v", err)
	}
	if n.Load() != 1 { // nur robots.txt, die verbotene Seite wurde nie angefragt
		t.Fatalf("verbotene Seite wurde abgerufen (%d Anfragen)", n.Load())
	}
}

func TestRobotsWirdZwischengespeichert(t *testing.T) {
	srv, n := testServer(t, "")
	c := testClient()
	for i := 0; i < 3; i++ {
		if _, err := c.Holen(context.Background(), srv.URL+"/jobs"); err != nil {
			t.Fatal(err)
		}
	}
	if n.Load() != 4 { // 1x robots.txt, 3x Seite
		t.Fatalf("erwartet 4 Anfragen, bekam %d", n.Load())
	}
}

func TestSperrenStoppen(t *testing.T) {
	srv, _ := testServer(t, "")
	for _, pfad := range []string{"/limit", "/verboten", "/captcha"} {
		_, err := testClient().Holen(context.Background(), srv.URL+pfad)
		if !errors.Is(err, ErrGesperrt) {
			t.Errorf("%s: erwartet ErrGesperrt, bekam %v", pfad, err)
		}
	}
	// Kein Captcha-Fehlalarm bei normalen Seiten mit einem Skript namens «recaptcha».
	if _, err := testClient().Holen(context.Background(), srv.URL+"/normal-mit-captcha-skript"); err != nil {
		t.Errorf("Fehlalarm: %v", err)
	}
}

func TestAbstandProHost(t *testing.T) {
	srv, _ := testServer(t, "")
	c := testClient()
	c.Abstand = 150 * time.Millisecond
	start := time.Now()
	// robots.txt + 2 Seiten = 3 Anfragen an denselben Host => mindestens 2 Abstände.
	for i := 0; i < 2; i++ {
		if _, err := c.Holen(context.Background(), srv.URL+"/jobs"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 280*time.Millisecond {
		t.Fatalf("zu schnell: %v, der Abstand wurde nicht eingehalten", d)
	}
}

func TestAbstandKannAbgebrochenWerden(t *testing.T) {
	srv, _ := testServer(t, "")
	c := testClient()
	c.Abstand = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// robots.txt kommt sofort, die Seite müsste eine Stunde warten und bricht mit dem Abbruch ab.
	if _, err := c.Holen(ctx, srv.URL+"/jobs"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("erwartet DeadlineExceeded, bekam %v", err)
	}
}

func TestWeiterleitungAufFremdenHost(t *testing.T) {
	srv, _ := testServer(t, "")
	if _, err := testClient().Holen(context.Background(), srv.URL+"/weg"); err == nil {
		t.Fatal("Weiterleitung auf anderen Host müsste scheitern")
	}
}

func TestUngueltigeAdresse(t *testing.T) {
	for _, a := range []string{"ftp://x.example/", "javascript:1", "", "/relativ"} {
		if _, err := testClient().Holen(context.Background(), a); err == nil {
			t.Errorf("%q müsste scheitern", a)
		}
	}
}

func TestInterneAdressenGesperrt(t *testing.T) {
	srv, _ := testServer(t, "")
	// NewClient (ohne Testerlaubnis) darf 127.0.0.1 nicht erreichen.
	c := NewClient()
	c.Abstand = 0
	if _, err := c.Holen(context.Background(), srv.URL+"/jobs"); err == nil {
		t.Fatal("Zugriff auf Loopback müsste scheitern (SSRF)")
	}
}
