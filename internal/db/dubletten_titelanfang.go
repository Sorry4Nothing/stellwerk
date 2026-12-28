package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"sort"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Bei bestehenden Stellen laufen die Regeln für gleiche Stellen (Titelanfang, ähnlicher Titel bei gleicher
// Firma, gleiche Inserat-Nummer oder Adresse) nie von selbst: zwei Unterbefehle zeigen die Paare (dubletten-paare) und führen genau die
// genannten zusammen (dubletten-zusammenfuehren). Es gibt dafür keine Migration.

// OeffnenNurLesen öffnet eine bestehende Datenbank nur zum Lesen, ohne Migration. Schreiben scheitert.
func OeffnenNurLesen(ctx context.Context, pfad string) (*sql.DB, error) {
	abs, err := filepath.Abs(pfad)
	if err != nil {
		return nil, err
	}
	d, err := sql.Open("sqlite", "file:"+filepath.ToSlash(abs)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("db öffnen: %w", err)
	}
	d.SetMaxOpenConns(1)
	if err := d.PingContext(ctx); err != nil {
		d.Close()
		return nil, fmt.Errorf("db erreichen: %w", err)
	}
	return d, nil
}

// DublettenStelle sind die Angaben einer Stelle in der Paarliste (nichts sonst).
type DublettenStelle struct {
	ID                        int64
	Firma, Ort, Titel, Status string
	Match                     *int
}

// TitelanfangPaar ist ein Paar nach einer der Regeln für gleiche Stellen (siehe paarPruefen). Grund ist leer, wenn es zusammengefasst
// würde; sonst steht dort, warum die beiden getrennt bleiben.
type TitelanfangPaar struct {
	Kurz, Lang DublettenStelle // Stelle mit dem kürzeren und mit dem längeren Titel; bei gleich vielen Wörtern zuerst die kleinere ID
	Grund      string
}

// Zusammengefuehrt sagt, welche Stelle behalten und welche in sie aufgenommen wurde.
type Zusammengefuehrt struct {
	Gewinner, Verlierer int64
	FundorteVerworfen   int
}

type anfangJob struct {
	dublettenJob
	stelle model.TitelanfangStelle
	zeile  DublettenStelle
}

type abfrager interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func anfangJobsLaden(ctx context.Context, q abfrager) ([]*anfangJob, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, firma, titel, ort, status, match, pensum_min, pensum_max, firma_kuerzel FROM job ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []*anfangJob
	for rows.Next() {
		j := &anfangJob{}
		var match sql.NullInt64
		var pmin, pmax int
		var kuerzel string
		z := &j.zeile
		if err := rows.Scan(&z.ID, &z.Firma, &z.Titel, &z.Ort, &z.Status, &match, &pmin, &pmax, &kuerzel); err != nil {
			return nil, err
		}
		if match.Valid {
			m := int(match.Int64)
			z.Match = &m
		}
		j.id, j.rang, j.match = z.ID, rangStatus[z.Status], match.Valid
		j.stelle = model.NeueTitelanfangStelle(z.Firma, z.Titel, z.Ort, pmin, pmax)
		if j.stelle.M.Kuerzel == "" {
			j.stelle.M.Kuerzel = kuerzel
		}
		j.m = j.stelle.M
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byID := make(map[int64]*anfangJob, len(jobs))
	for _, j := range jobs {
		byID[j.id] = j
	}
	// Der Schlüssel kommt aus der Adresse, nicht aus url_key: so stimmt er auch vor dem Nachführen.
	urls, err := q.QueryContext(ctx, `SELECT job_id, url FROM fundort ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer urls.Close()
	for urls.Next() {
		var id int64
		var u string
		if err := urls.Scan(&id, &u); err != nil {
			return nil, err
		}
		if j, k := byID[id], model.AdresseKey(u); j != nil && k != "" && !slices.Contains(j.urlKey, k) {
			j.urlKey = append(j.urlKey, k)
		}
	}
	return jobs, urls.Err()
}

// paarPruefen wendet die Regeln vom Speichern neuer Funde an (store.bekannteStelle), nil = kein Paar. Nur bei
// der Firma ist es lockerer (WohlGleicheFirma), denn hier entscheidet der Mensch: «Stadt X» und
// «Stadt X (ABC)» sind ein Paar, beim Speichern aber zwei Stellen. Dieselbe Inserat-Nummer gilt immer; sonst trennt ein Widerspruch der Titelanfang-Regel.
func paarPruefen(a, b *anfangJob) *TitelanfangPaar {
	if a.m.WohlGleicheFirma(b.m) {
		kopie := *b
		kopie.m = b.m.MitFirmaVon(a.m)
		kopie.stelle.M = kopie.m
		b = &kopie
	}
	inserat, adresse := false, false
	for _, k := range a.urlKey {
		if slices.Contains(b.urlKey, k) && a.m.GleicheStelleBeiAdresse(b.m, k) {
			adresse = true
			inserat = inserat || model.IstInseratKey(k)
		}
	}
	e := a.stelle.Titelanfang(b.stelle)
	if !e.Anfang && !adresse && !a.m.GleicheStelle(b.m) {
		return nil
	}
	p := &TitelanfangPaar{Kurz: a.zeile, Lang: b.zeile}
	if len(b.m.Folge) < len(a.m.Folge) {
		p.Kurz, p.Lang = b.zeile, a.zeile
	}
	switch {
	case a.rang >= rangBeworben && b.rang >= rangBeworben:
		p.Grund = "beide beworben"
	case !inserat:
		p.Grund = e.Grund
	}
	return p
}

// titelanfangPaare prüft alle Stellen mit gleicher Firma oder gleicher Adresse paarweise, sortiert nach den IDs.
// Zwei schon beworbene Stellen bleiben getrennt (wie bei der übrigen Zusammenführung).
func titelanfangPaare(jobs []*anfangJob) (zusammen, getrennt []TitelanfangPaar, byPaar map[[2]int64]*TitelanfangPaar) {
	gruppen := map[string][]*anfangJob{}
	for _, j := range jobs {
		if j.m.Firma != "" {
			gruppen["firma "+j.m.Firma] = append(gruppen["firma "+j.m.Firma], j)
			if j.m.FirmaVoll != j.m.Firma {
				gruppen["firma "+j.m.FirmaVoll] = append(gruppen["firma "+j.m.FirmaVoll], j)
			}
		}
		for _, k := range j.urlKey {
			gruppen["adresse "+k] = append(gruppen["adresse "+k], j)
		}
	}
	byPaar = map[[2]int64]*TitelanfangPaar{}
	for _, gruppe := range gruppen {
		for i, a := range gruppe {
			for _, b := range gruppe[i+1:] {
				p := paarPruefen(a, b)
				if p == nil {
					continue
				}
				byPaar[[2]int64{a.id, b.id}] = p // a.id < b.id: die Stellen kommen nach id sortiert
			}
		}
	}
	for _, p := range byPaar {
		if p.Grund == "" {
			zusammen = append(zusammen, *p)
		} else {
			getrennt = append(getrennt, *p)
		}
	}
	ordnen := func(l []TitelanfangPaar) {
		sort.Slice(l, func(x, y int) bool {
			if l[x].Kurz.ID != l[y].Kurz.ID {
				return l[x].Kurz.ID < l[y].Kurz.ID
			}
			return l[x].Lang.ID < l[y].Lang.ID
		})
	}
	ordnen(zusammen)
	ordnen(getrennt)
	return zusammen, getrennt, byPaar
}

// TitelanfangPaare liefert die Paare, die die Regeln zusammenfassen würden, und getrennt die ähnlichen
// Paare, die wegen eines Widerspruchs oder weil beide beworben sind getrennt bleiben. Nur lesend.
func TitelanfangPaare(ctx context.Context, d *sql.DB) (zusammen, getrennt []TitelanfangPaar, err error) {
	jobs, err := anfangJobsLaden(ctx, d)
	if err != nil {
		return nil, nil, err
	}
	zusammen, getrennt, _ = titelanfangPaare(jobs)
	return zusammen, getrennt, nil
}

// TitelanfangZusammenfuehren fasst genau die genannten Paare zusammen (Reihenfolge der IDs im Paar
// egal). Jedes muss von der Regel als zusammenfassbares Paar erkannt werden und keine Stelle darf in
// zwei Paaren vorkommen, sonst Fehler und nichts geändert. Der Gewinner ist die Stelle nach gewinnt().
// Alles in einer Transaktion mit derselben Zählprüfung wie bei der einmaligen Zusammenführung.
func TitelanfangZusammenfuehren(ctx context.Context, d *sql.DB, paare [][2]int64) ([]Zusammengefuehrt, error) {
	if len(paare) == 0 {
		return nil, fmt.Errorf("keine Paare angegeben")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	jobs, err := anfangJobsLaden(ctx, tx)
	if err != nil {
		return nil, err
	}
	_, _, erkannt := titelanfangPaare(jobs)
	byID := map[int64]*anfangJob{}
	for _, j := range jobs {
		byID[j.id] = j
	}
	benutzt := map[int64]bool{}
	var arbeit []Zusammengefuehrt
	for _, p := range paare {
		a, b := p[0], p[1]
		if a == b || benutzt[a] || benutzt[b] {
			return nil, fmt.Errorf("Paar %d:%d: eine Stelle kommt mehrfach vor", a, b)
		}
		benutzt[a], benutzt[b] = true, true
		if a > b {
			a, b = b, a
		}
		e := erkannt[[2]int64{a, b}]
		switch {
		case e == nil:
			return nil, fmt.Errorf("Paar %d:%d: die Regel erkennt es nicht als Paar", a, b)
		case e.Grund != "":
			return nil, fmt.Errorf("Paar %d:%d bleibt getrennt: %s", a, b, e.Grund)
		}
		w, l := byID[a], byID[b]
		if gewinnt(&l.dublettenJob, &w.dublettenJob) {
			w, l = l, w
		}
		arbeit = append(arbeit, Zusammengefuehrt{Gewinner: w.id, Verlierer: l.id})
	}
	vorher, err := zaehlen(ctx, tx)
	if err != nil {
		return nil, err
	}
	verworfen := 0
	for i, z := range arbeit {
		n, err := stellenZusammenfuehren(ctx, tx, z.Gewinner, z.Verlierer)
		if err != nil {
			return nil, fmt.Errorf("Stelle %d in %d: %w", z.Verlierer, z.Gewinner, err)
		}
		arbeit[i].FundorteVerworfen = n
		verworfen += n
	}
	nachher, err := zaehlen(ctx, tx)
	if err != nil {
		return nil, err
	}
	if nachher.job != vorher.job-len(arbeit) || nachher.verlauf != vorher.verlauf ||
		nachher.dossier != vorher.dossier || nachher.fundort != vorher.fundort-verworfen {
		return nil, fmt.Errorf("Zählung stimmt nicht (vorher %+v, nachher %+v, verworfen %d); nichts übernommen", vorher, nachher, verworfen)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return arbeit, nil
}
