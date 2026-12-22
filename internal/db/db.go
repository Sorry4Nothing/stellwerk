// Paket db öffnet die SQLite-Datei und führt die Migrationen aus.
// Der Treiber modernc.org/sqlite ist reines Go (ohne CGO).
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationen embed.FS

// Oeffnen öffnet die Datenbank (oder legt sie an) und migriert sie.
// Für Tests: pfad ":memory:" geht nicht sauber mit mehreren Verbindungen,
// darum nehmen Tests eine Datei in t.TempDir().
func Oeffnen(ctx context.Context, pfad string) (*sql.DB, error) {
	// Der Ordner der Datenbankdatei muss existieren, sonst scheitert SQLite mit «unable to open».
	if err := os.MkdirAll(filepath.Dir(pfad), 0o750); err != nil {
		return nil, fmt.Errorf("db-Ordner anlegen: %w", err)
	}
	// Die Optionen stehen in der URL, damit sie für jede Verbindung gelten.
	dsn := "file:" + pfad + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db öffnen: %w", err)
	}
	// SQLite schreibt nur mit einer Verbindung gleichzeitig. Eine Verbindung
	// vermeidet «database is locked» und genügt für diese Last.
	d.SetMaxOpenConns(1)
	if err := d.PingContext(ctx); err != nil {
		d.Close()
		return nil, fmt.Errorf("db erreichen: %w", err)
	}
	if err := migrieren(ctx, d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// migrieren führt jede noch nicht eingespielte Datei aus migrations/ aus,
// in alphabetischer Reihenfolge, je in einer Transaktion.
func migrieren(ctx context.Context, d *sql.DB) error {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migration (name TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("migrationstabelle: %w", err)
	}
	dateien, err := migrationen.ReadDir("migrations")
	if err != nil {
		return err
	}
	namen := make([]string, 0, len(dateien))
	for _, f := range dateien {
		if strings.HasSuffix(f.Name(), ".sql") {
			namen = append(namen, f.Name())
		}
	}
	sort.Strings(namen)

	for _, name := range namen {
		var schon int
		if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration WHERE name = ?`, name).Scan(&schon); err != nil {
			return err
		}
		if schon > 0 {
			continue
		}
		sqlText, err := migrationen.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(sqlText)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (name) VALUES (?)`, name); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
