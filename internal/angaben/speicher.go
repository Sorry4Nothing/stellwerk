package angaben

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrVeraltet: seit dem Laden gibt es eine neuere Fassung.
	ErrVeraltet = errors.New("Die Angaben wurden inzwischen geändert")
	// ErrNichtGefunden: diese Fassung gibt es nicht.
	ErrNichtGefunden = errors.New("Diese Fassung der Angaben gibt es nicht")
)

const (
	dateiFassung = "fassung.json" // Zeitpunkt der Fassung
	zwischenName = "tmp-"
	zwischenAlt  = time.Hour // so alte Zwischenordner stammen von einem Absturz
)

// Speicher verwahrt die Angaben, je Fassung ein Ordner: angaben/000001, angaben/000002 usw.
// Ein Ordner wird nach dem Anlegen nie mehr geändert.
type Speicher struct {
	ordner string
	mu     sync.Mutex
}

// NeuerSpeicher legt in <datenOrdner>/angaben ab. Der Ordner entsteht beim ersten Speichern.
func NeuerSpeicher(datenOrdner string) *Speicher {
	return &Speicher{ordner: filepath.Join(datenOrdner, "angaben")}
}

// Aktuell liefert die neueste Fassung, oder Version 0, wenn noch nichts da ist.
func (s *Speicher) Aktuell() (Angaben, error) {
	n, err := s.neueste()
	if err != nil || n == 0 {
		return Angaben{}, err
	}
	return s.Version(n)
}

func (s *Speicher) neueste() (int, error) {
	eintraege, err := os.ReadDir(s.ordner)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	hoechste := 0
	for _, e := range eintraege {
		if n, err := strconv.Atoi(e.Name()); err == nil && e.IsDir() && e.Name() == ordnerName(n) {
			hoechste = max(hoechste, n)
		}
	}
	return hoechste, nil
}

func ordnerName(n int) string { return fmt.Sprintf("%06d", n) }

// Version liest eine bestimmte Fassung.
func (s *Speicher) Version(n int) (Angaben, error) {
	a := Angaben{Version: n}
	ordner := filepath.Join(s.ordner, ordnerName(n))
	var f struct {
		Erstellt time.Time `json:"erstellt"`
	}
	if da, err := jsonDatei(filepath.Join(ordner, dateiFassung), &f); err != nil {
		return Angaben{}, err
	} else if !da {
		return Angaben{}, ErrNichtGefunden
	}
	a.Erstellt = f.Erstellt
	var l Lebenslauf
	if da, err := jsonDatei(filepath.Join(ordner, DateiLebenslauf), &l); err != nil {
		return Angaben{}, err
	} else if da {
		a.Lebenslauf = &l
	}
	var b Brief
	if da, err := jsonDatei(filepath.Join(ordner, DateiBrief), &b); err != nil {
		return Angaben{}, err
	} else if da {
		a.Brief = &b
	}
	foto, err := os.ReadFile(filepath.Join(ordner, DateiFoto))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Angaben{}, err
	}
	a.Foto = foto
	return a, nil
}

func jsonDatei(pfad string, ziel any) (da bool, err error) {
	roh, err := os.ReadFile(pfad)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if json.Unmarshal(roh, ziel) != nil {
		return false, fmt.Errorf("%s ist beschädigt", filepath.Base(pfad)) // ohne den Fehler: er kann Inhalt nennen
	}
	return true, nil
}

// Speichern legt eine neue Fassung an. Teile, die in a fehlen (nil), kommen aus der aktuellen Fassung, damit
// jede Fassung vollständig ist. basis ist die Fassung, von der die Änderung ausgeht; ist sie nicht mehr die
// neueste, kommt ErrVeraltet. -1 heisst ohne Vergleich.
func (s *Speicher) Speichern(basis int, a Angaben) (Angaben, error) {
	if err := pruefenAlle(a); err != nil {
		return Angaben{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.ordner, 0o700); err != nil {
		return Angaben{}, err
	}
	s.aufraeumen()
	for {
		alt, err := s.Aktuell()
		if err != nil && basis < 0 && a.Vollstaendig() { // eine beschädigte Fassung lässt sich durch drei neue Dateien ersetzen
			alt = Angaben{}
			alt.Version, err = s.neueste()
		}
		if err != nil {
			return Angaben{}, err
		}
		if basis >= 0 && basis != alt.Version {
			return Angaben{}, ErrVeraltet
		}
		neu := Angaben{Version: alt.Version + 1, Erstellt: time.Now().UTC(), Lebenslauf: a.Lebenslauf, Brief: a.Brief, Foto: a.Foto}
		if neu.Lebenslauf == nil {
			neu.Lebenslauf = alt.Lebenslauf
		}
		if neu.Brief == nil {
			neu.Brief = alt.Brief
		}
		if len(neu.Foto) == 0 {
			neu.Foto = alt.Foto
		}
		err = s.schreiben(neu)
		if err == nil {
			return neu, nil
		}
		// Ein anderer Prozess war schneller: nochmals mit dessen Fassung als Grundlage.
		if n, lesefehler := s.neueste(); lesefehler != nil || n < neu.Version {
			return Angaben{}, err
		}
	}
}

func pruefenAlle(a Angaben) error {
	if a.Lebenslauf == nil && a.Brief == nil && len(a.Foto) == 0 {
		return ungueltig("Keine Angaben zum Speichern")
	}
	var felder []string
	sammeln := func(err error) {
		var u Ungueltig
		if errors.As(err, &u) {
			felder = append(felder, u.Felder...)
		}
	}
	if a.Lebenslauf != nil {
		sammeln(PruefenLebenslauf(a.Lebenslauf))
	}
	if a.Brief != nil {
		sammeln(PruefenBrief(a.Brief))
	}
	if len(a.Foto) > 0 {
		sammeln(pruefenFoto(a.Foto))
	}
	return ungueltig(felder...)
}

// schreiben füllt einen Zwischenordner und benennt ihn am Schluss um. Gibt es das Ziel schon, scheitert das Umbenennen.
func (s *Speicher) schreiben(a Angaben) error {
	zwischen, err := os.MkdirTemp(s.ordner, zwischenName) // Rechte 0700
	if err != nil {
		return err
	}
	defer os.RemoveAll(zwischen) // nach dem Umbenennen ist er weg
	dateien := map[string][]byte{}
	werte := map[string]any{dateiFassung: map[string]any{"erstellt": a.Erstellt}}
	if a.Lebenslauf != nil {
		werte[DateiLebenslauf] = a.Lebenslauf
	}
	if a.Brief != nil {
		werte[DateiBrief] = a.Brief
	}
	for name, w := range werte {
		if dateien[name], err = json.MarshalIndent(w, "", " "); err != nil {
			return err
		}
	}
	if len(a.Foto) > 0 {
		dateien[DateiFoto] = a.Foto
	}
	for name, inhalt := range dateien {
		if err := dateiSchreiben(filepath.Join(zwischen, name), inhalt); err != nil {
			return err
		}
	}
	if err := os.Rename(zwischen, filepath.Join(s.ordner, ordnerName(a.Version))); err != nil {
		return err
	}
	// Den Namen auf die Platte bringen. Windows kann das für Ordner nicht, dort bleibt es beim Versuch.
	if d, err := os.Open(s.ordner); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

func dateiSchreiben(pfad string, inhalt []byte) error {
	f, err := os.OpenFile(pfad, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(inhalt)
	return errors.Join(err, f.Sync(), f.Close())
}

// aufraeumen löscht Zwischenordner, die ein Absturz hinterlassen hat. Sie enthalten persönliche Daten.
func (s *Speicher) aufraeumen() {
	eintraege, _ := os.ReadDir(s.ordner)
	for _, e := range eintraege {
		if i, err := e.Info(); err == nil && e.IsDir() && strings.HasPrefix(e.Name(), zwischenName) && time.Since(i.ModTime()) > zwischenAlt {
			_ = os.RemoveAll(filepath.Join(s.ordner, e.Name()))
		}
	}
}
