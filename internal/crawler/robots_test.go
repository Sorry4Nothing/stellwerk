package crawler

import "testing"

// Diese robots.txt ist erfunden, folgt aber dem Aufbau echter Dateien.
const beispielRobots = `
User-agent: *
Disallow: /api/
Disallow: /*?*filter=
Disallow: /intern$
Allow: /api/oeffentlich

User-agent: Stellwerk
Disallow: /privat/
`

func TestRobotsStern(t *testing.T) {
	r := robotsLesen(beispielRobots, "SomeBot/1.0")
	faelle := map[string]bool{
		"/jobs":              true,
		"/api/x":             false,
		"/api/oeffentlich":   true, // längere Allow-Regel gewinnt
		"/jobs?filter=a":     false,
		"/jobs?seite=2":      true,
		"/intern":            false,
		"/intern/unterseite": true, // $ gilt nur am Ende
	}
	for pfad, erwartet := range faelle {
		if got := r.erlaubt(pfad); got != erwartet {
			t.Errorf("%s: erwartet %v, bekam %v", pfad, erwartet, got)
		}
	}
}

func TestRobotsEigeneGruppeGewinnt(t *testing.T) {
	r := robotsLesen(beispielRobots, UserAgent)
	if !r.erlaubt("/api/x") {
		t.Error("die Gruppe «Stellwerk» ersetzt «*»: /api/x ist dort nicht verboten")
	}
	if r.erlaubt("/privat/a") {
		t.Error("/privat/ ist für Stellwerk verboten")
	}
}

func TestRobotsLeerErlaubtAlles(t *testing.T) {
	if !robotsLesen("", "x").erlaubt("/irgendwas") {
		t.Error("leere Datei: alles erlaubt")
	}
	if !robotsLesen("User-agent: *\nDisallow:\n", "x").erlaubt("/a") {
		t.Error("«Disallow:» ohne Wert: alles erlaubt")
	}
	if robotsLesen("User-agent: *\nDisallow: /\n", "x").erlaubt("/a") {
		t.Error("«Disallow: /»: nichts erlaubt")
	}
}
