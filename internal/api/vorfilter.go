package api

import (
	"net/http"
	"sort"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// vorfilterGrund sind die Stellen einer Art von Grund (aussortiert oder mit Vorbehalt).
type vorfilterGrund struct {
	Art    string `json:"art"` // aus: abgelaufen, titel, pensum, ort, stichwort oder andere; Vorbehalt: it_ohne_stichwort oder pensum
	Anzahl int    `json:"anzahl"`
}

// vorfilterStand zählt die Stellen im Status «gefunden» nach dem Urteil des Vorfilters.
type vorfilterStand struct {
	Ok               int              `json:"ok"`
	Vorbehalt        int              `json:"vorbehalt"`
	Aus              int              `json:"aus"`
	Gruende          []vorfilterGrund `json:"gruende"`           // Aussortierte nach Art, häufigste zuerst
	VorbehaltGruende []vorfilterGrund `json:"vorbehalt_gruende"` // Stellen mit Vorbehalt nach Art, häufigste zuerst
}

// vorfilterLesen zeigt, wie viele Stellen der Vorfilter aussortiert oder mit Vorbehalt durchgelassen hat und warum.
// Die Gründe sind nach Art zusammengefasst: der Einzeltext nennt Wörter aus dem Profil und Orte.
func (a *API) vorfilterLesen(w http.ResponseWriter, r *http.Request) {
	gruppen, err := a.Store.VorfilterGruppen(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	s := vorfilterStand{Gruende: []vorfilterGrund{}, VorbehaltGruende: []vorfilterGrund{}}
	aus, vorbehalt := map[string]int{}, map[string]int{}
	for _, g := range gruppen {
		switch g.Ergebnis {
		case model.VorfilterAus:
			s.Aus += g.Anzahl
			aus[vorfilter.Art(g.Grund)] += g.Anzahl
		case model.VorfilterVorbehalt:
			s.Vorbehalt += g.Anzahl
			vorbehalt[vorfilter.Art(g.Grund)] += g.Anzahl
		default:
			s.Ok += g.Anzahl
		}
	}
	s.Gruende, s.VorbehaltGruende = nachAnzahl(aus), nachAnzahl(vorbehalt)
	json200(w, http.StatusOK, s)
}

// nachAnzahl macht aus Zählern je Art eine Liste, häufigste zuerst, bei Gleichstand nach Art.
func nachAnzahl(nachArt map[string]int) []vorfilterGrund {
	out := []vorfilterGrund{}
	for art, n := range nachArt {
		out = append(out, vorfilterGrund{Art: art, Anzahl: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Anzahl != out[j].Anzahl {
			return out[i].Anzahl > out[j].Anzahl
		}
		return out[i].Art < out[j].Art
	})
	return out
}
