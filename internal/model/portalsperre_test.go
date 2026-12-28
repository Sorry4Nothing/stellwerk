package model

import "testing"

func TestPortalGesperrt(t *testing.T) {
	for adresse, want := range map[string]bool{
		"https://www.jobs.ch/de/stellenangebote/detail/1/": true,
		"https://jobs.ch":                       true,
		"https://JOBS.CH./x":                    true,
		"https://click.mail.jobs.ch/x":          true,
		"http://www.jobscout24.ch:8080/x":       true,
		"https://swissdevjobs.ch/jobs/x":        true,
		"https://ch.linkedin.com/jobs/view/1":   true,
		"https://meinejobs.ch/":                 false,
		"https://jobs.ch.beispiel.example/":     false,
		"https://beispiel.example/?u=jobs.ch":   false,
		"https://jobs.beispiel.example/stellen": false,
		"":                                      false,
	} {
		if got := PortalGesperrt(adresse); got != want {
			t.Errorf("PortalGesperrt(%q) = %v", adresse, got)
		}
	}
}
