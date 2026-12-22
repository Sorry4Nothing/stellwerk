// Paket server baut den HTTP-Server. Die Routen der API kommen später dazu,
// hier steht nur, was jeder Betrieb braucht: /health.
package server

import (
	"context"
	"net/http"
	"time"
)

// Neu gibt einen http.Server mit sinnvollen Zeitlimits zurück.
// Ohne Limits könnte ein langsamer Client Verbindungen ewig offen halten.
func Neu(adresse string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              adresse,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

// Health antwortet für Uptime Kuma und Docker. Sie prüft nur, ob die Datenbank
// antwortet (ping); bei einem Fehler kommt 503, damit der Überwacher alarmiert.
// ping darf nil sein (dann wird nichts geprüft).
func Health(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if ping != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if err := ping(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"fehler"}`))
				return
			}
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}
