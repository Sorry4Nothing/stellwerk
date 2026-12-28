package config

import (
	"fmt"
	"net"
	"strings"
)

// Versand sind die Angaben zum Verschicken von Bewerbungen. Benutzer und App-Passwort sind die des Postfachs.
type Versand struct {
	Host     string // SMTP-Server mit Port: 465 mit TLS ab der ersten Zeile, sonst STARTTLS (Pflicht)
	User     string // Anmeldename und zugleich Absender
	Passwort string // App-Passwort, nie loggen
	Modus    string // «aus», «test» oder «ein»
}

func versandLaden(env func(string) string, m Mail) (Versand, error) {
	v := Versand{
		Host: vorgabe(strings.TrimSpace(env("STELLWERK_SMTP_HOST")), "smtp.gmail.com:465"),
		User: m.User, Passwort: m.Passwort,
		Modus: vorgabe(strings.ToLower(strings.TrimSpace(env("STELLWERK_VERSAND"))), "aus"),
	}
	if v.Modus != "aus" && v.Modus != "test" && v.Modus != "ein" {
		return v, fmt.Errorf("STELLWERK_VERSAND %q ungültig, erwartet aus, test oder ein", v.Modus)
	}
	if _, _, err := net.SplitHostPort(v.Host); err != nil {
		return v, fmt.Errorf("STELLWERK_SMTP_HOST %q ungültig, erwartet Server und Port wie smtp.gmail.com:465", v.Host)
	}
	return v, nil
}
