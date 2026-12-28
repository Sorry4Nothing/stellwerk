package angaben

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Datei ist eine hochgeladene Datei.
type Datei struct {
	Name   string
	Inhalt []byte
}

const nurDiese = "nur " + DateiLebenslauf + ", " + DateiBrief + " und " + DateiFoto + " sind erlaubt"

// Einlesen prüft hochgeladene Dateien: einzeln oder ein ZIP. Gesetzt sind danach nur die gelieferten Teile.
func Einlesen(dateien []Datei) (Angaben, error) {
	if len(dateien) == 0 {
		return Angaben{}, ungueltig("Keine Datei ausgewählt")
	}
	if len(dateien) == 1 && istZip(dateien[0]) {
		var err error
		if dateien, err = auspacken(dateien[0].Inhalt); err != nil {
			return Angaben{}, err
		}
	}
	var a Angaben
	var felder []string
	gesehen := map[string]bool{}
	for _, d := range dateien {
		if gesehen[d.Name] {
			felder = append(felder, "Eine Datei kommt mehrmals vor")
			continue
		}
		gesehen[d.Name] = true
		var err error
		switch d.Name {
		case DateiLebenslauf:
			a.Lebenslauf, err = LebenslaufLesen(d.Inhalt)
		case DateiBrief:
			a.Brief, err = BriefLesen(d.Inhalt)
		case DateiFoto:
			a.Foto, err = d.Inhalt, pruefenFoto(d.Inhalt)
		default:
			err = ungueltig("Unbekannte Datei: " + nurDiese + ", oder ein ZIP allein")
		}
		var u Ungueltig
		if errors.As(err, &u) {
			felder = append(felder, u.Felder...)
		}
	}
	if len(felder) > 0 {
		return Angaben{}, ungueltig(felder...)
	}
	return a, nil
}

func istZip(d Datei) bool {
	return strings.HasSuffix(strings.ToLower(d.Name), ".zip") || bytes.HasPrefix(d.Inhalt, []byte("PK\x03\x04"))
}

// auspacken liest das ZIP nur im Speicher. Die Grössen im Kopf zählen nicht, begrenzt wird beim Lesen. Mit
// höchstens drei verschiedenen Namen bleibt auch die Summe unter 8 MB.
func auspacken(roh []byte) ([]Datei, error) {
	if len(roh) > maxZip {
		return nil, ungueltig(fmt.Sprintf("ZIP: grösser als %d MB", maxZip>>20))
	}
	z, err := zip.NewReader(bytes.NewReader(roh), int64(len(roh)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // unsichere Pfade fallen unten beim Namen durch
		return nil, ungueltig("ZIP: beschädigt oder kein ZIP")
	}
	if len(z.File) == 0 {
		return nil, ungueltig("ZIP: leer")
	}
	grenzen := map[string]int{DateiLebenslauf: maxJSON, DateiBrief: maxJSON, DateiFoto: maxFoto}
	gesehen := map[string]bool{}
	for _, f := range z.File {
		switch {
		case grenzen[f.Name] == 0:
			return nil, ungueltig("ZIP: " + nurDiese + ", ohne Ordner")
		case gesehen[f.Name]:
			return nil, ungueltig("ZIP: " + f.Name + " kommt mehrmals vor")
		case !f.Mode().IsRegular():
			return nil, ungueltig("ZIP: " + f.Name + " ist keine gewöhnliche Datei")
		}
		gesehen[f.Name] = true
	}
	var out []Datei
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, ungueltig("ZIP: " + f.Name + " ist nicht lesbar")
		}
		inhalt, err := io.ReadAll(io.LimitReader(r, int64(grenzen[f.Name])+1))
		r.Close()
		if len(inhalt) > grenzen[f.Name] {
			return nil, ungueltig(fmt.Sprintf("%s: grösser als %d KB", f.Name, grenzen[f.Name]>>10))
		}
		if err != nil {
			return nil, ungueltig("ZIP: " + f.Name + " ist nicht lesbar")
		}
		out = append(out, Datei{Name: f.Name, Inhalt: inhalt})
	}
	return out, nil
}
