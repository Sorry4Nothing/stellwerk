package model

import (
	"regexp"
	"strings"
)

// FundstelleInserat ist die Fundstelle eines Bewerbungswegs, der im gespeicherten Inserat-Text steht.
const FundstelleInserat = "Inserat"

const mailMuster = `[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`

var (
	mailImText = regexp.MustCompile(mailMuster)
	mailGanz   = regexp.MustCompile(`^` + mailMuster + `$`)
	// «Bewerbung per E-Mail an x», «Send your application to x»: dazwischen kein Satzende und keine andere Adresse.
	mailBezeichnet = regexp.MustCompile(`(?i)(?:\bbewirb|\bbewerb|\bapply\b|\bapplications?\b)[^.!?\n@]{0,100}\b(?:an|unter|per|via|to|at)\b[^.!?\n@]{0,40}?(` + mailMuster + `)`)
	// «Bewerbung: x», «Bewerbungen an: x»
	mailBeschriftet = regexp.MustCompile(`(?i)\b(?:online-?)?(?:bewerbung(?:en|sadresse)?|application)(?: an| per e-?mail)?\s*:\s*(` + mailMuster + `)`)
	// Die Firma will keine Bewerbung per Mail.
	mailUnerwuenscht = regexp.MustCompile(`(?i)bewerbung[^.!?\n]{0,100}\be?-?mails?\b[^.!?\n]{0,80}\b(?:nicht|keine)\b` +
		`|\b(?:keine\b[^.!?\n]{0,60}|nicht )\bper (?:post (?:oder|und) )?e?-?mail\b` +
		`|\bausschliesslich (?:online|über (?:das|unser) )`)
	rolleBewerbung = regexp.MustCompile(`^(?:bewerbung(?:en)?|jobs?|karriere|career|careers|recruiting|recruitment|stellen)(?:[._\-].*)?$`)
	// Adressen, die nie eine Bewerbung annehmen.
	rolleNie = regexp.MustCompile(`^(?:no-?reply|do-?not-?reply|datenschutz|privacy|dataprotection|dpo|webmaster|postmaster|abuse|newsletter)(?:[._\-].*)?$`)
)

// MailGueltig sagt, ob s genau eine einfache Mail-Adresse ist (ohne Namen, Leerzeichen oder Zeilenumbruch).
func MailGueltig(s string) bool { return len(s) <= 254 && mailGanz.MatchString(s) }

// IstBewerbungsadresse: der Name vor dem @ sagt es selbst (bewerbung@, jobs@, karriere@ ...).
func IstBewerbungsadresse(mail string) bool {
	name, _, _ := strings.Cut(strings.ToLower(mail), "@")
	return rolleBewerbung.MatchString(name)
}

// MailsImText liefert die verschiedenen Mail-Adressen in text, klein geschrieben, in der Reihenfolge des Textes.
// Adressen gesperrter Portale und solche, die nie Bewerbungen annehmen (noreply@, datenschutz@), fehlen.
func MailsImText(text string) []string {
	var aus []string
	gesehen := map[string]bool{}
	for _, m := range mailImText.FindAllString(text, -1) {
		m = strings.ToLower(m)
		name, host, _ := strings.Cut(m, "@")
		if gesehen[m] || !MailGueltig(m) || rolleNie.MatchString(name) || PortalHostGesperrt(host) {
			continue
		}
		gesehen[m] = true
		aus = append(aus, m)
	}
	return aus
}

// BewerbungsMail wählt die Adresse, an die eine Bewerbung geht. weitere sind Adressen, die nicht im sichtbaren
// Text stehen (mailto-Links). Bei mehreren verschiedenen gilt nur eine, die eindeutig als Bewerbungsadresse
// bezeichnet ist; sonst ist das Ergebnis leer. bezeichnet sagt, ob die gewählte so bezeichnet ist.
func BewerbungsMail(text string, weitere ...string) (mail string, bezeichnet bool) {
	if mailUnerwuenscht.MatchString(text) {
		return "", false
	}
	alle := MailsImText(text + "\n" + strings.Join(weitere, "\n"))
	benannt := map[string]bool{}
	for _, re := range []*regexp.Regexp{mailBezeichnet, mailBeschriftet} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			benannt[strings.ToLower(m[1])] = true
		}
	}
	var treffer []string
	for _, m := range alle {
		if benannt[m] || IstBewerbungsadresse(m) {
			treffer = append(treffer, m)
		}
	}
	switch {
	case len(treffer) == 1:
		return treffer[0], true
	case len(treffer) == 0 && len(alle) == 1:
		return alle[0], false
	}
	return "", false
}
