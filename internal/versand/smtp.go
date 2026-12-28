package versand

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
)

type mailAngaben struct {
	ID, Name, Von, An, Betreff, Text, Datei string
	Datum                                   time.Time
	PDF                                     []byte
}

// bauen setzt die Mail zusammen: Text und eine PDF.
func bauen(a mailAngaben) ([]byte, error) {
	var h mail.Header
	h.SetDate(a.Datum)
	h.SetMessageID(a.ID)
	h.SetSubject(a.Betreff)
	h.SetAddressList("From", []*mail.Address{{Name: a.Name, Address: a.Von}})
	h.SetAddressList("To", []*mail.Address{{Address: a.An}})
	var b bytes.Buffer
	w, err := mail.CreateWriter(&b, h)
	if err != nil {
		return nil, err
	}
	var th mail.InlineHeader
	th.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	th.Set("Content-Transfer-Encoding", "quoted-printable")
	t, err := w.CreateSingleInline(th)
	if err != nil {
		return nil, err
	}
	_, err = t.Write([]byte(strings.ReplaceAll(a.Text, "\n", "\r\n") + "\r\n"))
	if err := errors.Join(err, t.Close()); err != nil {
		return nil, err
	}
	var dh mail.AttachmentHeader
	dh.SetContentType("application/pdf", nil)
	dh.Set("Content-Transfer-Encoding", "base64")
	dh.SetFilename(a.Datei)
	d, err := w.CreateAttachment(dh)
	if err != nil {
		return nil, err
	}
	_, err = d.Write(a.PDF)
	if err := errors.Join(err, d.Close(), w.Close()); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// unklarFehler: die Mail war ganz beim Server, seine Antwort fehlt. Vielleicht ist sie raus.
type unklarFehler struct{ ursache error }

func (u *unklarFehler) Error() string { return "Antwort des Mail-Servers fehlt: " + u.ursache.Error() }

type smtpVersand struct {
	k       config.Versand
	tlsTest *tls.Config // nur Tests: Wurzelzertifikat des Testservers
}

// senden übergibt die Mail. Ein *Abgelehnt heisst: sicher nichts verschickt. Ein *unklarFehler heisst: weiss niemand.
// Bis zum abschliessenden Punkt darf der Server nichts zustellen (RFC 5321), darum ist jeder Abbruch davor eindeutig.
func (s smtpVersand) senden(ctx context.Context, von, an string, inhalt []byte) error {
	host, port, err := net.SplitHostPort(s.k.Host)
	if err != nil {
		return &Abgelehnt{Grund: "Die Adresse des Mail-Servers ist ungültig."}
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
	if s.tlsTest != nil {
		conf = s.tlsTest.Clone()
		conf.ServerName = host
	}
	conn, err := (&net.Dialer{Timeout: 30 * time.Second}).DialContext(ctx, "tcp", s.k.Host)
	if err != nil {
		return &Abgelehnt{Grund: "Der Mail-Server ist nicht erreichbar."}
	}
	defer conn.Close()
	if frist, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(frist)
	}
	if port == "465" || s.tlsTest != nil {
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return &Abgelehnt{Grund: "Die verschlüsselte Verbindung zum Mail-Server kam nicht zustande."}
	}
	if _, verschluesselt := c.TLSConnectionState(); !verschluesselt {
		if err := c.StartTLS(conf); err != nil { // ohne TLS geht nichts weiter, auch kein Passwort
			return &Abgelehnt{Grund: "Der Mail-Server bietet keine verschlüsselte Verbindung an."}
		}
	}
	if err := c.Auth(smtp.PlainAuth("", s.k.User, s.k.Passwort, host)); err != nil {
		return &Abgelehnt{Grund: "Die Anmeldung am Mail-Server ist gescheitert. Prüf Benutzer und App-Passwort."}
	}
	if err := c.Mail(von); err != nil {
		return antwort("Der Mail-Server nimmt den Absender nicht an", err)
	}
	if err := c.Rcpt(an); err != nil {
		return antwort("Der Mail-Server nimmt den Empfänger nicht an", err)
	}
	w, err := c.Data()
	if err != nil {
		return antwort("Der Mail-Server nimmt die Mail nicht an", err)
	}
	if _, err := w.Write(inhalt); err != nil {
		return antwort("Die Verbindung brach beim Übertragen ab", err)
	}
	if err := w.Close(); err != nil { // schickt den abschliessenden Punkt und wartet auf die Antwort
		var te *textproto.Error
		if errors.As(err, &te) {
			return antwort("Der Mail-Server hat die Mail abgelehnt", err)
		}
		return &unklarFehler{err}
	}
	_ = c.Quit() // die Mail ist angenommen, das Abmelden ist nur Höflichkeit
	return nil
}

// antwort nennt dem Nutzer nur den Code des Servers, nie dessen Text.
func antwort(was string, err error) error {
	var te *textproto.Error
	if errors.As(err, &te) {
		return &Abgelehnt{Grund: fmt.Sprintf("%s (Code %d).", was, te.Code)}
	}
	return &Abgelehnt{Grund: was + "."}
}
