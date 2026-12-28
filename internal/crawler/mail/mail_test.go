package mail

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

const (
	testUser     = "nutzer@example.com"
	testPasswort = "app-passwort-nur-im-test"
)

// aufzeichnung merkt sich, was der Adapter am Testserver getan hat.
type aufzeichnung struct {
	mu          sync.Mutex
	selects     []bool   // je SELECT/EXAMINE: war es schreibgeschützt?
	verboten    []string // jede Änderung am Postfach
	ohneGroesse bool     // die Suche ignoriert «Smaller», damit die Grenze im Code greift
}

func (r *aufzeichnung) merke(was string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.verboten = append(r.verboten, was)
}

// sitzung reicht alles an den Speicherserver weiter und zeichnet auf.
type sitzung struct {
	imapserver.SessionIMAP4rev2
	rec *aufzeichnung
}

func (s *sitzung) Select(m string, o *imap.SelectOptions) (*imap.SelectData, error) {
	s.rec.mu.Lock()
	s.rec.selects = append(s.rec.selects, o != nil && o.ReadOnly)
	s.rec.mu.Unlock()
	return s.SessionIMAP4rev2.Select(m, o)
}

func (s *sitzung) Search(k imapserver.NumKind, c *imap.SearchCriteria, o *imap.SearchOptions) (*imap.SearchData, error) {
	if s.rec.ohneGroesse {
		c.Smaller = 0
	}
	return s.SessionIMAP4rev2.Search(k, c, o)
}

// List nennt das Merkmal \Sent, das der Speicherserver nicht kennt, und nur auf Nachfrage.
func (s *sitzung) List(w *imapserver.ListWriter, _ string, _ []string, o *imap.ListOptions) error {
	gesendet := &imap.ListData{Mailbox: "Gesendete Objekte", Delim: '/'}
	if o.ReturnSpecialUse {
		gesendet.Attrs = []imap.MailboxAttr{imap.MailboxAttrSent}
	}
	return errors.Join(w.WriteList(&imap.ListData{Mailbox: "INBOX", Delim: '/'}), w.WriteList(gesendet))
}

func (s *sitzung) Store(w *imapserver.FetchWriter, n imap.NumSet, f *imap.StoreFlags, o *imap.StoreOptions) error {
	s.rec.merke("STORE")
	return s.SessionIMAP4rev2.Store(w, n, f, o)
}
func (s *sitzung) Expunge(w *imapserver.ExpungeWriter, u *imap.UIDSet) error {
	s.rec.merke("EXPUNGE")
	return s.SessionIMAP4rev2.Expunge(w, u)
}
func (s *sitzung) Copy(n imap.NumSet, d string) (*imap.CopyData, error) {
	s.rec.merke("COPY")
	return s.SessionIMAP4rev2.Copy(n, d)
}
func (s *sitzung) Append(m string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	s.rec.merke("APPEND")
	return s.SessionIMAP4rev2.Append(m, r, o)
}
func (s *sitzung) Create(m string, o *imap.CreateOptions) error {
	s.rec.merke("CREATE")
	return s.SessionIMAP4rev2.Create(m, o)
}
func (s *sitzung) Delete(m string) error {
	s.rec.merke("DELETE")
	return s.SessionIMAP4rev2.Delete(m)
}
func (s *sitzung) Rename(a, b string, o *imap.RenameOptions) error {
	s.rec.merke("RENAME")
	return s.SessionIMAP4rev2.Rename(a, b, o)
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return int64(l.Len()) }

// testServer ist ein IMAP-Server im Speicher mit TLS und selbst ausgestelltem Zertifikat.
type testServer struct {
	addr string
	cert tls.Certificate
	pool *x509.CertPool
	user *imapmemserver.User
	rec  *aufzeichnung
}

// neuerServer startet den Server. vorher legt so viele Ordner vor INBOX an: INBOX bekommt dann
// eine andere UIDVALIDITY.
func neuerServer(t *testing.T, vorher int) *testServer {
	t.Helper()
	schluessel, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	vorlage := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, vorlage, vorlage, &schluessel.PublicKey, schluessel)
	if err != nil {
		t.Fatal(err)
	}
	zert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(zert)

	mem := imapmemserver.New()
	u := imapmemserver.NewUser(testUser, testPasswort)
	for i := range vorher {
		u.Create("Ordner"+string(rune('A'+i)), nil)
	}
	if err := u.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	if err := u.Create("Gesendete Objekte", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(u)
	rec := &aufzeichnung{}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &sitzung{mem.NewSession().(imapserver.SessionIMAP4rev2), rec}, nil, nil
		},
		InsecureAuth: true,
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}, imap.CapSpecialUse: {}},
		Logger:       log.New(io.Discard, "", 0),
	})
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: schluessel}}})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return &testServer{addr: ln.Addr().String(), cert: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: schluessel}, pool: pool, user: u, rec: rec}
}

// ablegen legt eine Mail aus testdata/ in den Posteingang.
func (s *testServer) ablegen(t *testing.T, datei string, alter time.Duration) {
	t.Helper()
	roh, err := os.ReadFile(filepath.Join("testdata", datei))
	if err != nil {
		t.Fatal(err)
	}
	s.ablegenRoh(t, strings.ReplaceAll(string(roh), "\r\n", "\n"), alter)
}

func (s *testServer) ablegenRoh(t *testing.T, text string, alter time.Duration) {
	t.Helper()
	text = strings.ReplaceAll(text, "\n", "\r\n") // IMAP verlangt CRLF
	_, err := s.user.Append("INBOX", literal{bytes.NewReader([]byte(text))}, &imap.AppendOptions{Time: time.Now().Add(-alter)})
	if err != nil {
		t.Fatal(err)
	}
}

func neuerStore(t *testing.T) (*store.Store, model.Quelle) {
	t.Helper()
	d, err := db.Oeffnen(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := store.New(d)
	q, err := st.QuelleAnlegen(context.Background(), "Job-Mails", model.ArtMail, "")
	if err != nil {
		t.Fatal(err)
	}
	return st, q
}

func adapterFuer(s *testServer, st *store.Store, absender ...string) *adapter {
	return neu(config.Mail{Host: s.addr, User: testUser, Passwort: testPasswort, Ordner: "INBOX", Absender: absender},
		st, Optionen{tlsTest: &tls.Config{RootCAs: s.pool}, limit: 10 * time.Second})
}

func titel(stellen []model.NeueStelle) []string {
	var t []string
	for _, s := range stellen {
		t = append(t, s.Titel)
	}
	slices.Sort(t)
	return t
}

func TestLiestNurErlaubteAbsender(t *testing.T) {
	s := neuerServer(t, 0)
	for _, d := range []string{"alert_qp.eml", "alert_base64.eml", "nur_text.eml", "fremd.eml"} {
		s.ablegen(t, d, time.Hour)
	}
	st, q := neuerStore(t)

	stellen, err := adapterFuer(s, st, "alerts@example.com").Suchen(context.Background(), q, nil, config.Suche{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := titel(stellen), []string{"Applikationsentwickler Java", "Systemtechniker Büro (m/w/d)", "iOS Entwickler / in Zürich"}; !slices.Equal(got, want) {
		t.Fatalf("Titel %q, erwartet %q", got, want)
	}
	for _, st := range stellen {
		if st.Titel == "Systemtechniker Büro (m/w/d)" {
			if st.URL != "https://jobs.example.com/job/1001" || st.PensumMin != 80 || st.PensumMax != 100 || st.Firma != "" || st.Ort != "" {
				t.Errorf("Stelle 1001: %+v", st)
			}
		}
	}

	// Ein Absender nur als Domain: dann kommt nur die andere Mail.
	st2, q2 := neuerStore(t)
	stellen, err = adapterFuer(s, st2, "example.org").Suchen(context.Background(), q2, nil, config.Suche{})
	if err != nil || len(stellen) != 1 || stellen[0].Titel != "Fremde Stelle" {
		t.Fatalf("Domain-Absender: %v %+v", err, stellen)
	}
}

func TestAbsenderPruefungImCode(t *testing.T) {
	a := neu(config.Mail{Absender: []string{"alerts@example.com", "example.net"}}, nil, Optionen{})
	for adresse, erwartet := range map[string]bool{
		"alerts@example.com":               true,
		"ALERTS@example.com":               true,
		"andere@example.com":               false,
		"alerts@example.com.boese.example": false,
		"x@example.net":                    true,
		"x@mail.example.net":               true,
		"x@badexample.net":                 false,
		"":                                 false,
		"kein adresse":                     false,
	} {
		if got := a.absenderErlaubt(adresse); got != erwartet {
			t.Errorf("%q: %v, erwartet %v", adresse, got, erwartet)
		}
	}
}

func TestNurLesenKeineFlags(t *testing.T) {
	s := neuerServer(t, 0)
	s.ablegen(t, "alert_qp.eml", time.Hour)
	s.ablegen(t, "alert_base64.eml", time.Hour)
	st, q := neuerStore(t)
	if stellen, err := adapterFuer(s, st, "alerts@example.com").Suchen(context.Background(), q, nil, config.Suche{}); err != nil || len(stellen) != 3 {
		t.Fatalf("Lauf: %v %d", err, len(stellen))
	}

	s.rec.mu.Lock()
	verboten, selects := slices.Clone(s.rec.verboten), slices.Clone(s.rec.selects)
	s.rec.mu.Unlock() // flagsLesen öffnet selbst den Ordner und zeichnet auf
	if len(verboten) != 0 {
		t.Errorf("Änderungen am Postfach: %v", verboten)
	}
	if len(selects) == 0 {
		t.Fatal("Ordner wurde nicht geöffnet")
	}
	for _, nurLesen := range selects {
		if !nurLesen {
			t.Error("Ordner nicht mit EXAMINE geöffnet")
		}
	}
	// Kein \Seen und keine Mail verschwunden.
	flags, anzahl := flagsLesen(t, s, false)
	if anzahl != 2 {
		t.Errorf("Mails im Ordner: %d", anzahl)
	}
	for _, f := range flags {
		if slices.Contains(f, imap.FlagSeen) {
			t.Errorf("Mail als gelesen markiert: %v", f)
		}
	}
}

// Die Kontrolle für den Test oben: ein Abruf ohne PEEK setzt \Seen im Testserver. Sonst wäre
// «kein \Seen» ein leerer Befund.
func TestKontrolleSeenWirdErkannt(t *testing.T) {
	s := neuerServer(t, 0)
	s.ablegen(t, "alert_qp.eml", time.Hour)
	flagsLesen(t, s, true)
	flags, _ := flagsLesen(t, s, false)
	if len(flags) != 1 || !slices.Contains(flags[0], imap.FlagSeen) {
		t.Fatalf("Der Testserver müsste \\Seen zeigen: %v", flags)
	}
}

// flagsLesen meldet die Flags aller Mails; mit lesen=true wird vorher eine Mail ohne PEEK geholt.
func flagsLesen(t *testing.T, s *testServer, lesen bool) ([][]imap.Flag, int) {
	t.Helper()
	c, err := imapclient.DialTLS(s.addr, &imapclient.Options{TLSConfig: &tls.Config{RootCAs: s.pool}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(testUser, testPasswort).Wait(); err != nil {
		t.Fatal(err)
	}
	sel, err := c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		t.Fatal(err)
	}
	if sel.NumMessages == 0 {
		return nil, 0
	}
	alle := imap.SeqSetNum(1)
	alle.AddRange(1, sel.NumMessages)
	if lesen {
		if _, err := c.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{{}}}).Collect(); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := c.Fetch(alle, &imap.FetchOptions{Flags: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	var flags [][]imap.Flag
	for _, m := range msgs {
		flags = append(flags, m.Flags)
	}
	return flags, int(sel.NumMessages)
}

func TestZweiterLaufLegtNichtsDoppeltAn(t *testing.T) {
	ctx := context.Background()
	s := neuerServer(t, 0)
	s.ablegen(t, "alert_qp.eml", time.Hour)
	s.ablegen(t, "alert_base64.eml", time.Hour)
	st, q := neuerStore(t)
	a := adapterFuer(s, st, "alerts@example.com")

	erste, err := a.Suchen(ctx, q, nil, config.Suche{})
	if err != nil || len(erste) != 3 {
		t.Fatalf("erster Lauf: %v %d", err, len(erste))
	}
	for _, n := range erste {
		if _, neu, err := st.StelleSpeichern(ctx, n); err != nil || !neu {
			t.Fatalf("speichern: neu=%v err=%v", neu, err)
		}
	}
	zweite, err := a.Suchen(ctx, q, nil, config.Suche{})
	if err != nil || len(zweite) != 0 {
		t.Fatalf("zweiter Lauf: %v %d", err, len(zweite))
	}
	// Selbst wenn dieselben Stellen nochmals ankämen: die Datenbank erkennt sie am Link.
	for _, n := range erste {
		if _, neu, err := st.StelleSpeichern(ctx, n); err != nil || neu {
			t.Fatalf("Dublette: neu=%v err=%v", neu, err)
		}
	}
	// Eine neue Mail kommt beim nächsten Lauf dazu, die alten nicht.
	s.ablegenRoh(t, "From: alerts@example.com\nMessage-ID: <neu-1@example.com>\nContent-Type: text/html\n\n<a href=\"https://jobs.example.com/job/4711\">Netzwerktechniker</a>\n", time.Minute)
	dritte, err := a.Suchen(ctx, q, nil, config.Suche{})
	if err != nil || len(dritte) != 1 || dritte[0].Titel != "Netzwerktechniker" {
		t.Fatalf("dritter Lauf: %v %+v", err, dritte)
	}
}

func TestGeaenderteUIDValidityLegtNichtsDoppeltAn(t *testing.T) {
	ctx := context.Background()
	st, q := neuerStore(t)
	s1 := neuerServer(t, 0)
	s1.ablegen(t, "alert_qp.eml", time.Hour)
	if stellen, err := adapterFuer(s1, st, "alerts@example.com").Suchen(ctx, q, nil, config.Suche{}); err != nil || len(stellen) != 2 {
		t.Fatalf("erster Lauf: %v %d", err, len(stellen))
	}
	// Derselbe Posteingang, aber der Server vergibt alles neu (andere UIDVALIDITY): die Message-ID zählt.
	s2 := neuerServer(t, 1)
	s2.ablegen(t, "alert_qp.eml", time.Hour)
	stellen, err := adapterFuer(s2, st, "alerts@example.com").Suchen(ctx, q, nil, config.Suche{})
	if err != nil || len(stellen) != 0 {
		t.Fatalf("nach UIDVALIDITY-Wechsel: %v %d", err, len(stellen))
	}
}

func TestAltesUndKaputtesBrichtDenLaufNichtAb(t *testing.T) {
	s := neuerServer(t, 0)
	s.ablegen(t, "kaputt.eml", time.Hour)
	s.ablegen(t, "alert_base64.eml", time.Hour)
	s.ablegen(t, "alert_qp.eml", 40*24*time.Hour) // älter als 30 Tage: wird nicht gelesen
	// Eine zu grosse Mail. Die Suche des Testservers lässt sie durch, die Grenze im Code muss greifen.
	s.rec.ohneGroesse = true
	s.ablegenRoh(t, "From: alerts@example.com\nMessage-ID: <gross-1@example.com>\nContent-Type: text/html\n\n<a href=\"https://jobs.example.com/job/8888\">Zu grosse Stelle</a>"+strings.Repeat(" x", 20000), time.Hour)
	st, q := neuerStore(t)

	a := adapterFuer(s, st, "alerts@example.com")
	a.opt.MaxBytes = 5000
	stellen, err := a.Suchen(context.Background(), q, nil, config.Suche{})
	if err != nil {
		t.Fatalf("ein schlechter Brief darf den Lauf nicht abbrechen: %v", err)
	}
	if got := titel(stellen); !slices.Equal(got, []string{"iOS Entwickler / in Zürich"}) {
		t.Fatalf("Titel %q", got)
	}
}

func TestOhneZugangsdatenKeineVerbindung(t *testing.T) {
	// Eine Adresse, an der niemand lauscht: ein Verbindungsversuch würde scheitern und einen Fehler geben.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	for _, k := range []config.Mail{
		{Host: addr},
		{Host: addr, User: testUser, Passwort: testPasswort}, // kein Absender
		{Host: addr, User: testUser, Absender: []string{"alerts@example.com"}},
	} {
		stellen, err := neu(k, nil, Optionen{}).Suchen(context.Background(), model.Quelle{ID: 1}, nil, config.Suche{})
		if err != nil || stellen != nil {
			t.Errorf("%+v: err=%v stellen=%v", k, err, stellen)
		}
	}
}

func TestPasswortNieImFehlertext(t *testing.T) {
	ctx := context.Background()
	st, q := neuerStore(t)

	// Falsches Passwort.
	s := neuerServer(t, 0)
	a := adapterFuer(s, st, "alerts@example.com")
	a.k.Passwort = "falsches-passwort-xyz"
	_, err := a.Suchen(ctx, q, nil, config.Suche{})
	if err == nil || strings.Contains(err.Error(), "falsches-passwort-xyz") || !strings.Contains(err.Error(), "Anmeldung abgelehnt") {
		t.Errorf("falsches Passwort: %v", err)
	}

	// Nichts erreichbar.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	a = neu(config.Mail{Host: addr, User: testUser, Passwort: testPasswort, Absender: []string{"alerts@example.com"}}, st, Optionen{limit: 2 * time.Second})
	if _, err := a.Suchen(ctx, q, nil, config.Suche{}); err == nil || strings.Contains(err.Error(), testPasswort) {
		t.Errorf("nicht erreichbar: %v", err)
	}

	// Ein Server, der das Passwort in seine Antwort schreiben würde.
	a = adapterFuer(s, st, "alerts@example.com")
	if err := a.fehler("Test", &imap.Error{Type: imap.StatusResponseTypeNo, Text: "kenne " + testPasswort + " nicht"}); strings.Contains(err.Error(), testPasswort) {
		t.Errorf("Passwort im Fehlertext: %v", err)
	}
}

func TestZertifikatWirdGeprueft(t *testing.T) {
	s := neuerServer(t, 0)
	st, q := neuerStore(t)
	// Ohne das Testzertifikat als vertrauenswürdig: die Verbindung muss scheitern, nie unverschlüsselt weiterlaufen.
	a := neu(config.Mail{Host: s.addr, User: testUser, Passwort: testPasswort, Absender: []string{"alerts@example.com"}}, st, Optionen{limit: 5 * time.Second})
	_, err := a.Suchen(context.Background(), q, nil, config.Suche{})
	if err == nil || !strings.Contains(err.Error(), "Verbindung fehlgeschlagen") || strings.Contains(err.Error(), testPasswort) {
		t.Fatalf("unbekanntes Zertifikat: %v", err)
	}
}

func TestHaengenderServerBrichtAb(t *testing.T) {
	// TLS steht, aber der Server sagt nie etwas: der Lauf muss am Zeitlimit enden.
	s := neuerServer(t, 0)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{s.cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(io.Discard, c) }() // Handshake läuft beim ersten Lesen, danach kommt nie eine Begrüssung
		}
	}()
	st, q := neuerStore(t)
	a := neu(config.Mail{Host: ln.Addr().String(), User: testUser, Passwort: testPasswort, Absender: []string{"alerts@example.com"}}, st,
		Optionen{tlsTest: &tls.Config{RootCAs: s.pool}, limit: 1500 * time.Millisecond})
	start := time.Now()
	if _, err := a.Suchen(context.Background(), q, nil, config.Suche{}); err == nil {
		t.Fatal("erwartet einen Fehler")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("Zeitlimit greift nicht: %v", time.Since(start))
	}
}
