package entdecken

import (
	"slices"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// textReihenfolge: passende Titel zuerst. Aussortiertes fällt weg, ausser der Grund war nur der
// Titel: dort kann der Text noch ein Stichwort nennen, es kommt zuletzt dran.
func textReihenfolge(jobs []model.Job, passt func(model.Job) bool) []model.Job {
	rang := map[int64]int{} // einmal je Stelle: passt liest die Regeln aus der Datenbank
	aus := jobs[:0]
	for _, j := range jobs {
		switch {
		case j.Vorfilter == model.VorfilterAus && vorfilter.Art(j.VorfilterGrund) != vorfilter.ArtTitelProfil:
			continue
		case j.Vorfilter == model.VorfilterAus:
			rang[j.ID] = 2
		case passt == nil || !passt(j):
			rang[j.ID] = 1
		}
		aus = append(aus, j)
	}
	slices.SortStableFunc(aus, func(a, b model.Job) int { return rang[a.ID] - rang[b.ID] })
	return aus
}
