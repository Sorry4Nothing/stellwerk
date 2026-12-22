// Paket backup sichert die SQLite-Datei täglich. Die Sicherung läuft im Programm
// selbst, damit sie auch ohne Cron im Container funktioniert.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Einmal schreibt eine konsistente Kopie der Datenbank nach ordner/stellwerk-JJJJMMTT.db
// und löscht ältere Sicherungen, so dass höchstens `behalten` übrig bleiben.
//
// «VACUUM INTO» ist die richtige Art: es kopiert einen gültigen Stand, auch wenn
// gerade geschrieben wird. Das blosse Kopieren der Datei könnte mitten in einer
// Änderung geschehen.
func Einmal(ctx context.Context, d *sql.DB, ordner string, jetzt time.Time, behalten int) (string, error) {
	if err := os.MkdirAll(ordner, 0o700); err != nil {
		return "", err
	}
	ziel := filepath.Join(ordner, "stellwerk-"+jetzt.Format("20060102")+".db")
	// VACUUM INTO scheitert, wenn die Zieldatei existiert (z. B. zweite Sicherung am selben Tag).
	if err := os.Remove(ziel); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	// Der Pfad kommt aus der Konfiguration, nie vom Client; VACUUM INTO nimmt ihn als Parameter.
	if _, err := d.ExecContext(ctx, `VACUUM INTO ?`, ziel); err != nil {
		return "", fmt.Errorf("sicherung: %w", err)
	}
	return ziel, aufraeumen(ordner, behalten)
}

// aufraeumen behält die neuesten `behalten` Sicherungen (Dateiname enthält das Datum).
func aufraeumen(ordner string, behalten int) error {
	eintraege, err := os.ReadDir(ordner)
	if err != nil {
		return err
	}
	var namen []string
	for _, e := range eintraege {
		if n := e.Name(); strings.HasPrefix(n, "stellwerk-") && strings.HasSuffix(n, ".db") {
			namen = append(namen, n)
		}
	}
	sort.Strings(namen)
	for len(namen) > behalten {
		if err := os.Remove(filepath.Join(ordner, namen[0])); err != nil {
			return err
		}
		namen = namen[1:]
	}
	return nil
}

// Taeglich sichert jeden Tag um 03:30 (in ort), bis ctx endet. In einer Goroutine aufrufen.
func Taeglich(ctx context.Context, d *sql.DB, ordner string, behalten int, ort *time.Location, log *slog.Logger) {
	for {
		jetzt := time.Now().In(ort)
		naechste := time.Date(jetzt.Year(), jetzt.Month(), jetzt.Day(), 3, 30, 0, 0, ort)
		if !naechste.After(jetzt) {
			naechste = time.Date(jetzt.Year(), jetzt.Month(), jetzt.Day()+1, 3, 30, 0, 0, ort)
		}
		t := time.NewTimer(time.Until(naechste))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			if p, err := Einmal(ctx, d, ordner, time.Now().In(ort), behalten); err != nil {
				log.Error("Sicherung fehlgeschlagen", "fehler", err)
			} else {
				log.Info("Sicherung geschrieben", "datei", filepath.Base(p))
			}
		}
	}
}
