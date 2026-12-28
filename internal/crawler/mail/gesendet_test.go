package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
)

func TestGesendet(t *testing.T) {
	s := neuerServer(t, 0)
	for ordner, id := range map[string]string{"Gesendete Objekte": "raus@example.com", "INBOX": "eingang@example.com"} {
		roh := "Message-ID: <" + id + ">\r\nSubject: Bewerbung\r\n\r\nText\r\n"
		if _, err := s.user.Append(ordner, literal{bytes.NewReader([]byte(roh))}, &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	a := neu(config.Mail{Host: s.addr, User: testUser, Passwort: testPasswort}, nil, Optionen{})
	a.opt.tlsTest = &tls.Config{RootCAs: s.pool}
	for id, soll := range map[string]bool{"raus@example.com": true, "eingang@example.com": false, "fehlt@example.com": false} {
		if da, err := gesendet(context.Background(), a, id); err != nil || da != soll {
			t.Errorf("%s: %v %v", id, da, err)
		}
	}
	if len(s.rec.verboten) > 0 {
		t.Errorf("Postfach verändert: %v", s.rec.verboten)
	}
	a.k.Passwort = "falsch"
	if _, err := gesendet(context.Background(), a, "raus@example.com"); err == nil {
		t.Error("ohne Anmeldung darf es keine Antwort geben")
	}
}
