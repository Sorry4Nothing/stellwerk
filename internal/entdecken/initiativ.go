package entdecken

import (
	"context"
	"log/slog"
	"slices"

	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/jobseite"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// InitiativSpeicher ist, was Initiativ von der Datenbank braucht (store.Store).
type InitiativSpeicher interface {
	InitiativSpeichern(ctx context.Context, i model.Initiativ) error
	FirmaZuHost(ctx context.Context, host string) (ort string, it bool, err error)
	Job(ctx context.Context, id int64) (model.Job, error)
}

// Initiativ führt die Liste «Initiativ möglich»: Firmen, die zu Initiativbewerbungen einladen und
// IT-Firmen sind oder Entwickler-Bereiche nennen. Andere Firmen kommen nicht hinein.
type Initiativ struct {
	Speicher InitiativSpeicher
	Log      *slog.Logger
}

// Melden nimmt eine Einladung auf, die der Firmen-Adapter auf einer Karriereseite fand.
func (i *Initiativ) Melden(ctx context.Context, e firmen.Einladung) {
	i.aufnehmen(ctx, model.Initiativ{Firma: e.Firma, URL: e.Karriereseite, Kontakt: e.Kontakt}, e.Entwickler)
}

// AusStelle nimmt eine gespeicherte Seite auf, die der Vorfilter neu als «Keine ausgeschriebene Stelle» einstuft.
func (i *Initiativ) AusStelle(ctx context.Context, j model.Job) {
	j, err := i.Speicher.Job(ctx, j.ID)
	if err != nil {
		i.Log.Error("Initiativ: Stelle lesen", "fehler", err)
		return
	}
	k := slices.IndexFunc(j.Fundorte, func(f model.Fundort) bool { return f.URL != "" })
	if k < 0 || !(jobseite.Offen(j.Text) || jobseite.IstInitiativ(j.Titel, j.Fundorte[k].URL)) {
		return
	}
	i.aufnehmen(ctx, model.Initiativ{Firma: j.Firma, Ort: j.Ort, URL: j.Fundorte[k].URL, Kontakt: jobseite.Mail(j.Text)},
		jobseite.NenntEntwickler(j.Titel+"\n"+j.Text))
}

func (i *Initiativ) aufnehmen(ctx context.Context, n model.Initiativ, entwickler bool) {
	ort, it, err := i.Speicher.FirmaZuHost(ctx, hostSchluessel(n.URL))
	if err != nil {
		i.Log.Error("Initiativ: Firma lesen", "fehler", err)
		return
	}
	if n.Firma == "" || !(entwickler || it || istITFirma(nil, n.Firma)) {
		return
	}
	if n.Ort == "" {
		n.Ort = ort
	}
	if err := i.Speicher.InitiativSpeichern(ctx, n); err != nil && ctx.Err() == nil {
		i.Log.Error("Initiativ speichern", "firma", n.Firma, "fehler", err)
	}
}
