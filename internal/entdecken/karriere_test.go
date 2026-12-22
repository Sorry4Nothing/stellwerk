package entdecken

import (
	"slices"
	"testing"
)

func TestKarriereLinksBewerbungssysteme(t *testing.T) {
	body := `
	<a href="/team">Unser Team</a>
	<a href="https://muster.jobs.personio.de/">Zu unseren Stellen</a>
	<a href="https://www.personio.de/">Personalsoftware</a>
	<a href="https://evil-join.com/jobs">Jobs</a>
	<a href="https://join.com/companies/muster">Wir suchen Verstärkung</a>
	<a href="https://fremd.example/jobs">Jobs</a>`
	got := karriereLinks("https://www.beispiel.example/", []byte(body))
	want := []string{"https://muster.jobs.personio.de/", "https://join.com/companies/muster"}
	if !slices.Equal(got, want) {
		t.Errorf("karriereLinks =\n%v\nerwartet\n%v", got, want)
	}
}
