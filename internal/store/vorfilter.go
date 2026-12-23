package store

import (
	"context"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// VorfilterGruppe sind die Stellen im Status «gefunden» mit gleichem Ergebnis und gleichem Grundtext.
type VorfilterGruppe struct {
	Ergebnis string
	Grund    string
	Anzahl   int
}

// VorfilterGruppen zählt die Stellen im Status «gefunden» nach Vorfilter-Ergebnis und Grund.
// Stellen, die der Vorfilter noch nicht gesehen hat, fehlen. Gruppiert wird nach dem Text,
// die Art des Grundes bestimmt der Aufrufer.
func (s *Store) VorfilterGruppen(ctx context.Context) ([]VorfilterGruppe, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT vorfilter, vorfilter_grund, COUNT(*) FROM job
		WHERE status = ? AND vorfilter IN (?, ?, ?) GROUP BY vorfilter, vorfilter_grund`,
		string(model.StatusGefunden), model.VorfilterOK, model.VorfilterVorbehalt, model.VorfilterAus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VorfilterGruppe
	for rows.Next() {
		var g VorfilterGruppe
		if err := rows.Scan(&g.Ergebnis, &g.Grund, &g.Anzahl); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
