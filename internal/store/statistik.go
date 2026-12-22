package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"
	_ "time/tzdata" // Zeitzonen eingebaut: das Container-Image hat keine

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// MonatsZiel ist das Ziel an Bewerbungen pro Monat. Vorerst fest, nicht einstellbar.
const MonatsZiel = 8

// MinBewerbungen: darunter sagen die Quoten noch wenig.
const MinBewerbungen = 10

// ErrZeitraum kommt bei einem Zeitraum, der nicht monat, 30, 90 oder alle ist.
var ErrZeitraum = errors.New("ungültiger Zeitraum")

// Zeiträume der Statistik.
const (
	Zeitraum30   = "30"
	Zeitraum90   = "90"
	ZeitraumAlle = "alle"
	// ZeitraumMonat: seit dem Ersten des laufenden Monats (Schweizer Zeit).
	ZeitraumMonat = "monat"
)

// ZeitraumGueltig sagt, ob z ein bekannter Zeitraum ist.
func ZeitraumGueltig(z string) bool {
	_, ok := ZeitraumTage(z)
	return ok || z == ZeitraumMonat
}

// zeitraumBeginn ist der Anfang des Zeitraums. Die Nullzeit heisst «alles».
func zeitraumBeginn(z string, jetzt time.Time, loc *time.Location) time.Time {
	if z == ZeitraumMonat {
		return monatsStart(jetzt, loc)
	}
	if tage, _ := ZeitraumTage(z); tage > 0 {
		return jetzt.Add(-time.Duration(tage) * 24 * time.Hour)
	}
	return time.Time{}
}

// ZeitraumTage übersetzt den Zeitraum in Tage (0 = alles). ok ist false bei
// jedem anderen Wert: der Client darf nichts anderes einschleusen.
func ZeitraumTage(z string) (tage int, ok bool) {
	switch z {
	case Zeitraum30:
		return 30, true
	case Zeitraum90:
		return 90, true
	case ZeitraumAlle:
		return 0, true
	}
	return 0, false
}

// zuerich ist die Zeitzone für Tage, Wochen und Monate. Eine Woche beginnt am
// Montag, ein Tag um Mitternacht Schweizer Zeit (auch am Tag der Zeitumstellung).
var zuerich = func() *time.Location {
	l, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return time.UTC
	}
	return l
}()

// BewerbungsZeile ist eine abgeschickte Bewerbung, wie sie die Datenbank liefert:
// die Rohdaten, noch ohne Entscheid, was als Datum eines Schritts gilt.
type BewerbungsZeile struct {
	JobID  int64
	Firma  string
	Status model.Status
	// Match und Quelle zum Zeitpunkt der Bewerbung. QuelleArt nil = nicht festgehalten, "" = von Hand.
	Match       *int
	QuelleArt   *string
	QuelleName  string
	BeworbenAm  *time.Time // von Hand oder beim Statuswechsel gesetzt
	AntwortAm   *time.Time
	GespraechAm *time.Time // Termin des Gesprächs
	// Erster Eintrag im Verlauf mit diesem Status.
	VerlaufBeworben, VerlaufAntwort, VerlaufGespraech, VerlaufZusage, VerlaufAbsage *time.Time
}

// Quote ist ein Anteil. Prozent ist nil, solange es nichts zu teilen gibt (von = 0).
type Quote struct {
	Anzahl  int  `json:"anzahl"`
	Von     int  `json:"von"`
	Prozent *int `json:"prozent"`
}

// Gruppe ist eine Quote mit Namen (Match-Band oder Quelle).
type Gruppe struct {
	Name string `json:"name"`
	Quote
}

// StandZeile sagt, wie viele Bewerbungen gerade in einem Stand sind.
type StandZeile struct {
	Schluessel string `json:"schluessel"` // wartet, antwort, gespraech, zusage, absage, beendet
	Name       string `json:"name"`
	Anzahl     int    `json:"anzahl"`
}

// Dauer bis zur Antwort in ganzen Kalendertagen. Ohne Antwort sind die Zahlen nil.
type Dauer struct {
	Anzahl     int      `json:"anzahl"`
	MedianTage *float64 `json:"median_tage"`
	MinTage    *int     `json:"min_tage"`
	MaxTage    *int     `json:"max_tage"`
}

// Zaehler zählt Bewerbungen in einer Woche (Start = Montag) oder einem Monat (Start = Monatserster).
type Zaehler struct {
	Start  string `json:"start"` // 2027-03-29
	Anzahl int    `json:"anzahl"`
}

// MonatsStand: Bewerbungen im laufenden Monat gegen das Ziel, unabhängig vom Zeitraum.
type MonatsStand struct {
	Monat  string `json:"monat"` // 2027-03
	Anzahl int    `json:"anzahl"`
	Ziel   int    `json:"ziel"`
}

// GespraechEintrag ist eine Bewerbung, die zu einem Gespräch geführt hat.
type GespraechEintrag struct {
	JobID int64   `json:"job_id"`
	Firma string  `json:"firma"`
	Datum *string `json:"datum"`
}

// Statistik ist die Antwort von GET /stats.
type Statistik struct {
	Zeitraum       string             `json:"zeitraum"`
	Gefunden       int                `json:"gefunden"` // neue Stellen im Zeitraum
	Dossiers       int                `json:"dossiers"` // Stellen mit Dossier im Zeitraum
	Beworben       int                `json:"beworben"` // abgeschickte Bewerbungen im Zeitraum
	MinBewerbungen int                `json:"min_bewerbungen"`
	WenigDaten     bool               `json:"wenig_daten"` // Beworben < MinBewerbungen
	Antwort        Quote              `json:"antwort"`
	Gespraech      Quote              `json:"gespraech"`
	Zusage         Quote              `json:"zusage"`
	Stand          []StandZeile       `json:"stand"`
	Antwortdauer   Dauer              `json:"antwortdauer"`
	NachMatch      []Gruppe           `json:"nach_match"`
	NachQuelle     []Gruppe           `json:"nach_quelle"`
	ProWoche       []Zaehler          `json:"pro_woche"`
	ProMonat       []Zaehler          `json:"pro_monat"`
	Monat          MonatsStand        `json:"monat"`
	Gespraeche     []GespraechEintrag `json:"gespraeche"`
}

// bewerbung ist eine Zeile, nachdem entschieden ist, was als Datum und Erreichtes gilt.
type bewerbung struct {
	BewerbungsZeile
	beworben                            time.Time
	antwortDatum, gespraechDatum        *time.Time
	hatAntwort, hatGespraech, hatZusage bool
}

func fruehestes(ts ...*time.Time) *time.Time {
	var best *time.Time
	for _, t := range ts {
		if t != nil && (best == nil || t.Before(*best)) {
			best = t
		}
	}
	return best
}

// aufloesen entscheidet je Bewerbung, was gilt. Ein von Hand gesetztes
// Bewerbungsdatum geht vor dem Verlauf. Ein Gespräch gilt auch dann als erreicht,
// wenn die Stelle inzwischen «Absage» steht, solange der Verlauf es zeigt.
// Eine Zusage setzt Gespräch und Antwort voraus, ein Gespräch die Antwort.
// Ohne jedes Datum gibt es nichts zu zählen (ok = false).
func aufloesen(z BewerbungsZeile) (b bewerbung, ok bool) {
	b.BewerbungsZeile = z
	b.antwortDatum = fruehestes(z.AntwortAm, z.VerlaufAntwort, z.VerlaufGespraech, z.VerlaufZusage, z.VerlaufAbsage)
	b.gespraechDatum = fruehestes(z.GespraechAm, z.VerlaufGespraech)
	beworben := z.BeworbenAm
	if beworben == nil {
		beworben = fruehestes(z.VerlaufBeworben, b.antwortDatum)
	}
	if beworben == nil {
		return b, false
	}
	b.beworben = *beworben
	b.hatZusage = z.VerlaufZusage != nil || z.Status == model.StatusZusage
	b.hatGespraech = b.gespraechDatum != nil || b.hatZusage || z.Status == model.StatusGespraech
	b.hatAntwort = b.antwortDatum != nil || b.hatGespraech ||
		z.Status == model.StatusAntwort || z.Status == model.StatusAbsage
	return b, true
}

// quote rundet auf ganze Prozent, 0,5 nach oben.
func quote(anzahl, von int) Quote {
	q := Quote{Anzahl: anzahl, Von: von}
	if von > 0 {
		p := (200*anzahl + von) / (2 * von)
		q.Prozent = &p
	}
	return q
}

// tageZwischen zählt Kalendertage in der Zeitzone, nicht 24-Stunden-Blöcke:
// am Tag der Zeitumstellung dauert ein Tag 23 oder 25 Stunden.
func tageZwischen(von, bis time.Time, loc *time.Location) int {
	a, b := von.In(loc), bis.In(loc)
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da) / (24 * time.Hour))
}

func wochenStart(t time.Time, loc *time.Location) time.Time {
	d := t.In(loc)
	return time.Date(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7, 0, 0, 0, 0, loc)
}

func monatsStart(t time.Time, loc *time.Location) time.Time {
	d := t.In(loc)
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, loc)
}

const datumFormat = "2006-01-02"

// median einer nicht leeren, sortierten Liste; bei gerader Anzahl der Mittelwert der beiden mittleren.
func median(sortiert []int) float64 {
	n := len(sortiert)
	if n%2 == 1 {
		return float64(sortiert[n/2])
	}
	return float64(sortiert[n/2-1]+sortiert[n/2]) / 2
}

var matchBaender = []string{"80 und mehr", "70 bis 79", "Unter 70", "Noch nicht bewertet"}

func matchBand(m *int) int {
	switch {
	case m == nil:
		return 3
	case *m >= 80:
		return 0
	case *m >= 70:
		return 1
	}
	return 2
}

func quellenName(z BewerbungsZeile) string {
	switch {
	case z.QuelleArt == nil:
		return "Quelle nicht festgehalten"
	case *z.QuelleArt == "":
		return "Von Hand eingetragen"
	case *z.QuelleArt == model.ArtFirma:
		return "Firmen in deiner Nähe"
	case *z.QuelleArt == model.ArtMail:
		return "Job-Mails"
	case z.QuelleName == "":
		return "Portal"
	}
	return z.QuelleName
}

// StatistikBerechnen rechnet die Statistik aus den Zeilen. Reine Funktion: die
// Uhr (jetzt) und die Zeitzone kommen als Parameter. Gefunden und Dossiers
// füllt der Aufrufer (sie stehen nicht in den Bewerbungszeilen).
func StatistikBerechnen(zeilen []BewerbungsZeile, jetzt time.Time, zeitraum string, loc *time.Location) Statistik {
	beginn := zeitraumBeginn(zeitraum, jetzt, loc)
	st := Statistik{
		Zeitraum: zeitraum, MinBewerbungen: MinBewerbungen,
		NachMatch: []Gruppe{}, NachQuelle: []Gruppe{}, ProWoche: []Zaehler{}, ProMonat: []Zaehler{},
		Gespraeche: []GespraechEintrag{}, Stand: []StandZeile{},
		Monat: MonatsStand{Monat: jetzt.In(loc).Format("2006-01"), Ziel: MonatsZiel},
	}

	var alle, drin []bewerbung // alle: auch ausserhalb des Zeitraums (für die Zeitreihen)
	for _, z := range zeilen {
		b, ok := aufloesen(z)
		if !ok {
			continue
		}
		alle = append(alle, b)
		if b.beworben.In(loc).Format("2006-01") == st.Monat.Monat {
			st.Monat.Anzahl++
		}
		if !beginn.IsZero() && b.beworben.Before(beginn) {
			continue
		}
		drin = append(drin, b)
	}
	n := len(drin)
	st.Beworben = n
	st.WenigDaten = n < MinBewerbungen

	var antwort, gespraech, zusage int
	stand := map[string]int{}
	baender := make([]Quote, len(matchBaender))
	quellen := map[string]*Quote{}
	var dauern []int
	for _, b := range drin {
		if b.hatAntwort {
			antwort++
		}
		if b.hatGespraech {
			gespraech++
		}
		if b.hatZusage {
			zusage++
		}
		switch b.Status {
		case model.StatusBeworben:
			stand["wartet"]++
		case model.StatusAntwort, model.StatusGespraech, model.StatusZusage, model.StatusAbsage:
			stand[string(b.Status)]++
		default: // «Passt nicht» oder zurückgesetzt
			stand["beendet"]++
		}
		if b.antwortDatum != nil {
			if d := tageZwischen(b.beworben, *b.antwortDatum, loc); d >= 0 {
				dauern = append(dauern, d)
			}
		}
		band := &baender[matchBand(b.Match)]
		band.Von++
		qn := quellenName(b.BewerbungsZeile)
		if quellen[qn] == nil {
			quellen[qn] = &Quote{}
		}
		quellen[qn].Von++
		if b.hatGespraech {
			band.Anzahl++
			quellen[qn].Anzahl++
			var datum *string
			if b.gespraechDatum != nil {
				s := b.gespraechDatum.In(loc).Format(datumFormat)
				datum = &s
			}
			st.Gespraeche = append(st.Gespraeche, GespraechEintrag{JobID: b.JobID, Firma: b.Firma, Datum: datum})
		}
	}
	st.Antwort, st.Gespraech, st.Zusage = quote(antwort, n), quote(gespraech, n), quote(zusage, n)

	for _, s := range []StandZeile{
		{"wartet", "Wartet auf Antwort", 0}, {"antwort", "Antwort erhalten", 0},
		{"gespraech", "Gespräch läuft", 0}, {"zusage", "Zusage", 0},
		{"absage", "Absage", 0}, {"beendet", "Nicht weiterverfolgt", 0},
	} {
		s.Anzahl = stand[s.Schluessel]
		st.Stand = append(st.Stand, s)
	}

	st.Antwortdauer.Anzahl = len(dauern)
	if len(dauern) > 0 {
		sort.Ints(dauern)
		m, lo, hi := median(dauern), dauern[0], dauern[len(dauern)-1]
		st.Antwortdauer.MedianTage, st.Antwortdauer.MinTage, st.Antwortdauer.MaxTage = &m, &lo, &hi
	}

	for i, name := range matchBaender {
		st.NachMatch = append(st.NachMatch, Gruppe{Name: name, Quote: quote(baender[i].Anzahl, baender[i].Von)})
	}
	for name, q := range quellen {
		st.NachQuelle = append(st.NachQuelle, Gruppe{Name: name, Quote: quote(q.Anzahl, q.Von)})
	}
	sort.Slice(st.NachQuelle, func(i, j int) bool {
		a, b := st.NachQuelle[i], st.NachQuelle[j]
		if a.Von != b.Von {
			return a.Von > b.Von
		}
		return a.Name < b.Name
	})
	// Neueste Gespräche zuerst, ohne Datum zuletzt.
	sort.SliceStable(st.Gespraeche, func(i, j int) bool {
		a, b := st.Gespraeche[i].Datum, st.Gespraeche[j].Datum
		if a == nil || b == nil {
			return a != nil
		}
		return *a > *b
	})

	st.ProWoche, st.ProMonat = zeitreihen(alle, jetzt, zeitraum, loc)
	return st
}

// zeitreihen zählt je Woche (der Monat zeigt seine Wochen, 30 Tage 6, sonst 14) und je Monat
// (höchstens 12, nur ab dem ersten Monat mit einer Bewerbung), leere Zeiträume mit 0.
// Es zählt jede Bewerbung der gezeigten Wochen, auch wenn der Zeitraum mitten
// in einer Woche beginnt: ein Balken zeigt nie weniger, als wirklich war.
func zeitreihen(drin []bewerbung, jetzt time.Time, zeitraum string, loc *time.Location) (wochen, monate []Zaehler) {
	wochen, monate = []Zaehler{}, []Zaehler{}
	if len(drin) == 0 {
		return
	}
	nWochen := 14
	switch zeitraum {
	case Zeitraum30:
		nWochen = 6
	case ZeitraumMonat:
		// vom Montag der Woche mit dem Ersten bis zur laufenden Woche
		nWochen = int(wochenStart(jetzt, loc).Sub(wochenStart(monatsStart(jetzt, loc), loc)).Hours()/(24*7)+0.5) + 1
	}
	proWoche, proMonat := map[string]int{}, map[string]int{}
	erster := monatsStart(drin[0].beworben, loc)
	for _, b := range drin {
		proWoche[wochenStart(b.beworben, loc).Format(datumFormat)]++
		proMonat[monatsStart(b.beworben, loc).Format(datumFormat)]++
		if m := monatsStart(b.beworben, loc); m.Before(erster) {
			erster = m
		}
	}
	w := wochenStart(jetzt, loc).AddDate(0, 0, -7*(nWochen-1))
	for i := 0; i < nWochen; i++ {
		k := w.AddDate(0, 0, 7*i).Format(datumFormat)
		wochen = append(wochen, Zaehler{Start: k, Anzahl: proWoche[k]})
	}
	m := monatsStart(jetzt, loc)
	if grenze := m.AddDate(0, -11, 0); erster.Before(grenze) {
		erster = grenze
	}
	for ; !m.Before(erster); m = m.AddDate(0, -1, 0) {
		k := m.Format(datumFormat)
		monate = append([]Zaehler{{Start: k, Anzahl: proMonat[k]}}, monate...)
	}
	return
}

// Statistik liest die Bewerbungen und rechnet die Statistik. zeitraum muss
// gültig sein (siehe ZeitraumTage).
func (s *Store) Statistik(ctx context.Context, zeitraum string, jetzt time.Time) (Statistik, error) {
	if !ZeitraumGueltig(zeitraum) {
		return Statistik{}, ErrZeitraum
	}
	// Eine Stelle gilt als abgeschickt, sobald ein Bewerbungsdatum oder ein späterer Schritt im Verlauf steht.
	// Die Schritte stehen als erster Verlaufseintrag je Status (Zeiten sind RFC 3339 in UTC, MIN ordnet richtig).
	const erster = `(SELECT MIN(zeit) FROM status_verlauf v WHERE v.job_id = j.id AND v.nach = ?)`
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.firma, j.status, j.match_bei_bewerbung,
			j.quelle_art_bei_bewerbung, COALESCE(j.quelle_name_bei_bewerbung, ''),
			j.beworben_am, j.antwort_am, j.gespraech_am, `+
		erster+`, `+erster+`, `+erster+`, `+erster+`, `+erster+`
		FROM job j
		WHERE j.beworben_am IS NOT NULL
		   OR EXISTS (SELECT 1 FROM status_verlauf v WHERE v.job_id = j.id AND v.nach IN (?, ?, ?, ?))
		ORDER BY j.id`,
		model.StatusBeworben, model.StatusAntwort, model.StatusGespraech, model.StatusZusage, model.StatusAbsage,
		model.StatusBeworben, model.StatusAntwort, model.StatusGespraech, model.StatusZusage)
	if err != nil {
		return Statistik{}, err
	}
	defer rows.Close()
	var zeilen []BewerbungsZeile
	for rows.Next() {
		var (
			z      BewerbungsZeile
			status string
			match  sql.NullInt64
			art    sql.NullString
			t      [8]sql.NullString
		)
		if err := rows.Scan(&z.JobID, &z.Firma, &status, &match, &art, &z.QuelleName,
			&t[0], &t[1], &t[2], &t[3], &t[4], &t[5], &t[6], &t[7]); err != nil {
			return Statistik{}, err
		}
		z.Status = model.Status(status)
		if match.Valid {
			m := int(match.Int64)
			z.Match = &m
		}
		if art.Valid {
			z.QuelleArt = &art.String
		}
		z.BeworbenAm, z.AntwortAm, z.GespraechAm = zeitZeiger(t[0]), zeitZeiger(t[1]), zeitZeiger(t[2])
		z.VerlaufBeworben, z.VerlaufAntwort, z.VerlaufGespraech = zeitZeiger(t[3]), zeitZeiger(t[4]), zeitZeiger(t[5])
		z.VerlaufZusage, z.VerlaufAbsage = zeitZeiger(t[6]), zeitZeiger(t[7])
		zeilen = append(zeilen, z)
	}
	if err := rows.Err(); err != nil {
		return Statistik{}, err
	}

	st := StatistikBerechnen(zeilen, jetzt, zeitraum, zuerich)
	// Leerer Text ist kleiner als jede Zeit: «alles».
	seit := ""
	if beginn := zeitraumBeginn(zeitraum, jetzt, zuerich); !beginn.IsZero() {
		seit = zeitText(beginn)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job WHERE erstmals_gesehen >= ?`, seit).Scan(&st.Gefunden); err != nil {
		return Statistik{}, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT job_id) FROM dossier WHERE erstellt >= ?`, seit).Scan(&st.Dossiers)
	return st, err
}

// bewerbungFesthalten merkt sich Match und Quelle der Stelle, sobald sie auf
// «beworben» geht. Die Quelle ist die der ersten Fundstelle. Nur beim ersten Mal.
func bewerbungFesthalten(ctx context.Context, tx *sql.Tx, jobID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE job SET match_bei_bewerbung = match,
		quelle_art_bei_bewerbung = COALESCE((SELECT q.art FROM fundort f JOIN quelle q ON q.id = f.quelle_id
			WHERE f.job_id = job.id ORDER BY f.erstmals_gesehen, f.id LIMIT 1), ''),
		quelle_name_bei_bewerbung = COALESCE((SELECT q.name FROM fundort f JOIN quelle q ON q.id = f.quelle_id
			WHERE f.job_id = job.id ORDER BY f.erstmals_gesehen, f.id LIMIT 1), '')
		WHERE id = ? AND quelle_art_bei_bewerbung IS NULL`, jobID)
	return err
}
