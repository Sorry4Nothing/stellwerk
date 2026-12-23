package api

import (
	"net/http"
	"sort"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// vorfilterGrund sind die aussortierten Stellen einer Art von Grund.
type vorfilterGrund struct {
	Art    string `json:"art"` // abgelaufen, titel, pensum, ort, stichwort oder andere
	Anzahl int    `json:"anzahl"`
}

// vorfilterStand zählt die Stellen im Status «gefunden» nach dem Urteil des Vorfilters.
type vorfilterStand struct {
	Ok      int              `json:"ok"`
	Aus     int              `json:"aus"`
	Gruende []vorfilterGrund `json:"gruende"` // nach Anzahl, häufigste zuerst
}

// vorfilterLesen zeigt, wie viele Stellen der Vorfilter aussortiert hat und warum. Die Gründe sind
// nach Art zusammengefasst: der Einzeltext nennt Wörter aus dem Profil und Orte.
func (a *API) vorfilterLesen(w http.ResponseWriter, r *http.Request) {
	gruppen, err := a.Store.VorfilterGruppen(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	s := vorfilterStand{Gruende: []vorfilterGrund{}}
	nachArt := map[string]int{}
	for _, g := range gruppen {
		if g.Ergebnis == model.VorfilterAus {
			s.Aus += g.Anzahl
			nachArt[vorfilter.Art(g.Grund)] += g.Anzahl
		} else {
			s.Ok += g.Anzahl
		}
	}
	for art, n := range nachArt {
		s.Gruende = append(s.Gruende, vorfilterGrund{Art: art, Anzahl: n})
	}
	sort.Slice(s.Gruende, func(i, j int) bool {
		if s.Gruende[i].Anzahl != s.Gruende[j].Anzahl {
			return s.Gruende[i].Anzahl > s.Gruende[j].Anzahl
		}
		return s.Gruende[i].Art < s.Gruende[j].Art
	})
	json200(w, http.StatusOK, s)
}
