package versand

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
)

// smtpServer spricht gerade genug SMTP. antworten ersetzt die Antwort auf einen Befehl; «ab» trennt die Verbindung.
func smtpServer(t *testing.T, verschluesselt bool, antworten map[string]string) (addr string, conf *tls.Config, daten chan string) {
	t.Helper()
	zert := httptest.NewUnstartedServer(nil)
	zert.StartTLS() // liefert nur ein Testzertifikat für 127.0.0.1
	t.Cleanup(zert.Close)
	pool := x509.NewCertPool()
	pool.AddCert(zert.Certificate())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if verschluesselt {
		ln = tls.NewListener(ln, &tls.Config{Certificates: zert.TLS.Certificates})
	}
	t.Cleanup(func() { ln.Close() })
	daten = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		sag := func(befehl, s string) bool {
			if a, ok := antworten[befehl]; ok {
				s = a
			}
			if s == "ab" {
				return false
			}
			_, err := io.WriteString(conn, s+"\r\n")
			return err == nil
		}
		if !sag("GRUSS", "220 test") {
			return
		}
		for {
			zeile, err := r.ReadString('\n')
			if err != nil {
				return
			}
			befehl := strings.ToUpper(strings.Fields(zeile + " x")[0])
			ok := true
			switch befehl {
			case "EHLO":
				ok = sag(befehl, "250-test\r\n250 AUTH PLAIN")
			case "AUTH":
				ok = sag(befehl, "235 ok")
			case "DATA":
				if ok = sag(befehl, "354 los"); !ok || antworten[befehl] != "" {
					break
				}
				var b strings.Builder
				for {
					z, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if z == ".\r\n" {
						break
					}
					b.WriteString(strings.TrimPrefix(z, "."))
				}
				daten <- b.String()
				ok = sag("PUNKT", "250 angenommen")
			default:
				ok = sag(befehl, "250 ok")
			}
			if !ok {
				return
			}
		}
	}()
	return ln.Addr().String(), &tls.Config{RootCAs: pool}, daten
}

func TestSmtpAntworten(t *testing.T) {
	for name, f := range map[string]struct {
		antworten map[string]string
		soll      string // gut, abgelehnt, unklar
	}{
		"alles gut":                      {nil, "gut"},
		"Abmelden scheitert":             {map[string]string{"QUIT": "ab"}, "gut"},
		"falsches Passwort":              {map[string]string{"AUTH": "535 nein"}, "abgelehnt"},
		"Empfänger unbekannt":            {map[string]string{"RCPT": "550 weg"}, "abgelehnt"},
		"Verbindung vor dem Inhalt weg":  {map[string]string{"DATA": "ab"}, "abgelehnt"},
		"nach dem Inhalt abgelehnt":      {map[string]string{"PUNKT": "552 zu gross"}, "abgelehnt"},
		"Verbindung nach dem Inhalt weg": {map[string]string{"PUNKT": "ab"}, "unklar"},
	} {
		t.Run(name, func(t *testing.T) {
			addr, conf, _ := smtpServer(t, true, f.antworten)
			ctx, ende := context.WithTimeout(context.Background(), 10*time.Second)
			defer ende()
			err := smtpVersand{config.Versand{Host: addr, User: "ich@muster.example", Passwort: "geheim"}, conf}.senden(ctx, "ich@muster.example", "an@muster.example", []byte("Subject: x\r\n\r\ny\r\n"))
			var ab *Abgelehnt
			var unklar *unklarFehler
			got := "gut"
			if errors.As(err, &ab) {
				got = "abgelehnt"
			} else if errors.As(err, &unklar) {
				got = "unklar"
			} else if err != nil {
				got = err.Error()
			}
			if got != f.soll {
				t.Fatalf("erwartet %s, bekam %s (%v)", f.soll, got, err)
			}
		})
	}
}

// Ohne STARTTLS geht weder Passwort noch Mail raus.
func TestSmtpNieUnverschluesselt(t *testing.T) {
	addr, _, daten := smtpServer(t, false, nil)
	err := smtpVersand{config.Versand{Host: addr, User: "ich@muster.example", Passwort: "geheim"}, nil}.senden(context.Background(), "ich@muster.example", "an@muster.example", []byte("x"))
	if err == nil || len(daten) != 0 {
		t.Fatal("unverschlüsselt gesendet")
	}
}

func TestMailBauen(t *testing.T) {
	pdf := bytes.Repeat([]byte("%PDF ü "), 500)
	roh, err := bauen(mailAngaben{ID: "abc@muster.example", Name: "Jörg Müller", Von: "ich@muster.example", An: "an@muster.example",
		Betreff: "Bewerbung als Köchin", Text: "Grüezi\n\n.Punkt am Anfang", Datei: "Bewerbung Jörg Müller.pdf", PDF: pdf, Datum: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := mail.CreateReader(bytes.NewReader(roh))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.Header.MessageID()
	betreff, _ := r.Header.Subject()
	an, _ := r.Header.AddressList("To")
	if id != "abc@muster.example" || betreff != "Bewerbung als Köchin" || len(an) != 1 || an[0].Address != "an@muster.example" {
		t.Fatalf("Kopf: %s %s %v", id, betreff, an)
	}
	text, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(text.Body); string(b) != "Grüezi\r\n\r\n.Punkt am Anfang\r\n" {
		t.Fatalf("Text: %q", b)
	}
	anhang, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	name, _ := anhang.Header.(*mail.AttachmentHeader).Filename()
	if b, _ := io.ReadAll(anhang.Body); name != "Bewerbung Jörg Müller.pdf" || !bytes.Equal(b, pdf) {
		t.Fatalf("Anhang: %s, %d Bytes", name, len(b))
	}
	for _, z := range bytes.Split(roh, []byte("\r\n")) {
		if len(z) > 998 || bytes.ContainsAny(z, "\r\n") {
			t.Fatalf("ungültige Zeile: %d Zeichen", len(z))
		}
	}
}
