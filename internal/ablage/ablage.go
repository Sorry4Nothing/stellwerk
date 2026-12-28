// Paket ablage kopiert Dossiers und Sicherungen in einen eingebundenen Ordner
// (STELLWERK_ABLAGE, zum Beispiel auf einem NAS) und liest von dort die Beilagen.
//
// Der Ordner darf jederzeit fehlen: Stellwerk läuft weiter, meldet es im Dashboard
// und holt die Kopien nach. Alle Zugriffe laufen über os.Root, das keinen Pfad und
// keinen Link aus dem Ordner hinaus zulässt (SR-24).
package ablage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
)

const (
	ordnerBeilagen  = "Beilagen"
	ordnerDossiers  = "Dossiers"
	ordnerSicherung = "Sicherung"

	takt       = 5 * time.Minute // so oft wird abgeglichen und nachgeholt
	probeLimit = 5 * time.Second // länger wartet niemand auf ein hängendes Netzlaufwerk

	maxBeilagen       = 20
	maxBeilageBytes   = 25 << 20
	maxOrdnernameByte = 200
)

// ErrNichtErreichbar: der Ordner fehlt, ist nicht eingebunden oder antwortet nicht.
var ErrNichtErreichbar = errors.New("Ablage nicht erreichbar")

// Regeln sind die Angaben aus den Einstellungen, die die Ablage braucht (einstellungen.Dienst).
type Regeln interface {
	Regeln(ctx context.Context) (model.Einstellungen, config.Vorfilter, error)
}

// Angaben richten den Dienst ein.
type Angaben struct {
	Store         *store.Store
	Ordner        string // STELLWERK_ABLAGE
	DatenOrdner   string // STELLWERK_DATEN, Quelle der Dossiers
	BackupOrdner  string // STELLWERK_BACKUP, Quelle der Sicherungen
	Behalten      int    // so viele Sicherungen bleiben in der Ablage
	Zone          *time.Location
	Einstellungen Regeln
	Log           *slog.Logger
}

// Dienst gleicht die Ablage ab. Ohne Ordner ist er ausgeschaltet.
type Dienst struct {
	Angaben
	anstoss chan struct{}
	probe   chan struct{}
	arbeit  sync.Mutex // nur ein Abgleich gleichzeitig
	mu      sync.Mutex // schützt stand
	stand   model.AblageStand
}

// Neu richtet den Dienst ein. Ein leerer Ordner heisst: aus.
func Neu(a Angaben) *Dienst {
	n := &Dienst{Angaben: a, anstoss: make(chan struct{}, 1), probe: make(chan struct{}, 1)}
	n.Ordner = strings.TrimSpace(n.Ordner)
	if n.Zone == nil {
		n.Zone = time.UTC
	}
	if n.Log == nil {
		n.Log = slog.Default()
	}
	n.stand.Eingerichtet = n.Ordner != ""
	return n
}

// Vormerken merkt die Kopie einer neu erzeugten Version vor und stösst den Abgleich an.
func (d *Dienst) Vormerken(ctx context.Context, dossierID int64) {
	if d.Ordner == "" {
		return
	}
	if err := d.Store.AblageVormerken(ctx, dossierID); err != nil {
		d.Log.Error("Kopie in die Ablage vormerken", "dossier", dossierID, "fehler", err)
		return
	}
	select {
	case d.anstoss <- struct{}{}:
	default: // es ist schon einer angestossen
	}
}

// Laufend gleicht beim Start, nach jedem Anstoss und alle fünf Minuten ab, bis ctx endet.
func (d *Dienst) Laufend(ctx context.Context) {
	if d.Ordner == "" {
		return
	}
	t := time.NewTicker(takt)
	defer t.Stop()
	for {
		d.Abgleichen(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-d.anstoss:
		}
	}
}

// Stand ist der letzte bekannte Zustand, die Zahl der offenen Kopien ist aktuell.
func (d *Dienst) Stand(ctx context.Context) (model.AblageStand, error) {
	d.mu.Lock()
	st := d.stand
	d.mu.Unlock()
	if d.Ordner == "" {
		return st, nil
	}
	offen, err := d.Store.AblageOffen(ctx)
	st.Offen = len(offen)
	return st, err
}

// Abgleichen kopiert, was offen ist: Dossiers und Sicherungen. Ein Fehler bei einem
// Dossier hält die anderen nicht auf.
func (d *Dienst) Abgleichen(ctx context.Context) {
	d.arbeit.Lock()
	defer d.arbeit.Unlock()
	meldung := ""
	root, err := d.oeffnen()
	if err == nil {
		defer root.Close()
		if err := d.dossiersKopieren(ctx, root); err != nil {
			d.Log.Warn("Dossier nicht in die Ablage kopiert", "fehler", err)
			meldung = "Ein Dossier liess sich nicht kopieren. Prüf Platz und Schreibrecht der Ablage."
		}
		if err := d.sicherungenKopieren(root); err != nil {
			d.Log.Warn("Sicherung nicht in die Ablage kopiert", "fehler", err)
			meldung = "Die Sicherung liess sich nicht kopieren. Prüf Platz und Schreibrecht der Ablage."
		}
	}
	jetzt := time.Now().UTC()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err != nil {
		meldung = "Der Ordner ist nicht eingebunden, oder darin fehlt der Ordner «Beilagen»."
		if d.stand.Erreichbar || d.stand.Geprueft == nil {
			d.Log.Warn("Ablage nicht erreichbar, Kopien werden nachgeholt", "fehler", err)
		}
	}
	d.stand.Erreichbar, d.stand.Geprueft, d.stand.Fehler = err == nil, &jetzt, meldung
}

// oeffnen prüft mit Zeitlimit, ob die Ablage da ist. Als da gilt sie nur mit dem Ordner
// «Beilagen»: ist das Netzlaufwerk nicht eingebunden, bleibt oft ein leerer Ordner auf der
// eigenen Platte zurück, und die Kopien lägen unbemerkt am falschen Ort.
func (d *Dienst) oeffnen() (*os.Root, error) {
	if d.Ordner == "" {
		return nil, ErrNichtErreichbar
	}
	select {
	case d.probe <- struct{}{}:
	default:
		return nil, fmt.Errorf("%w: eine frühere Prüfung hängt noch", ErrNichtErreichbar)
	}
	type antwort struct {
		root *os.Root
		err  error
	}
	fertig := make(chan antwort) // ohne Puffer: kommt die Antwort zu spät, schliesst die Goroutine selbst
	zuSpaet := make(chan struct{})
	go func() {
		root, err := os.OpenRoot(d.Ordner)
		if err == nil {
			var info fs.FileInfo
			if info, err = root.Stat(ordnerBeilagen); err == nil && !info.IsDir() {
				err = errors.New("«Beilagen» ist kein Ordner")
			}
			if err != nil {
				root.Close()
				root = nil
			}
		}
		<-d.probe // vor der Antwort freigeben, sonst gilt der nächste Aufruf gleich danach als hängend
		select {
		case fertig <- antwort{root, err}:
		case <-zuSpaet:
			if root != nil {
				root.Close()
			}
		}
	}()
	select {
	case a := <-fertig:
		if a.err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNichtErreichbar, a.err)
		}
		return a.root, nil
	case <-time.After(probeLimit):
		close(zuSpaet)
		return nil, fmt.Errorf("%w: keine Antwort", ErrNichtErreichbar)
	}
}

// --- Dossiers ---

func (d *Dienst) dossiersKopieren(ctx context.Context, root *os.Root) error {
	auftraege, err := d.Store.AblageOffen(ctx)
	if err != nil {
		return err
	}
	var fehler []error
	for i, a := range auftraege {
		// Eine frühere Version derselben Stelle kann in diesem Durchgang schon kopiert worden sein.
		for _, frueher := range auftraege[:i] {
			if a.Pfad == "" && frueher.JobID == a.JobID {
				a.Pfad = frueher.Pfad
			}
		}
		pfad, err := d.dossierKopieren(ctx, root, a)
		if err == nil {
			auftraege[i].Pfad = pfad
			err = d.Store.AblageErledigt(ctx, a.DossierID, a.Marke, pfad)
		}
		if err != nil {
			fehler = append(fehler, fmt.Errorf("Dossier %d: %w", a.DossierID, err))
		}
	}
	return errors.Join(fehler...)
}

func (d *Dienst) dossierKopieren(ctx context.Context, root *os.Root, a store.AblageAuftrag) (string, error) {
	quelle, err := os.OpenRoot(d.DatenOrdner)
	if err != nil {
		return "", err
	}
	defer quelle.Close()
	inhalt, err := dossierLesen(quelle, path.Dir(filepath.ToSlash(a.DocxPfad)))
	if err != nil {
		return "", err
	}
	ordner := path.Dir(a.Pfad) // dieselbe Stelle bleibt im selben Ordner, auch wenn sich der Titel ändert
	if a.Pfad == "" {
		if ordner, err = d.neuerOrdner(ctx, a); err != nil {
			return "", err
		}
	}
	if err := root.MkdirAll(ordner, 0o750); err != nil {
		return "", err
	}
	// Eine vorhandene Version wird nie überschrieben. Ist sie gleich, war nur das Abhaken
	// offen; ist sie anders (neu erzeugt), kommt die neue Fassung daneben: v1-2, v1-3.
	for n := 1; n < 100; n++ {
		ziel := path.Join(ordner, "v"+strconv.Itoa(a.Version))
		if n > 1 {
			ziel += "-" + strconv.Itoa(n)
		}
		if _, err := root.Lstat(ziel); err == nil {
			if vorhanden, err := dossierLesen(root, ziel); err == nil && gleich(vorhanden, inhalt) {
				return ziel, nil
			}
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		return ziel, ordnerSchreiben(root, path.Join(ordner, ".tmp-"+strconv.FormatInt(a.DossierID, 10)), ziel, inhalt)
	}
	return "", errors.New("zu viele Fassungen derselben Version")
}

// neuerOrdner ist «Dossiers/2027-01 Muster AG Entwickler». Gehört er schon einer anderen
// Stelle (gleiche Firma, gleicher Titel, gleicher Monat), kommt die Nummer der Stelle dazu.
func (d *Dienst) neuerOrdner(ctx context.Context, a store.AblageAuftrag) (string, error) {
	ordner := path.Join(ordnerDossiers, ordnername(a.Erstellt.In(d.Zone), a.Firma, a.Titel))
	fremd, err := d.Store.AblageOrdnerFremd(ctx, ordner+"/", a.JobID)
	if fremd {
		ordner += " (" + strconv.FormatInt(a.JobID, 10) + ")"
	}
	return ordner, err
}

// ordnername baut aus fremdem Text (Firma und Titel aus dem Inserat) einen harmlosen Namen,
// der auch auf Windows-Freigaben gilt.
func ordnername(monat time.Time, firma, titel string) string {
	name := monat.Format("2006-01") + " " + bereinigen(firma, 40, "Ohne Firma") + " " + bereinigen(titel, 60, "Ohne Titel")
	for len(name) > maxOrdnernameByte {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	return strings.TrimRight(name, " .")
}

func bereinigen(s string, max int, leer string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, " "))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	if s = strings.Trim(s, " ."); s == "" {
		return leer
	}
	return s
}

// dossierLesen liest die Word- und PDF-Dateien eines Ordners.
func dossierLesen(root *os.Root, ordner string) (map[string][]byte, error) {
	eintraege, err := fs.ReadDir(root.FS(), path.Clean(ordner))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, e := range eintraege {
		if endung := strings.ToLower(path.Ext(e.Name())); !e.Type().IsRegular() || (endung != ".pdf" && endung != ".docx") {
			continue
		}
		b, err := root.ReadFile(path.Join(ordner, e.Name()))
		if err != nil {
			return nil, err
		}
		out[e.Name()] = b
	}
	if len(out) == 0 {
		return nil, errors.New("keine Dateien im Dossier-Ordner")
	}
	return out, nil
}

func gleich(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for name, inhalt := range a {
		if anderer, ok := b[name]; !ok || !bytes.Equal(inhalt, anderer) {
			return false
		}
	}
	return true
}

// ordnerSchreiben schreibt zuerst in einen Zwischenordner: ein Abbruch lässt nie eine halbe Version zurück.
func ordnerSchreiben(root *os.Root, zwischen, ziel string, inhalt map[string][]byte) (err error) {
	if err := root.RemoveAll(zwischen); err != nil { // Rest eines früheren Abbruchs
		return err
	}
	if err := root.Mkdir(zwischen, 0o750); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = root.RemoveAll(zwischen)
		}
	}()
	for name, b := range inhalt {
		if err := dateiSchreiben(root, path.Join(zwischen, name), bytes.NewReader(b)); err != nil {
			return err
		}
	}
	return root.Rename(zwischen, ziel)
}

func dateiSchreiben(root *os.Root, name string, r io.Reader) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Sync(), f.Close())
}

// --- Sicherungen ---

func (d *Dienst) sicherungenKopieren(root *os.Root) error {
	eintraege, err := os.ReadDir(d.BackupOrdner)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // noch keine Sicherung geschrieben
	}
	if err != nil {
		return err
	}
	if err := root.MkdirAll(ordnerSicherung, 0o750); err != nil {
		return err
	}
	for _, e := range eintraege {
		if !istSicherung(e.Name()) {
			continue
		}
		q, err := e.Info()
		if err != nil {
			return err
		}
		ziel := path.Join(ordnerSicherung, e.Name())
		if z, err := root.Stat(ziel); err == nil && z.Size() == q.Size() && !z.ModTime().Before(q.ModTime()) {
			continue
		}
		if err := d.sicherungKopieren(root, e.Name(), ziel); err != nil {
			return err
		}
	}
	return d.sicherungenAufraeumen(root)
}

func (d *Dienst) sicherungKopieren(root *os.Root, name, ziel string) error {
	f, err := os.Open(filepath.Join(d.BackupOrdner, name))
	if err != nil {
		return err
	}
	defer f.Close()
	zwischen := path.Join(ordnerSicherung, ".tmp-"+name)
	if err := dateiSchreiben(root, zwischen, f); err != nil {
		_ = root.Remove(zwischen)
		return err
	}
	return root.Rename(zwischen, ziel)
}

// sicherungenAufraeumen behält die neuesten. Der Name enthält das Datum; andere Dateien bleiben unberührt.
func (d *Dienst) sicherungenAufraeumen(root *os.Root) error {
	eintraege, err := fs.ReadDir(root.FS(), ordnerSicherung) // nach Namen sortiert
	if err != nil {
		return err
	}
	var namen []string
	for _, e := range eintraege {
		if istSicherung(e.Name()) {
			namen = append(namen, e.Name())
		}
	}
	for len(namen) > max(d.Behalten, 1) {
		if err := root.Remove(path.Join(ordnerSicherung, namen[0])); err != nil {
			return err
		}
		namen = namen[1:]
	}
	return nil
}

func istSicherung(name string) bool {
	return strings.HasPrefix(name, "stellwerk-") && strings.HasSuffix(name, ".db")
}

// --- Beilagen ---

var beilagenTypen = map[string]string{".pdf": "pdf", ".jpg": "jpg", ".jpeg": "jpg", ".png": "png"}

var inhaltsTypen = map[string]string{"pdf": "application/pdf", "jpg": "image/jpeg", "png": "image/png"}

// Beilagen listet die Dateien im Ordner «Beilagen», nach Namen sortiert. Unterordner,
// andere Dateitypen und Dateien, deren Inhalt nicht zur Endung passt, fehlen.
func (d *Dienst) Beilagen() ([]model.Beilage, error) {
	root, err := d.oeffnen()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return beilagen(root)
}

func beilagen(root *os.Root) ([]model.Beilage, error) {
	eintraege, err := fs.ReadDir(root.FS(), ordnerBeilagen)
	if err != nil {
		return nil, err
	}
	out := []model.Beilage{}
	for _, e := range eintraege {
		typ := beilagenTypen[strings.ToLower(path.Ext(e.Name()))]
		if typ == "" || !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() == 0 || info.Size() > maxBeilageBytes || !inhaltPasst(root, e.Name(), typ) {
			continue
		}
		out = append(out, model.Beilage{Name: e.Name(), Typ: typ, Groesse: info.Size()})
	}
	return out, nil
}

func inhaltPasst(root *os.Root, name, typ string) bool {
	f, err := root.Open(path.Join(ordnerBeilagen, name))
	if err != nil {
		return false
	}
	defer f.Close()
	kopf, err := io.ReadAll(io.LimitReader(f, 512))
	return err == nil && http.DetectContentType(kopf) == inhaltsTypen[typ]
}

// BeilagenPruefen gibt einen Satz für den Nutzer zurück, wenn die Liste nicht geht; leer = gut.
func (d *Dienst) BeilagenPruefen(namen []string) (string, error) {
	if len(namen) > maxBeilagen {
		return "Zu viele Beilagen (höchstens 20)", nil
	}
	alle, err := d.Beilagen()
	if err != nil {
		return "", err
	}
	for i, n := range namen {
		if !slices.ContainsFunc(alle, func(b model.Beilage) bool { return b.Name == n }) {
			return "Eine gewählte Beilage liegt nicht in der Ablage", nil
		}
		if slices.Contains(namen[:i], n) {
			return "Eine Beilage ist doppelt gewählt", nil
		}
	}
	return "", nil
}

// Wahl sind die Beilagen einer Stelle: eigene Wahl, sonst bei IT-Stellen der Standard.
func (d *Dienst) Wahl(ctx context.Context, jobID int64) (model.BeilagenWahl, error) {
	leer := model.BeilagenWahl{Namen: []string{}, Herkunft: model.BeilagenKeine}
	namen, err := d.Store.BeilagenLesen(ctx, jobID)
	if err != nil {
		return leer, err
	}
	if namen != nil {
		return model.BeilagenWahl{Namen: namen, Herkunft: model.BeilagenEigene}, nil
	}
	if d.Ordner == "" || d.Einstellungen == nil {
		return leer, nil
	}
	job, err := d.Store.Job(ctx, jobID)
	if err != nil {
		return leer, err
	}
	e, regeln, err := d.Einstellungen.Regeln(ctx)
	if err != nil || len(e.BeilagenStandard) == 0 || !vorfilter.IstIT(regeln, job) {
		return leer, err
	}
	return model.BeilagenWahl{Namen: e.BeilagenStandard, Herkunft: model.BeilagenStandard}, nil
}

// Holen kopiert die gewählten Beilagen einer Stelle nach ziel und gibt die Pfade in der
// gewählten Reihenfolge zurück. Fehlt eine, gibt es einen Fehler, nie eine Bewerbung ohne sie.
func (d *Dienst) Holen(ctx context.Context, jobID int64, ziel string) ([]string, error) {
	wahl, err := d.Wahl(ctx, jobID)
	if err != nil || len(wahl.Namen) == 0 {
		return nil, err
	}
	root, err := d.oeffnen()
	if err != nil {
		return nil, &model.DossierGescheitert{Grund: "Die Ablage ist nicht erreichbar, die Beilagen fehlen", Ursache: err}
	}
	defer root.Close()
	alle, err := beilagen(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range wahl.Namen {
		if !slices.ContainsFunc(alle, func(b model.Beilage) bool { return b.Name == n }) {
			return nil, &model.DossierGescheitert{Grund: "Beilage «" + n + "» liegt nicht mehr in der Ablage", Ursache: fs.ErrNotExist}
		}
		b, err := root.ReadFile(path.Join(ordnerBeilagen, n))
		if err != nil {
			return nil, err
		}
		p := filepath.Join(ziel, n) // n steht in der gelesenen Liste, ist also ein reiner Dateiname
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Pruefsumme ist der SHA-256 einer Datei als Hex-Text.
func Pruefsumme(pfad string) (string, int64, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), n, err
}
