// Paket vorfilter sortiert klar Unpassendes aus. Es ist hier nur der Platzhalter
// aus dem Grundgerüst: Issue «Vorfilter» ersetzt den Inhalt dieser Datei.
package vorfilter

import (
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Neu gibt die Prüffunktion zurück, die die API bei jeder neuen Stelle aufruft.
// Ergebnis ist model.VorfilterOK oder model.VorfilterAus, dazu der Grund.
func Neu(_ config.Vorfilter) func(model.Job) (ergebnis, grund string) {
	return func(model.Job) (string, string) { return model.VorfilterOK, "" }
}
