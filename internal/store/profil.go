package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ProfilVersion ist ein Stand des strukturierten Profils. JSON ist der Inhalt; die
// Prüfung der Felder gehört in Paket profil, der Store legt nur ab.
type ProfilVersion struct {
	ID       int64 // zugleich die Versionsnummer
	Erstellt time.Time
	Quelle   string // «manuell» oder «lebenslauf»
	JSON     string
}

// Lebenslauf ist ein hochgeladener Lebenslauf. Datei ist relativ zum Datenordner.
type Lebenslauf struct {
	ID       int64
	Erstellt time.Time
	Typ      string
	Groesse  int
	Datei    string
	Kandidat string // JSON des gelesenen Profils
	Offen    bool   // Unterschiede warten auf eine Entscheidung
}

// ProfilAktuell liefert die neueste Version, oder ErrNichtGefunden, wenn es noch keine gibt.
func (s *Store) ProfilAktuell(ctx context.Context) (ProfilVersion, error) {
	var v ProfilVersion
	var e string
	err := s.db.QueryRowContext(ctx, `SELECT id, erstellt, quelle, json FROM profil_version ORDER BY id DESC LIMIT 1`).
		Scan(&v.ID, &e, &v.Quelle, &v.JSON)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNichtGefunden
	}
	v.Erstellt = zeitLesen(e)
	return v, err
}

// ProfilSpeichern legt eine neue Version an. Frühere bleiben erhalten.
func (s *Store) ProfilSpeichern(ctx context.Context, quelle, jsonText string) (ProfilVersion, error) {
	return profilEinfuegen(ctx, s.db, s.jetzt(), quelle, jsonText)
}

type ausfuehrer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func profilEinfuegen(ctx context.Context, x ausfuehrer, jetzt time.Time, quelle, jsonText string) (ProfilVersion, error) {
	res, err := x.ExecContext(ctx, `INSERT INTO profil_version (erstellt, quelle, json) VALUES (?, ?, ?)`, zeitText(jetzt), quelle, jsonText)
	if err != nil {
		return ProfilVersion{}, err
	}
	id, _ := res.LastInsertId()
	return ProfilVersion{ID: id, Erstellt: jetzt.UTC().Truncate(time.Second), Quelle: quelle, JSON: jsonText}, nil
}

// LebenslaufAnlegen speichert einen Lebenslauf. Ein früherer, noch offener
// gilt damit als erledigt: nur der neueste wartet auf eine Entscheidung.
func (s *Store) LebenslaufAnlegen(ctx context.Context, typ string, groesse int, datei, kandidat string, offen bool) (Lebenslauf, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Lebenslauf{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE lebenslauf SET offen = 0 WHERE offen = 1`); err != nil {
		return Lebenslauf{}, err
	}
	jetzt := s.jetzt()
	res, err := tx.ExecContext(ctx, `INSERT INTO lebenslauf (erstellt, typ, groesse, datei, kandidat, offen) VALUES (?, ?, ?, ?, ?, ?)`,
		zeitText(jetzt), typ, groesse, datei, kandidat, boolInt(offen))
	if err != nil {
		return Lebenslauf{}, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return Lebenslauf{}, err
	}
	return Lebenslauf{ID: id, Erstellt: jetzt.UTC().Truncate(time.Second), Typ: typ, Groesse: groesse, Datei: datei, Kandidat: kandidat, Offen: offen}, nil
}

// LebenslaufNeuester liefert den zuletzt hochgeladenen, oder ErrNichtGefunden.
func (s *Store) LebenslaufNeuester(ctx context.Context) (Lebenslauf, error) {
	var l Lebenslauf
	var e string
	var offen int
	err := s.db.QueryRowContext(ctx, `SELECT id, erstellt, typ, groesse, datei, kandidat, offen FROM lebenslauf ORDER BY id DESC LIMIT 1`).
		Scan(&l.ID, &e, &l.Typ, &l.Groesse, &l.Datei, &l.Kandidat, &offen)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNichtGefunden
	}
	l.Erstellt, l.Offen = zeitLesen(e), offen == 1
	return l, err
}

// LebenslaufErledigen schliesst die Entscheidung ab, ohne etwas zu übernehmen.
// jsonText != "" legt dabei in derselben Transaktion eine neue Profilversion an.
// ErrNichtGefunden, wenn der Lebenslauf fehlt oder schon erledigt ist.
func (s *Store) LebenslaufErledigen(ctx context.Context, id int64, jsonText string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE lebenslauf SET offen = 0 WHERE id = ? AND offen = 1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNichtGefunden
	}
	if jsonText != "" {
		if _, err := profilEinfuegen(ctx, tx, s.jetzt(), "lebenslauf", jsonText); err != nil {
			return err
		}
	}
	return tx.Commit()
}
