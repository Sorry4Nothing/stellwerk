package firmen

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Firma ist ein Eintrag aus firmen.yaml.
type Firma struct {
	Name          string `yaml:"name"`
	Ort           string `yaml:"ort"`
	Karriereseite string `yaml:"karriereseite"`
}

// Quelle liefert, was der Scheduler für store.QuelleAnlegen braucht:
// Name und Adresse der Karriereseite (Art ist immer model.ArtFirma).
func (f Firma) Quelle() (name, adresse string) {
	return f.Name, f.Karriereseite
}

type datei struct {
	Firmen []Firma `yaml:"firmen"`
}

// Laden liest firmen.yaml und prüft jeden Eintrag. Unbekannte Felder sind ein
// Fehler, damit Tippfehler auffallen.
func Laden(pfad string) ([]Firma, error) {
	roh, err := os.ReadFile(pfad)
	if err != nil {
		return nil, err
	}
	var d datei
	dec := yaml.NewDecoder(bytes.NewReader(roh))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("%s: %w", pfad, err)
	}
	for i := range d.Firmen {
		f := &d.Firmen[i]
		f.Name, f.Ort, f.Karriereseite = strings.TrimSpace(f.Name), strings.TrimSpace(f.Ort), strings.TrimSpace(f.Karriereseite)
		if err := f.pruefen(); err != nil {
			return nil, fmt.Errorf("%s: Eintrag %d: %w", pfad, i+1, err)
		}
	}
	return d.Firmen, nil
}

func (f Firma) pruefen() error {
	if f.Name == "" {
		return errors.New("name fehlt")
	}
	u, err := url.Parse(f.Karriereseite)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("karriereseite von %q muss eine http(s)-Adresse sein", f.Name)
	}
	return nil
}
