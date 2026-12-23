package config

import "strings"

// Mail sind die Zugangsdaten zum Postfach für die Job-Mails. Alles nur aus der Umgebung.
type Mail struct {
	Host     string   // IMAP-Server mit Port, Vorgabe imap.gmail.com:993; immer verschlüsselt (TLS)
	User     string   // Anmeldename
	Passwort string   // App-Passwort, nie loggen
	Ordner   string   // Ordner, Vorgabe INBOX
	Absender []string // erlaubte Absender: eine Adresse, oder ein Name ohne @ als Domain
}

// Eingerichtet ist wahr, wenn Anmeldename, Passwort und mindestens ein Absender gesetzt sind.
// Sonst bleibt die Quelle aus: kein Adapter, keine Verbindung.
func (m Mail) Eingerichtet() bool {
	return m.User != "" && m.Passwort != "" && len(m.Absender) > 0
}

func mailLaden(env func(string) string) Mail {
	m := Mail{
		Host:     vorgabe(strings.TrimSpace(env("STELLWERK_MAIL_HOST")), "imap.gmail.com:993"),
		User:     strings.TrimSpace(env("STELLWERK_MAIL_USER")),
		Passwort: env("STELLWERK_MAIL_PASSWORT"),
		Ordner:   vorgabe(strings.TrimSpace(env("STELLWERK_MAIL_ORDNER")), "INBOX"),
	}
	for _, a := range strings.Split(env("STELLWERK_MAIL_ABSENDER"), ",") {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			m.Absender = append(m.Absender, a)
		}
	}
	return m
}
