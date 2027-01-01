package api

import (
	"net/http"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// NachfassenNachTagen: so lange nach «beworben» ohne Antwort kommt der Hinweis.
const NachfassenNachTagen = 10

// bewerbungsStatus sind die Stufen nach «gefunden», ohne «passt nicht». Dazu kommen gefundene Stellen mit Dossier-Text.
var bewerbungsStatus = []model.Status{
	model.StatusDossierBereit, model.StatusBeworben, model.StatusAntwort,
	model.StatusGespraech, model.StatusZusage, model.StatusAbsage,
}

// bewerbung ist eine Stelle im Bewerbungsablauf, dazu der Nachfass-Hinweis und ob es ein Gespräch gab.
type bewerbung struct {
	model.Job
	Nachfassen        bool               `json:"nachfassen"`
	TageSeitBewerbung int                `json:"tage_seit_bewerbung"` // 0, solange nicht beworben
	GespraechGehabt   bool               `json:"gespraech_gehabt"`    // auch nach einer Absage
	Versand           *model.VersandKurz `json:"versand"`             // null = nichts zu verschicken
}

func (a *API) bewerbungen(w http.ResponseWriter, r *http.Request) {
	jobs, err := a.Store.Jobs(r.Context(), store.JobFilter{Status: bewerbungsStatus})
	if err != nil {
		a.intern(w, r, err)
		return
	}
	// «Vorgemerkt»: ein Dossier-Text liegt vor, Word und PDF sind noch nicht erzeugt (Status bleibt «gefunden»).
	vorgemerkt, err := a.Store.Jobs(r.Context(), store.JobFilter{Status: []model.Status{model.StatusGefunden}, MitDossier: true})
	if err != nil {
		a.intern(w, r, err)
		return
	}
	jobs = append(jobs, vorgemerkt...)
	var staende map[int64]model.VersandKurz
	if a.Versand != nil {
		if staende, err = a.Versand.Kurz(r.Context(), jobs); err != nil {
			a.intern(w, r, err)
			return
		}
	}
	gespraech, err := a.Store.GespraechGehabt(r.Context())
	if err != nil {
		a.intern(w, r, err)
		return
	}
	jetzt := a.Jetzt()
	out := make([]bewerbung, 0, len(jobs))
	for _, j := range jobs {
		b := bewerbung{Job: j, GespraechGehabt: gespraech[j.ID]}
		if j.BeworbenAm != nil {
			b.TageSeitBewerbung = int(jetzt.Sub(*j.BeworbenAm).Hours() / 24)
			b.Nachfassen = j.Status == model.StatusBeworben && j.AntwortAm == nil && b.TageSeitBewerbung >= NachfassenNachTagen
		}
		if k, ok := staende[j.ID]; ok {
			b.Versand = &k
		}
		out = append(out, b)
	}
	json200(w, http.StatusOK, out)
}
