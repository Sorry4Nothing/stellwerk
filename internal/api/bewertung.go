package api

import (
	"context"
	"net/http"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// BewertungDienst ist der Teil des lokalen Bewertungsdienstes, den die API braucht.
// Umgesetzt in Paket bewertung; die Methoden vertragen einen nicht eingerichteten Dienst.
type BewertungDienst interface {
	Eingerichtet() bool
	Laeuft() bool
	Vorgemerkt(ctx context.Context) int // Stellen mit Match, die wegen geänderter Eingaben neu bewertet werden
}

// bewertungZustand ist der Stand der Bewertung mit dem lokalen Modell, ohne die Adresse des Servers.
type bewertungZustand struct {
	Eingerichtet bool                 `json:"eingerichtet"`
	Laeuft       bool                 `json:"laeuft"`
	Offen        int                  `json:"offen"`        // warten auf eine Bewertung
	OhneText     int                  `json:"ohne_text"`    // Inserat-Text fehlt, werden nicht bewertet
	NeuBewerten  int                  `json:"neu_bewerten"` // Match vorhanden, aber Profil, Fähigkeiten, Prompt oder Text haben sich geändert
	LetzterLauf  *model.BewertungLauf `json:"letzter_lauf"`
}

// bewertungLesen zeigt, ob die Bewertung eingerichtet ist und wie der letzte Lauf war.
func (a *API) bewertungLesen(w http.ResponseWriter, r *http.Request) {
	z := bewertungZustand{}
	if a.Bewertung != nil {
		z.Eingerichtet, z.Laeuft = a.Bewertung.Eingerichtet(), a.Bewertung.Laeuft()
		z.NeuBewerten = a.Bewertung.Vorgemerkt(r.Context())
	}
	var err error
	if z.Offen, z.OhneText, err = a.Store.BewertungZaehlen(r.Context()); err != nil {
		a.intern(w, r, err)
		return
	}
	if z.LetzterLauf, err = a.Store.BewertungLetzterLauf(r.Context()); err != nil {
		a.intern(w, r, err)
		return
	}
	json200(w, http.StatusOK, z)
}
