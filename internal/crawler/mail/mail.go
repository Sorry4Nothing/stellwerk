// Paket mail liest die Job-Alert-Mails aus dem eigenen Postfach (IMAP) und macht
// daraus Stellen. Es braucht kein Sprachmodell.
//
// Regeln, die dieser Adapter einhält:
//   - Nur lesen: Der Ordner wird mit EXAMINE geöffnet, Mails kommen mit BODY.PEEK.
//     Es gibt keinen Aufruf, der Flags setzt, kopiert, verschiebt oder löscht.
//   - Immer TLS mit geprüftem Zertifikat. Es gibt keine Option, das abzuschalten.
//   - Nur Mails der eingestellten Absender, höchstens MaxMails je Lauf, höchstens
//     MaxBytes je Mail, nur die letzten MaxAlter Tage.
//   - Links in den Mails werden nie abgerufen (die Stellenportale verbieten Bots).
//     Sie werden unverändert als Fundort gespeichert.
//   - Kein Mail-Inhalt (Betreff, Absender, Text) und kein Passwort in Logs oder Fehlertexten.
//
// Der Aufbau echter Job-Alert-Mails ist noch nicht belegt: siehe parser.go.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	gomessage "github.com/emersion/go-message"
	gomail "github.com/emersion/go-message/mail"

	// Registriert die Zeichensätze (ISO-8859-1, Windows-1252 u. a.) für go-message.
	_ "github.com/emersion/go-message/charset"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

const (
	// MaxMails je Lauf. Es zählen die neusten Mails, die noch nicht verarbeitet sind.
	MaxMails = 200
	// MaxBytes je Mail. Grössere Mails werden nicht geholt.
	MaxBytes = 2 << 20
	// MaxAlter: ältere Mails werden nicht gesucht.
	MaxAlter = 30 * 24 * time.Hour

	verbindungsLimit = 20 * time.Second // Verbindung und Anmeldung
	laufLimit        = 3 * time.Minute  // der ganze Lauf
)

// Mail ist eine gelesene Mail, soweit der Parser sie braucht.
type Mail struct {
	Absender  string // Adresse aus dem Header From, kleingeschrieben
	MessageID string // ohne spitze Klammern, kann leer sein
	Text      string // erster text/plain-Teil
	HTML      string // erster text/html-Teil
}

// Parser macht aus einer Mail Stellen. Er darf nichts abrufen.
type Parser interface {
	Lesen(Mail) []model.NeueStelle
}

// Merker hält fest, welche Mails schon verarbeitet sind. *store.Store erfüllt ihn.
type Merker interface {
	MailBekannt(ctx context.Context, quelleID int64, uidValidity, uid uint32, messageID string) (bool, error)
	MailMerken(ctx context.Context, quelleID int64, uidValidity, uid uint32, messageID string) error
}

// Optionen stellen den Adapter ein. Null-Werte bedeuten die Vorgabe.
type Optionen struct {
	Parser   Parser        // Vorgabe: LinkParser
	Log      *slog.Logger  // nur Zahlen und Fehlerarten, nie Mail-Inhalte
	MaxBytes int           // nur Tests: kleinere Obergrenze je Mail
	tlsTest  *tls.Config   // nur Tests: Wurzelzertifikat des Testservers
	limit    time.Duration // nur Tests: kurzes Zeitlimit für Verbindung und Lauf
}

type adapter struct {
	k      config.Mail
	merker Merker
	opt    Optionen
}

// Neu liefert den Mail-Adapter. Ohne Anmeldename, Passwort und Absender darf er nicht eingetragen
// werden; fehlt etwas, stellt er trotzdem keine Verbindung her.
func Neu(k config.Mail, m Merker, opt Optionen) crawler.Adapter {
	return neu(k, m, opt)
}

func neu(k config.Mail, m Merker, opt Optionen) *adapter {
	if opt.Parser == nil {
		opt.Parser = LinkParser{}
	}
	if opt.Log == nil {
		opt.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if opt.MaxBytes <= 0 {
		opt.MaxBytes = MaxBytes
	}
	if k.Host == "" {
		k.Host = "imap.gmail.com:993"
	}
	if _, _, err := net.SplitHostPort(k.Host); err != nil {
		k.Host = net.JoinHostPort(k.Host, "993")
	}
	if k.Ordner == "" {
		k.Ordner = "INBOX"
	}
	return &adapter{k: k, merker: m, opt: opt}
}

func (a *adapter) Art() string { return model.ArtMail }

// Teillauf: es zählen nur die letzten Tage, der Runner markiert nichts als abgelaufen.
func (a *adapter) Teillauf() bool { return true }

// fehler baut einen Fehlertext, in dem das Passwort nie vorkommt.
func (a *adapter) fehler(was string, err error) error {
	text := err.Error()
	if a.k.Passwort != "" {
		text = strings.ReplaceAll(text, a.k.Passwort, "***")
	}
	return fmt.Errorf("Mail: %s: %s", was, text)
}

// Suchen liest das Postfach. Q.ID dient nur dazu, verarbeitete Mails zu merken. Der Client des
// Runners und die Suchbegriffe werden nicht gebraucht: die Mails kommen vom Stellenportal selbst.
func (a *adapter) Suchen(ctx context.Context, q model.Quelle, _ *crawler.Client, _ config.Suche) ([]model.NeueStelle, error) {
	if !a.k.Eingerichtet() {
		return nil, nil // keine Zugangsdaten: keine Verbindung
	}
	ctx, abbrechen := context.WithTimeout(ctx, a.zeit(laufLimit))
	defer abbrechen()

	c, err := a.verbinden(ctx)
	if err != nil {
		return nil, err
	}
	// Läuft die Zeit ab, bricht das Schliessen alle hängenden Aufrufe ab.
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	defer c.Close()

	stellen, err := a.lesen(ctx, c, q)
	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("Mail: abgebrochen oder Zeitlimit erreicht: %w", ctx.Err())
	}
	// Abmelden ist nur Höflichkeit, ein Fehler dabei ist egal. Kein CLOSE: das würde in einem
	// Ordner, den man nicht nur lesend geöffnet hat, Mails endgültig löschen.
	c.Logout().Wait()
	return stellen, err
}

func (a *adapter) verbinden(ctx context.Context) (*imapclient.Client, error) {
	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if a.opt.tlsTest != nil {
		tlsConf = a.opt.tlsTest
	}
	// DialTLS: verschlüsselt von der ersten Zeile an, das Zertifikat wird gegen den Hostnamen geprüft.
	c, err := imapclient.DialTLS(a.k.Host, &imapclient.Options{
		TLSConfig: tlsConf,
		Dialer:    &net.Dialer{Timeout: a.zeit(verbindungsLimit)},
	})
	if err != nil {
		return nil, a.fehler("Verbindung fehlgeschlagen", err)
	}
	// Für die Anmeldung gilt dasselbe Limit wie für die Verbindung.
	t := time.AfterFunc(a.zeit(verbindungsLimit), func() { c.Close() })
	defer t.Stop()
	if err := c.Login(a.k.User, a.k.Passwort).Wait(); err != nil {
		c.Close()
		var ie *imap.Error
		if errors.As(err, &ie) {
			// Der Text des Servers wird nicht übernommen.
			return nil, errors.New("Mail: Anmeldung abgelehnt (Benutzer und App-Passwort prüfen)")
		}
		return nil, a.fehler("Anmeldung fehlgeschlagen", err)
	}
	if ctx.Err() != nil {
		c.Close()
		return nil, ctx.Err()
	}
	return c, nil
}

// lesen sucht, holt und liest die neuen Mails.
func (a *adapter) lesen(ctx context.Context, c *imapclient.Client, q model.Quelle) ([]model.NeueStelle, error) {
	// ReadOnly heisst EXAMINE: der Server verbietet dann jede Änderung am Ordner.
	sel, err := c.Select(a.k.Ordner, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, a.fehler("Ordner nicht lesbar", err)
	}

	uids, err := a.suchen(c)
	if err != nil {
		return nil, err
	}

	// Neuste zuerst; schon verarbeitete Mails kosten keinen Abruf.
	slices.SortFunc(uids, func(x, y imap.UID) int { return int(y) - int(x) })
	var offen []imap.UID
	for _, uid := range uids {
		bekannt, err := a.merker.MailBekannt(ctx, q.ID, sel.UIDValidity, uint32(uid), "")
		if err != nil {
			return nil, a.fehler("Merker lesen", err)
		}
		if !bekannt {
			offen = append(offen, uid)
		}
	}
	if len(offen) > MaxMails {
		offen = offen[:MaxMails]
	}

	var stellen []model.NeueStelle
	var uebersprungen, ohneStellen, doppelt, mitStellen int
	for _, uid := range offen {
		if ctx.Err() != nil {
			return stellen, ctx.Err()
		}
		roh, err := a.holen(c, uid)
		if err != nil {
			if ctx.Err() != nil || verbindungWeg(c) { // nicht weiter versuchen
				return stellen, a.fehler("Abruf fehlgeschlagen", err)
			}
			uebersprungen++
			continue
		}
		m, err := a.lesenMail(roh)
		if err != nil || !a.absenderErlaubt(m.Absender) {
			uebersprungen++
			continue
		}
		if m.MessageID != "" {
			if bekannt, err := a.merker.MailBekannt(ctx, q.ID, sel.UIDValidity, uint32(uid), m.MessageID); err != nil {
				return stellen, a.fehler("Merker lesen", err)
			} else if bekannt {
				doppelt++
				if err := a.merker.MailMerken(ctx, q.ID, sel.UIDValidity, uint32(uid), m.MessageID); err != nil {
					return stellen, a.fehler("Merker schreiben", err)
				}
				continue
			}
		}
		gefunden := a.opt.Parser.Lesen(m)
		if len(gefunden) == 0 {
			// Nicht merken: mit einem besseren Parser soll die Mail noch einmal drankommen.
			ohneStellen++
			continue
		}
		if err := a.merker.MailMerken(ctx, q.ID, sel.UIDValidity, uint32(uid), m.MessageID); err != nil {
			return stellen, a.fehler("Merker schreiben", err)
		}
		mitStellen++
		stellen = append(stellen, gefunden...)
	}
	a.opt.Log.Info("Job-Mails gelesen", "gefunden", len(uids), "geholt", len(offen), "mit_stellen", mitStellen,
		"ohne_stellen", ohneStellen, "schon_bekannt", doppelt, "uebersprungen", uebersprungen)
	return stellen, nil
}

func verbindungWeg(c *imapclient.Client) bool {
	select {
	case <-c.Closed():
		return true
	default:
		return false
	}
}

// suchen fragt den Server nach den UIDs: je Absender eine Suche nach dem Header From.
// Die Suche des Servers ist nur die erste Stufe, der Absender wird später nochmals geprüft.
func (a *adapter) suchen(c *imapclient.Client) ([]imap.UID, error) {
	seit := time.Now().Add(-MaxAlter)
	gesehen := map[imap.UID]bool{}
	var uids []imap.UID
	for _, absender := range a.k.Absender {
		d, err := c.UIDSearch(&imap.SearchCriteria{
			Since:   seit,
			Smaller: int64(a.opt.MaxBytes) + 1,
			Header:  []imap.SearchCriteriaHeaderField{{Key: "From", Value: absender}},
		}, nil).Wait()
		if err != nil {
			return nil, a.fehler("Suche fehlgeschlagen", err)
		}
		set, ok := d.All.(imap.UIDSet)
		if !ok {
			continue
		}
		nums, _ := set.Nums()
		for _, u := range nums {
			if !gesehen[u] {
				gesehen[u] = true
				uids = append(uids, u)
			}
		}
	}
	return uids, nil
}

// holen lädt eine Mail mit BODY.PEEK (setzt kein \Seen), höchstens MaxBytes.
func (a *adapter) holen(c *imapclient.Client, uid imap.UID) ([]byte, error) {
	teil := &imap.FetchItemBodySection{
		Peek:    true,
		Partial: &imap.SectionPartial{Offset: 0, Size: int64(a.opt.MaxBytes) + 1},
	}
	cmd := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{teil}})
	defer cmd.Close()
	var roh []byte
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		for item := msg.Next(); item != nil; item = msg.Next() {
			if b, ok := item.(imapclient.FetchItemDataBodySection); ok && b.Literal != nil {
				var err error
				if roh, err = io.ReadAll(io.LimitReader(b.Literal, int64(a.opt.MaxBytes)+1)); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	if len(roh) == 0 {
		return nil, errors.New("leere Antwort")
	}
	if len(roh) > a.opt.MaxBytes {
		return nil, errors.New("Mail zu gross")
	}
	return roh, nil
}

// lesenMail zerlegt eine Mail (MIME, Transferkodierung, Zeichensatz) in Absender, Message-ID,
// Text und HTML. Ein Fehler heisst: die Mail wird übersprungen.
func (a *adapter) lesenMail(roh []byte) (Mail, error) {
	mr, err := gomail.CreateReader(bytes.NewReader(roh))
	if err != nil && !gomessage.IsUnknownCharset(err) {
		return Mail{}, errors.New("Mail nicht lesbar")
	}
	var m Mail
	von, err := mr.Header.AddressList("From")
	if err != nil || len(von) != 1 {
		return Mail{}, errors.New("Absender nicht eindeutig")
	}
	m.Absender = strings.ToLower(von[0].Address)
	m.MessageID, _ = mr.Header.MessageID()

	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil && !gomessage.IsUnknownCharset(err) {
			return Mail{}, errors.New("Mail nicht lesbar")
		}
		h, ok := p.Header.(*gomail.InlineHeader)
		if !ok {
			continue // Anhang
		}
		typ, _, _ := h.ContentType()
		if typ != "text/plain" && typ != "text/html" {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(p.Body, int64(a.opt.MaxBytes)))
		if err != nil {
			return Mail{}, errors.New("Mail nicht lesbar")
		}
		switch {
		case typ == "text/html" && m.HTML == "":
			m.HTML = string(b)
		case typ == "text/plain" && m.Text == "":
			m.Text = string(b)
		}
	}
	return m, nil
}

// absenderErlaubt: die Adresse ist eingetragen, oder ihre Domain (Eintrag ohne @).
func (a *adapter) absenderErlaubt(adresse string) bool {
	adresse = strings.ToLower(strings.TrimSpace(adresse))
	if _, err := mail.ParseAddress(adresse); err != nil {
		return false
	}
	domain := adresse[strings.LastIndex(adresse, "@")+1:]
	for _, e := range a.k.Absender {
		switch {
		case strings.Contains(e, "@"):
			if adresse == e {
				return true
			}
		case domain == e || strings.HasSuffix(domain, "."+e):
			return true
		}
	}
	return false
}

// zeit gibt das Zeitlimit zurück; Tests setzen ein kürzeres.
func (a *adapter) zeit(vorgabe time.Duration) time.Duration {
	if a.opt.limit > 0 {
		return a.opt.limit
	}
	return vorgabe
}
