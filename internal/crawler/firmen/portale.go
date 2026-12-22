package firmen

import "strings"

// portale sind die Hosts externer Bewerbungssysteme, auf die Karriereseiten
// verlinken. Ein Eintrag gilt für den Host selbst und alle Unterhosts
// («x.jobs.personio.de» für «jobs.personio.de»). Ergänzen: eine Zeile, dazu ein
// Fall in portale_test.go. Nur Hosts aufnehmen, die ausschliesslich Stellen
// des Kunden zeigen; die Marketingseite eines Anbieters gehört nicht dazu.
//
// Noch nicht aufgenommen, weil das Host-Muster nicht belegt ist:
//   - Prospective (prospective.ch) und Solique (solique.ch): Kundenportale
//     laufen oft unter der eigenen Domain der Firma, dann greift ohnehin
//     «derselbe Host».
//   - Abacus: Der Bewerbungsteil heisst Umantis (umantis.com); abacus.ch ist
//     die Seite des ERP-Anbieters.
var portale = []string{
	"jobs.personio.de",
	"jobs.personio.com",
	"join.com",
	"umantis.com",
	"refline.ch",
}

// IstPortal sagt, ob host (ohne Port) ein Bewerbungssystem aus der Liste ist.
func IstPortal(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	for _, p := range portale {
		if host == p || strings.HasSuffix(host, "."+p) {
			return true
		}
	}
	return false
}
