package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// SchluesselQuelle ist der Stand einer Quelle, die einen Schlüssel braucht (Adzuna, Websuche).
type SchluesselQuelle struct {
	Art          string     `json:"art"`
	Name         string     `json:"name"`
	Eingerichtet bool       `json:"eingerichtet"` // Schlüssel gesetzt, die Quelle läuft
	LetzterLauf  *time.Time `json:"letzter_lauf"`
	LetzteAnzahl int        `json:"letzte_anzahl"`
	Verbraucht   *int       `json:"verbraucht,omitempty"` // nur Websuche: Anfragen in diesem Monat
	Grenze       *int       `json:"grenze,omitempty"`     // nur Websuche: höchstens so viele im Monat
}

type fortschritt struct {
	Firmen  store.FirmenFortschritt `json:"firmen"`
	Quellen []SchluesselQuelle      `json:"quellen"`
}

// schluesselArten in der Reihenfolge der Anzeige, mit dem Namen, den die Quelle trägt.
var schluesselArten = []struct{ art, name string }{
	{model.ArtAdzuna, "Adzuna"},
	{model.ArtWebsuche, "Websuche"},
}

// keinSchluesselGrund steht als Grund bei einer Quelle, deren Schlüssel fehlt (siehe cmd/stellwerk).
const keinSchluesselGrund = "Kein Schlüssel eingerichtet"

// firmenFortschritt zeigt, wie weit die Suche bei den Firmen im Umkreis ist, und den Stand der Quellen mit Schlüssel.
func (a *API) firmenFortschritt(w http.ResponseWriter, r *http.Request) {
	f, err := a.Store.FirmenFortschritt(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	quellen, err := a.Store.Quellen(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	out := fortschritt{Firmen: f, Quellen: []SchluesselQuelle{}}
	for _, art := range schluesselArten {
		s := SchluesselQuelle{Art: art.art, Name: art.name}
		for _, q := range quellen {
			if q.Art == art.art {
				s.Eingerichtet = q.ZustandGrund != keinSchluesselGrund
				s.LetzterLauf, s.LetzteAnzahl = q.LetzterLauf, q.LetzteAnzahl
			}
		}
		if s.Eingerichtet && art.art == model.ArtWebsuche && a.WebsucheVerbrauch != nil {
			if v, g, err := a.WebsucheVerbrauch(r.Context()); err == nil {
				s.Verbraucht, s.Grenze = &v, &g
			} else {
				a.Log.Warn("Verbrauch der Websuche nicht lesbar", "fehler", err)
			}
		}
		out.Quellen = append(out.Quellen, s)
	}
	json200(w, http.StatusOK, out)
}

// WebsucheVerbrauch liefert, wie viele Anfragen die Websuche in diesem Monat gebraucht hat und die Grenze.
type WebsucheVerbrauch = func(ctx context.Context) (verbraucht, grenze int, err error)
