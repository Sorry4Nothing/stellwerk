package api

import "net/http"

// nochNicht hält die Routen für Angaben und Anschreiben frei: der Vertrag und der Schutz des API-Ports stehen,
// die Umsetzung folgt.
func (a *API) nochNicht(w http.ResponseWriter, _ *http.Request) {
	fehler(w, http.StatusNotImplemented, "Anschreiben sind nicht eingerichtet")
}
