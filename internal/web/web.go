// Paket web liefert das Dashboard aus. Hier steht nur der Platzhalter aus dem
// Grundgerüst: Issue «Dashboard-Grundgerüst» bettet die gebaute Oberfläche ein.
package web

import "net/http"

// Handler antwortet für alles ausserhalb von /api/ und /health.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Dashboard noch nicht gebaut", http.StatusNotFound)
	})
}
