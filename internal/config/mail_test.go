package config

import "testing"

func TestMailLaden(t *testing.T) {
	leer := mailLaden(func(string) string { return "" })
	if leer.Eingerichtet() || leer.Host != "imap.gmail.com:993" || leer.Ordner != "INBOX" {
		t.Fatalf("Vorgaben: %+v", leer)
	}
	env := map[string]string{
		"STELLWERK_MAIL_USER": "me@example.com", "STELLWERK_MAIL_PASSWORT": "geheim",
		"STELLWERK_MAIL_ABSENDER": " Alerts@Example.com, ,example.org ",
	}
	m := mailLaden(func(k string) string { return env[k] })
	if !m.Eingerichtet() || len(m.Absender) != 2 || m.Absender[0] != "alerts@example.com" || m.Absender[1] != "example.org" {
		t.Fatalf("gelesen: %+v", m)
	}
	// Jede der drei Angaben fehlt: die Quelle bleibt aus.
	for _, k := range []string{"STELLWERK_MAIL_USER", "STELLWERK_MAIL_PASSWORT", "STELLWERK_MAIL_ABSENDER"} {
		e := map[string]string{}
		for a, b := range env {
			e[a] = b
		}
		delete(e, k)
		if mailLaden(func(k string) string { return e[k] }).Eingerichtet() {
			t.Errorf("ohne %s darf die Quelle nicht eingerichtet sein", k)
		}
	}
}
