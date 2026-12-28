package vorfilter

import (
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestOhneText(t *testing.T) {
	c := config.Vorfilter{Stichworte: []string{"Entwickler", "Developer", "React", "Web"}, Regionen: []string{"Musterstadt"}}
	for _, f := range []struct{ titel, ort, text, ergebnis, art string }{
		{"Galenischer Entwickler Pharma", "", "", "aus", ArtTitelProfil},
		{"Maurer", "", "", "aus", ArtTitelProfil},
		{"Business Developer Healthcare", "", "", "aus", ArtTitelProfil},
		{"Lehrperson Informatik", "", "", "aus", ArtTitelProfil},
		{"Detailhandel Fair Trade", "", "", "aus", ArtTitelProfil}, // «AI» nur als ganzes Wort
		{"Glinuxer Meister", "", "", "aus", ArtTitelProfil},
		{"Professional Software Engineer (.NET, Web, AI)", "", "", "ok", ""},
		{"KI Entwickler*in", "", "", "ok", ""},
		{"Entwickler:in Firmware", "", "", "ok", ""},
		{"ABAP Engineer (w/m/d)", "", "", "ok", ""},
		{"Linux Administrator", "", "", "ok", ""},
		{"Full Stack Developer", "", "", "ok", ""},
		{"Entwickler/in (m/w/d) 80-100%", "", "", "ok", ""},
		{"Werde Teil unseres Teams", "", "", "aus", ArtKeineStelle},
		// Mit Text gelten die bisherigen Regeln: neu geprüft, sobald er da ist.
		{"Galenischer Entwickler Pharma", "", "Du arbeitest mit React.", "ok", ""},
		{"Software Engineer, Mexico City (MX)", "", "", "aus", ArtOrt},
		{"Software Engineer London (GB)", "", "", "aus", ArtOrt},
		{"Software Engineer, Hyderabad (TG, IN)", "", "", "aus", ArtOrt},
		{"Software Engineer, Munich (DE)", "", "", "aus", ArtOrt},
		{"Software Engineer, Madrid (M, ES)", "", "React", "aus", ArtOrt},
		{"Software Engineer, Zurich (Zurich, CH) or London (GB)", "", "", "ok", ""},
		{"Software Engineer (IT)", "", "", "ok", ""},
		{"Software Engineer Bern (BE)", "", "", "ok", ""},
		{"Software Supporter (DE/ FR)", "", "", "ok", ""},
		{"Software Engineer London (GB)", "Musterstadt", "", "ok", ""}, // ein genannter Ort geht vor
	} {
		erg, grund := Pruefen(c, model.Job{Titel: f.titel, Ort: f.ort, Text: f.text})
		if erg != f.ergebnis || (f.art != "" && Art(grund) != f.art) {
			t.Errorf("%q: %s «%s», erwartet %s %s", f.titel, erg, grund, f.ergebnis, f.art)
		}
	}
}
