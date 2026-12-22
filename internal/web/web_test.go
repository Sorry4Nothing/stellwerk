package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func gebaut() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                       {Data: []byte("<!doctype html><title>Stellwerk</title>")},
		"favicon.svg":                      {Data: []byte("<svg/>")},
		"assets/app-1a.js":                 {Data: []byte("console.log(1)")},
		"assets/maplibre-gl-worker-2b.mjs": {Data: []byte("self.onmessage=1")},
	}
}

func hole(t *testing.T, h http.Handler, methode, pfad string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(methode, pfad, nil))
	return rec
}

func TestStartseiteUndSpaFallback(t *testing.T) {
	h := handlerAus(gebaut())
	for _, pfad := range []string{"/", "/stellen", "/stellen/5", "/bewerbungen"} {
		rec := hole(t, h, "GET", pfad)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Stellwerk</title>") {
			t.Errorf("%s: %d %q", pfad, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q", pfad, got)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("%s: Content-Type %q", pfad, ct)
		}
	}
}

func TestIndexHtmlLeitetAufStartseiteUm(t *testing.T) {
	// ServeFileFS macht /index.html zu «./»; das ist die Startseite, keine Schleife.
	rec := hole(t, handlerAus(gebaut()), "GET", "/index.html")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "./" {
		t.Fatalf("Status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAssetsSindUnveraenderlich(t *testing.T) {
	rec := hole(t, handlerAus(gebaut()), "GET", "/assets/app-1a.js")
	if rec.Code != 200 || rec.Body.String() != "console.log(1)" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control %q", got)
	}
}

func TestAndereDateienNichtImCache(t *testing.T) {
	rec := hole(t, handlerAus(gebaut()), "GET", "/favicon.svg")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("%d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestFehlendeAssetIst404NichtIndex(t *testing.T) {
	rec := hole(t, handlerAus(gebaut()), "GET", "/assets/fehlt.js")
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "Stellwerk") {
		t.Errorf("%d %q", rec.Code, rec.Body.String())
	}
}

func TestSicherheitskopfzeilen(t *testing.T) {
	soll := map[string]string{
		"Content-Security-Policy": "default-src 'self'; img-src 'self' data:; style-src 'self'; connect-src 'self' https://vectortiles.geo.admin.ch; worker-src 'self'; frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	}
	h := handlerAus(gebaut())
	for _, pfad := range []string{"/", "/assets/app-1a.js", "/assets/fehlt.js"} {
		rec := hole(t, h, "GET", pfad)
		for k, v := range soll {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s %s: %q, erwartet %q", pfad, k, got, v)
			}
		}
	}
}

func TestNichtGebaut(t *testing.T) {
	// Nur .gitkeep, wie nach dem Checkout ohne npm-Build.
	h := handlerAus(fstest.MapFS{".gitkeep": {}})
	for _, pfad := range []string{"/", "/stellen", "/.gitkeep"} {
		rec := hole(t, h, "GET", pfad)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "Dashboard noch nicht gebaut") {
			t.Errorf("%s: %d %q", pfad, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: Kopfzeilen fehlen auch im 404", pfad)
		}
	}
}

func TestNurLesen(t *testing.T) {
	rec := hole(t, handlerAus(gebaut()), "POST", "/")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("Status %d", rec.Code)
	}
}

func TestPfadTricks(t *testing.T) {
	h := handlerAus(gebaut())
	rec := hole(t, h, "GET", "/assets/../../etc/passwd")
	if strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("Pfad ausserhalb geliefert")
	}
}

func TestHandlerMitEingebettetemOrdner(t *testing.T) {
	// Ohne Build liegt nur .gitkeep drin; mit Build index.html. Beides darf nicht abstürzen.
	rec := hole(t, Handler(), "GET", "/")
	if rec.Code != 200 && rec.Code != 404 {
		t.Errorf("Status %d", rec.Code)
	}
}

// Die Karte braucht genau den Kartenhost von swisstopo und Worker vom eigenen Server; sonst wird nichts gelockert.
func TestCSPNurKartenhostUndEigenerWorker(t *testing.T) {
	for _, verboten := range []string{"unsafe-inline", "unsafe-eval", "blob:", "*", "http:", "script-src", "style-src 'self' "} {
		if strings.Contains(ContentSecurityPolicy, verboten) {
			t.Errorf("CSP enthält %q: %s", verboten, ContentSecurityPolicy)
		}
	}
	for _, d := range strings.Split(ContentSecurityPolicy, ";") {
		d = strings.TrimSpace(d)
		for _, wort := range strings.Fields(d) {
			if strings.HasPrefix(wort, "https://") && wort != "https://vectortiles.geo.admin.ch" {
				t.Errorf("fremder Host in der CSP: %q", wort)
			}
		}
		if strings.HasPrefix(d, "worker-src ") && d != "worker-src 'self'" {
			t.Errorf("worker-src muss 'self' sein: %q", d)
		}
		if strings.HasPrefix(d, "connect-src ") && d != "connect-src 'self' https://vectortiles.geo.admin.ch" {
			t.Errorf("connect-src: %q", d)
		}
	}
}

// Der Worker der Karte ist ein Modul (.mjs): mit nosniff muss er als JavaScript ausgeliefert werden.
func TestWorkerDateiAlsJavaScript(t *testing.T) {
	rec := hole(t, handlerAus(gebaut()), "GET", "/assets/maplibre-gl-worker-2b.mjs")
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type %q", ct)
	}
}
