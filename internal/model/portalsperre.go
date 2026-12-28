package model

import (
	"net/url"
	"strings"
)

// gesperrtePortale verbieten automatisches Lesen in ihren Bedingungen (docs/entscheide/004).
// Ein Eintrag gilt für den Host selbst und alle Unterdomänen.
var gesperrtePortale = []string{"jobs.ch", "jobscout24.ch", "swissdevjobs.ch", "linkedin.com"}

// PortalHostGesperrt sagt, ob host (ohne Port) zu einem Portal gehört, das Stellwerk nie abruft.
func PortalHostGesperrt(host string) bool {
	host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), ".")
	for _, p := range gesperrtePortale {
		if host == p || strings.HasSuffix(host, "."+p) {
			return true
		}
	}
	return false
}

// PortalGesperrt ist PortalHostGesperrt für eine ganze Adresse.
func PortalGesperrt(adresse string) bool {
	u, err := url.Parse(strings.TrimSpace(adresse))
	return err == nil && PortalHostGesperrt(u.Hostname())
}
