// Paket web liefert das Dashboard aus. Vite baut es nach internal/web/dist,
// go:embed packt den Ordner in die Programmdatei.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// all: nimmt auch .gitkeep mit, damit das Paket ohne Build kompiliert.
//
//go:embed all:dist
var dist embed.FS

// Handler antwortet für alles ausserhalb von /api/ und /health.
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist ist fest eingebettet, das kann nicht passieren
	}
	return handlerAus(sub)
}

// handlerAus liefert Dateien aus fsys. Pfade ohne Datei bekommen index.html,
// damit Links wie /stellen/5 in der Single-Page-App funktionieren.
func handlerAus(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kopfzeilen(w)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if !datei(fsys, "index.html") {
			http.Error(w, "Dashboard noch nicht gebaut", http.StatusNotFound)
			return
		}
		assets := strings.HasPrefix(name, "assets/")

		if datei(fsys, name) {
			if assets {
				// Dateinamen unter assets/ enthalten einen Hash und ändern sich mit dem Inhalt.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeFileFS(w, r, fsys, name)
			return
		}
		// Fehlende Dateien unter assets/ sind ein echtes 404, nie die Startseite.
		if assets {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		// index.html direkt ausliefern: ServeFileFS würde auf «./» umleiten.
		inhalt, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.Error(w, "Dashboard nicht lesbar", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = w.Write(inhalt)
		}
	})
}

// datei sagt, ob name eine Datei (kein Ordner) in fsys ist.
func datei(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}

// ContentSecurityPolicy erlaubt ausser dem eigenen Server nur die Kartendaten von swisstopo (Kacheln und
// Schriften, per fetch) und Worker von der eigenen Adresse; kein blob:, kein unsafe-inline.
const ContentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self'; " +
	"connect-src 'self' https://vectortiles.geo.admin.ch; worker-src 'self'; frame-ancestors 'none'"

func kopfzeilen(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", ContentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}
