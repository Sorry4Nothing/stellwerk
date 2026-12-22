package api

import (
	"net/http"
	"os"
)

// Profil und Stammdaten sind persönliche Dateien ausserhalb von Git. Sie
// gehen nur an Clients mit gültigem Token (zum Beispiel den MCP-Server).
func (a *API) profil(w http.ResponseWriter, r *http.Request) { a.datei(w, r, a.ProfilPfad) }

func (a *API) stammdaten(w http.ResponseWriter, r *http.Request) { a.datei(w, r, a.StammdatenPfad) }

func (a *API) datei(w http.ResponseWriter, r *http.Request, pfad string) {
	if pfad == "" {
		fehler(w, http.StatusNotFound, "Nicht eingerichtet")
		return
	}
	roh, err := os.ReadFile(pfad) // Pfad kommt aus der Konfiguration, nie vom Client
	if err != nil {
		a.Log.Error("Datei lesen", "pfad", pfad, "fehler", err)
		fehler(w, http.StatusNotFound, "Nicht eingerichtet")
		return
	}
	json200(w, http.StatusOK, map[string]string{"text": string(roh)})
}
