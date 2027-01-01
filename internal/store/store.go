// Paket store ist der einzige Ort, der SQL spricht. Alle anderen Pakete
// arbeiten mit den Typen aus model. SQL steht immer mit Platzhaltern (?),
// nie mit zusammengeklebten Texten (SR-21).
package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrNichtGefunden kommt, wenn es den gesuchten Eintrag nicht gibt.
var ErrNichtGefunden = errors.New("nicht gefunden")

// Store kapselt die Datenbank.
type Store struct {
	db    *sql.DB
	jetzt func() time.Time // in Tests ersetzbar
}

// New erstellt einen Store auf einer geöffneten Datenbank (siehe package db).
func New(d *sql.DB) *Store {
	return NewMitUhr(d, time.Now)
}

// NewMitUhr nimmt die Zeit von jetzt statt von der Systemuhr. Für Tests anderer Pakete mit fester Uhr.
func NewMitUhr(d *sql.DB, jetzt func() time.Time) *Store {
	return &Store{db: d, jetzt: func() time.Time { return jetzt().UTC() }}
}

// Zeiten liegen als RFC-3339-Text in der Datenbank.
func zeitText(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func zeitLesen(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func zeitZeiger(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t := zeitLesen(s.String)
	return &t
}

func nullZeit(t *time.Time) any {
	if t == nil {
		return nil
	}
	return zeitText(*t)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// scanner ist, was *sql.Row und *sql.Rows gemeinsam können.
type scanner interface{ Scan(dest ...any) error }
