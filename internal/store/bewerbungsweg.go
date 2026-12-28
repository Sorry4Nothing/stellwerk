package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// ErrWegUngueltig sagt: der Bewerbungsweg passt nicht zu seiner Art oder zeigt auf ein gesperrtes Portal.
var ErrWegUngueltig = errors.New("Bewerbungsweg ungültig")

// BewerbungswegLesen liefert den Bewerbungsweg einer Stelle. Art "" heisst: noch unbekannt.
func (s *Store) BewerbungswegLesen(ctx context.Context, jobID int64) (model.Bewerbungsweg, error) {
	var w model.Bewerbungsweg
	err := s.db.QueryRowContext(ctx, `SELECT weg_art, weg_adresse, weg_fundstelle, weg_aus_inserat FROM job WHERE id = ?`, jobID).
		Scan(&w.Art, &w.Adresse, &w.Fundstelle, &w.AusInserat)
	if errors.Is(err, sql.ErrNoRows) {
		return w, ErrNichtGefunden
	}
	return w, err
}

// BewerbungswegSetzen schreibt, was der Nutzer angibt oder bestätigt. Es ersetzt jede frühere Angabe,
// und die Automatik ändert eine so gesetzte Adresse nie mehr. Mit Art "" ist der Weg wieder offen.
func (s *Store) BewerbungswegSetzen(ctx context.Context, jobID int64, w model.Bewerbungsweg) error {
	if err := wegPruefen(w); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE job SET weg_art = ?, weg_adresse = ?, weg_fundstelle = ?, weg_aus_inserat = ?, weg_fest = ? WHERE id = ?`,
		w.Art, w.Adresse, w.Fundstelle, boolInt(w.AusInserat), boolInt(w.Adresse != ""), jobID)
	return gefunden(res, err)
}

// BewerbungswegVorschlagen trägt ein, was Stellwerk selbst gefunden hat. Nur eine stärkere Angabe
// ersetzt eine vorhandene (siehe wegUebernehmen).
func (s *Store) BewerbungswegVorschlagen(ctx context.Context, jobID int64, w model.Bewerbungsweg) error {
	return wegUebernehmen(ctx, s.db, jobID, w)
}

// WegeAusTextNachtragen bestimmt den Weg offener Stellen, in deren gespeichertem Text eine eindeutige
// Mail-Adresse steht. Ruft nichts ab. Gibt zurück, wie viele Stellen einen Vorschlag bekamen.
func (s *Store) WegeAusTextNachtragen(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, text, text_rang FROM job
		WHERE text LIKE '%@%' AND weg_art IN ('', 'keiner') AND weg_fest = 0 AND abgelaufen = 0 AND status IN ('gefunden', 'dossier_bereit')`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	neu := map[int64]model.Bewerbungsweg{}
	for rows.Next() {
		var id int64
		var text string
		var rang int
		if err := rows.Scan(&id, &text, &rang); err != nil {
			return 0, err
		}
		if mail, _ := model.BewerbungsMail(text); mail != "" {
			// Rang 1 ist eine Zusammenfassung oder von aussen eingetragen: kein Beleg für das Inserat selbst.
			w := model.Bewerbungsweg{Art: model.WegMail, Adresse: mail, Fundstelle: model.FundstelleInserat, AusInserat: true}
			if rang <= model.TextRangZusammenfassung {
				w.Fundstelle, w.AusInserat = "Gespeicherter Text, nicht das Original", false
			}
			neu[id] = w
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close() // die Datenbank hat nur eine Verbindung
	for id, w := range neu {
		if err := wegUebernehmen(ctx, s.db, id, w); err != nil {
			return 0, err
		}
	}
	return len(neu), nil
}

// wegUebernehmen ist die eine Regel für gefundene Wege: Sie füllen einen leeren Weg, ersetzen «keiner», und was
// im Inserat steht, ersetzt eine allgemeine Adresse. Eine Angabe aus dem Inserat weicht nur einer neueren von
// derselben Seite, oder wenn sie bloss aus dem gespeicherten Text stammt: sonst wechselte sie zwischen zwei
// Fundorten hin und her. Gesetztes vom Nutzer und Stellen ab «beworben» bleiben unverändert.
func wegUebernehmen(ctx context.Context, db ausfuehrer, jobID int64, w model.Bewerbungsweg) error {
	if w.Art == "" {
		return nil
	}
	if err := wegPruefen(w); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE job SET weg_art = ?1, weg_adresse = ?2, weg_fundstelle = ?3, weg_aus_inserat = ?4
		WHERE id = ?5 AND weg_fest = 0 AND status IN ('gefunden', 'dossier_bereit')
		  AND (weg_art = '' OR (weg_art = 'keiner' AND ?1 != 'keiner')
		       OR (?4 = 1 AND (weg_aus_inserat = 0 OR weg_fundstelle IN (?3, ?6))))`,
		w.Art, w.Adresse, w.Fundstelle, boolInt(w.AusInserat), jobID, model.FundstelleInserat)
	return err
}

func wegPruefen(w model.Bewerbungsweg) error {
	switch w.Art {
	case "", model.WegKeiner:
		if w.Adresse != "" || w.AusInserat {
			return fmt.Errorf("%w: ohne Weg keine Adresse", ErrWegUngueltig)
		}
	case model.WegMail:
		if !model.MailGueltig(w.Adresse) {
			return fmt.Errorf("%w: keine gültige Mail-Adresse", ErrWegUngueltig)
		}
	case model.WegFormular:
		u, err := url.Parse(w.Adresse)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(w.Adresse, " \r\n\t") {
			return fmt.Errorf("%w: das Formular braucht eine https-Adresse", ErrWegUngueltig)
		}
		if model.PortalHostGesperrt(u.Hostname()) {
			return fmt.Errorf("%w: dieses Portal erlaubt keine Automatik", ErrWegUngueltig)
		}
	default:
		return fmt.Errorf("%w: unbekannte Art %q", ErrWegUngueltig, w.Art)
	}
	return nil
}
