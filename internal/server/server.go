// Paket server baut den HTTP-Server. Die Routen der API kommen später dazu,
// hier steht nur, was jeder Betrieb braucht: /health.
package server

import (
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

// Health antwortet für Uptime Kuma und Docker. Sie prüft nichts Teures.
func Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
