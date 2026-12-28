package ablage

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

type regeln struct{ standard []string }

func (r regeln) Regeln(context.Context) (model.Einstellungen, config.Vorfilter, error) {
	return model.Einstellungen{BeilagenStandard: r.standard}, config.Vorfilter{Stichworte: []string{"Entwickler"}}, nil
}

type umgebung struct {
	*Dienst
	t *testing.T
	n int
}

// aufbau legt Datenbank, Datenordner und eine Ablage mit dem Ordner «Beilagen» an.
func aufbau(t *testing.T, standard ...string) *umgebung {
	t.Helper()
	conn, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	b := t.TempDir()
	u := &umgebung{t: t, Dienst: Neu(Angaben{Store: store.New(conn), Ordner: filepath.Join(b, "nas"), DatenOrdner: filepath.Join(b, "daten"),
		BackupOrdner: filepath.Join(b, "backup"), Behalten: 2, Einstellungen: regeln{standard}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})}
	u.schreibe(filepath.Join(u.Ordner, "Beilagen", "Zeugnis.pdf"), "%PDF-1.4 zeugnis")
	return u
}

func (u *umgebung) schreibe(pfad, inhalt string) {
	u.t.Helper()
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		u.t.Fatal(err)
	}
	if err := os.WriteFile(pfad, []byte(inhalt), 0o600); err != nil {
		u.t.Fatal(err)
	}
}

func (u *umgebung) stelle(firma, titel string) int64 {
	u.t.Helper()
	u.n++
	q, err := u.Store.QuelleAnlegen(context.Background(), "Quelle "+string(rune('a'+u.n)), model.ArtPortal, "")
	if err != nil {
		u.t.Fatal(err)
	}
	j, _, err := u.Store.StelleSpeichern(context.Background(), model.NeueStelle{QuelleID: q.ID, Titel: titel, Firma: firma,
		Ort: "Ort " + string(rune('a'+u.n)), URL: "https://muster.example/" + string(rune('a'+u.n))})
	if err != nil {
		u.t.Fatal(err)
	}
	return j.ID
}

// dossier legt die nächste Version mit einer Word-Datei an und merkt die Kopie vor.
func (u *umgebung) dossier(jobID int64, inhalt string) model.Dossier {
	u.t.Helper()
	ctx := context.Background()
	d, err := u.Store.DossierAnlegen(ctx, jobID, "{}")
	if err != nil {
		u.t.Fatal(err)
	}
	rel := filepath.Join("j", string(rune('a'+int(d.ID))), "brief.docx")
	u.schreibe(filepath.Join(u.DatenOrdner, rel), inhalt)
	if err := u.Store.DossierDateien(ctx, d.ID, rel, rel); err != nil {
		u.t.Fatal(err)
	}
	u.Vormerken(ctx, d.ID)
	return d
}

func (u *umgebung) dateien() []string {
	u.t.Helper()
	var out []string
	_ = filepath.WalkDir(filepath.Join(u.Ordner, "Dossiers"), func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			rel, _ := filepath.Rel(u.Ordner, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

func (u *umgebung) offen() int {
	u.t.Helper()
	st, err := u.Stand(context.Background())
	if err != nil {
		u.t.Fatal(err)
	}
	return st.Offen
}

func TestDossierKopierenOhneUeberschreiben(t *testing.T) {
	u := aufbau(t)
	ctx := context.Background()
	id := u.stelle("Muster AG", "Entwickler")
	d := u.dossier(id, "eins")
	u.Abgleichen(ctx)
	monat := time.Now().UTC().Format("2006-01")
	ordner := "Dossiers/" + monat + " Muster AG Entwickler"
	if got := u.dateien(); !slices.Equal(got, []string{ordner + "/v1/brief.docx"}) || u.offen() != 0 {
		t.Fatalf("Kopie: %v, offen %d", got, u.offen())
	}
	// Gleicher Inhalt nochmals vorgemerkt: keine zweite Kopie.
	u.Vormerken(ctx, d.ID)
	u.Abgleichen(ctx)
	if got := u.dateien(); len(got) != 1 || u.offen() != 0 {
		t.Fatalf("gleiche Fassung doppelt: %v", got)
	}
	// Neu erzeugt mit anderem Inhalt: die alte Fassung bleibt.
	u.schreibe(filepath.Join(u.DatenOrdner, "j", string(rune('a'+int(d.ID))), "brief.docx"), "neu")
	u.Vormerken(ctx, d.ID)
	u.Abgleichen(ctx)
	if got := u.dateien(); !slices.Equal(got, []string{ordner + "/v1/brief.docx", ordner + "/v1-2/brief.docx"}) {
		t.Fatalf("neue Fassung: %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(u.Ordner, filepath.FromSlash(ordner), "v1", "brief.docx")); string(b) != "eins" {
		t.Fatalf("alte Fassung überschrieben: %q", b)
	}
	// Eine andere Stelle mit gleichem Namen bekommt einen eigenen Ordner.
	u.dossier(u.stelle("Muster AG", "Entwickler"), "andere")
	u.Abgleichen(ctx)
	if got := u.dateien(); len(got) != 3 || !strings.Contains(strings.Join(got, "\n"), "Entwickler (") {
		t.Fatalf("zweite Stelle: %v", got)
	}
}

func TestNichtErreichbarWirdNachgeholt(t *testing.T) {
	u := aufbau(t)
	ctx := context.Background()
	beilagen, weg := filepath.Join(u.Ordner, "Beilagen"), filepath.Join(u.Ordner, "weg")
	if err := os.Rename(beilagen, weg); err != nil { // wie ein nicht eingebundenes NAS: der leere Ordner ist da
		t.Fatal(err)
	}
	u.dossier(u.stelle("Muster AG", "Entwickler"), "eins")
	u.Abgleichen(ctx)
	st, _ := u.Stand(ctx)
	if st.Erreichbar || st.Fehler == "" || st.Offen != 1 || len(u.dateien()) != 0 {
		t.Fatalf("ohne Ablage: %+v %v", st, u.dateien())
	}
	if err := os.Rename(weg, beilagen); err != nil {
		t.Fatal(err)
	}
	u.Abgleichen(ctx)
	if st, _ = u.Stand(ctx); !st.Erreichbar || st.Fehler != "" || st.Offen != 0 || len(u.dateien()) != 1 {
		t.Fatalf("nachgeholt: %+v %v", st, u.dateien())
	}
}

// Zwei Zugriffe direkt nacheinander dürfen sich nicht für «hängt noch» halten.
func TestOeffnenDirektNacheinander(t *testing.T) {
	u := aufbau(t)
	for i := range 2000 {
		root, err := u.oeffnen()
		if err != nil {
			t.Fatalf("Zugriff %d: %v", i, err)
		}
		root.Close()
	}
}

func TestOrdnername(t *testing.T) {
	m := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	for _, f := range []struct{ firma, titel, soll string }{
		{"Muster AG", "Entwickler", "2027-01 Muster AG Entwickler"},
		{"../../etc", "a/b\\c:d*?", "2027-01 etc a b c d"},
		{"", "...", "2027-01 Ohne Firma Ohne Titel"},
		{"A\x00B\n", "x\u202ey", "2027-01 A B x y"},
	} {
		if got := ordnername(m, f.firma, f.titel); got != f.soll {
			t.Errorf("%q, %q: %q, erwartet %q", f.firma, f.titel, got, f.soll)
		}
	}
	if got := ordnername(m, strings.Repeat("ü", 300), strings.Repeat("語", 300)); len(got) > maxOrdnernameByte || !strings.HasPrefix(got, "2027-01 ü") {
		t.Errorf("zu lang: %d Bytes", len(got))
	}
}

func TestSicherungen(t *testing.T) {
	u := aufbau(t)
	for _, n := range []string{"stellwerk-20270101.db", "stellwerk-20270102.db", "stellwerk-20270103.db", "fremd.txt"} {
		u.schreibe(filepath.Join(u.BackupOrdner, n), n)
	}
	u.schreibe(filepath.Join(u.Ordner, "Sicherung", "eigene-datei.db"), "bleibt")
	u.Abgleichen(context.Background())
	eintraege, err := os.ReadDir(filepath.Join(u.Ordner, "Sicherung"))
	if err != nil {
		t.Fatal(err)
	}
	var namen []string
	for _, e := range eintraege {
		namen = append(namen, e.Name())
	}
	if !slices.Equal(namen, []string{"eigene-datei.db", "stellwerk-20270102.db", "stellwerk-20270103.db"}) {
		t.Fatalf("Sicherungen: %v", namen)
	}
}

func TestBeilagenListeUndWahl(t *testing.T) {
	u := aufbau(t, "Zeugnis.pdf")
	ctx := context.Background()
	u.schreibe(filepath.Join(u.Ordner, "Beilagen", "getarnt.pdf"), "<html>kein PDF</html>")
	u.schreibe(filepath.Join(u.Ordner, "Beilagen", "notiz.txt"), "x")
	u.schreibe(filepath.Join(u.Ordner, "Beilagen", "Foto.PNG"), "\x89PNG\r\n\x1a\n....")
	u.schreibe(filepath.Join(u.Ordner, "geheim.pdf"), "%PDF-1.4 ausserhalb")
	liste, err := u.Beilagen()
	if err != nil || len(liste) != 2 || liste[0].Name != "Foto.PNG" || liste[1].Name != "Zeugnis.pdf" {
		t.Fatalf("Liste: %+v %v", liste, err)
	}
	for _, namen := range [][]string{{"../geheim.pdf"}, {"getarnt.pdf"}, {"Zeugnis.pdf", "Zeugnis.pdf"}, make([]string, 21)} {
		if grund, err := u.BeilagenPruefen(namen); err != nil || grund == "" {
			t.Errorf("%q müsste abgelehnt werden (%v)", namen, err)
		}
	}

	it, bau := u.stelle("Muster AG", "Entwickler"), u.stelle("Bau AG", "Maurer")
	if w, err := u.Wahl(ctx, it); err != nil || w.Herkunft != model.BeilagenStandard || !slices.Equal(w.Namen, []string{"Zeugnis.pdf"}) {
		t.Errorf("IT-Stelle: %+v %v", w, err)
	}
	if w, err := u.Wahl(ctx, bau); err != nil || w.Herkunft != model.BeilagenKeine || len(w.Namen) != 0 {
		t.Errorf("andere Stelle: %+v %v", w, err)
	}
	// Bewusst keine Beilagen ist etwas anderes als «nichts gewählt».
	if err := u.Store.BeilagenSetzen(ctx, it, []string{}); err != nil {
		t.Fatal(err)
	}
	if w, _ := u.Wahl(ctx, it); w.Herkunft != model.BeilagenEigene || len(w.Namen) != 0 {
		t.Errorf("bewusst keine: %+v", w)
	}

	// Fehlt eine gewählte Beilage, gibt es einen Fehler, nie eine Bewerbung ohne sie.
	if err := u.Store.BeilagenSetzen(ctx, it, []string{"Zeugnis.pdf", "Weg.pdf"}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Holen(ctx, it, t.TempDir()); err == nil || !strings.Contains(err.Error(), "Weg.pdf") {
		t.Errorf("fehlende Beilage: %v", err)
	}
	if err := u.Store.BeilagenSetzen(ctx, it, []string{"Zeugnis.pdf", "Foto.PNG"}); err != nil {
		t.Fatal(err)
	}
	pfade, err := u.Holen(ctx, it, t.TempDir())
	if err != nil || len(pfade) != 2 || filepath.Base(pfade[0]) != "Zeugnis.pdf" {
		t.Errorf("Holen: %v %v", pfade, err)
	}
}

func TestLinkAusDerAblageHinaus(t *testing.T) {
	u := aufbau(t)
	fremd := filepath.Join(t.TempDir(), "fremd.pdf")
	u.schreibe(fremd, "%PDF-1.4 fremd")
	if err := os.Symlink(fremd, filepath.Join(u.Ordner, "Beilagen", "link.pdf")); err != nil {
		t.Skip("Links sind hier nicht erlaubt:", err)
	}
	if liste, err := u.Beilagen(); err != nil || len(liste) != 1 {
		t.Fatalf("Link gelistet: %+v %v", liste, err)
	}
}

func TestAusgeschaltet(t *testing.T) {
	d := Neu(Angaben{Ordner: "  "})
	d.Vormerken(context.Background(), 1) // ohne Store: darf ihn nicht anfassen
	d.Laufend(context.Background())      // kehrt sofort zurück
	if st, err := d.Stand(context.Background()); err != nil || st.Eingerichtet {
		t.Fatalf("%+v %v", st, err)
	}
}
