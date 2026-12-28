package entdecken

import (
	"slices"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

// textReihenfolge: passende Titel zuerst. Aussortiertes fällt weg, ausser der Grund war nur der
// Titel: dort kann der Text noch ein Stichwort nennen, es kommt zuletzt dran.
func textReihenfolge(jobs []model.Job, passt func(model.Job) bool) []model.Job {
	rang := func(j model.Job) int {
		switch {
		case j.Vorfilter == model.VorfilterAus:
			return 2
		case passt != nil && passt(j):
			return 0
		}
		return 1
	}
	jobs = slices.DeleteFunc(jobs, func(j model.Job) bool {
		return j.Vorfilter == model.VorfilterAus && vorfilter.Art(j.VorfilterGrund) != vorfilter.ArtTitelProfil
	})
	slices.SortStableFunc(jobs, func(a, b model.Job) int { return rang(a) - rang(b) })
	return jobs
}
