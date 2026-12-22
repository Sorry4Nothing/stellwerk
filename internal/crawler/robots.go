package crawler

import (
	"bufio"
	"regexp"
	"strings"
)

// robotsRegeln sind die Regeln für unseren User-Agent aus einer robots.txt.
type robotsRegeln struct {
	regeln []robotsRegel
}

type robotsRegel struct {
	muster  string
	erlaubt bool
}

// robotsLesen liest die Regeln der Gruppe, die zu agent passt. Gibt es eine
// Gruppe mit dem Namen des Agenten (Teilwort, ohne Gross-/Kleinschreibung),
// gilt nur sie, sonst die Gruppe «*». Das entspricht RFC 9309.
func robotsLesen(text, agent string) robotsRegeln {
	agent = strings.ToLower(agent)
	type gruppe struct {
		agenten []string
		regeln  []robotsRegel
	}
	var gruppen []*gruppe
	var aktuell *gruppe
	sawRegel := false

	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		zeile := sc.Text()
		if i := strings.Index(zeile, "#"); i >= 0 {
			zeile = zeile[:i]
		}
		k, v, ok := strings.Cut(zeile, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "user-agent":
			// Mehrere User-agent-Zeilen hintereinander bilden eine Gruppe.
			if aktuell == nil || sawRegel {
				aktuell = &gruppe{}
				gruppen = append(gruppen, aktuell)
				sawRegel = false
			}
			aktuell.agenten = append(aktuell.agenten, strings.ToLower(v))
		case "allow", "disallow":
			if aktuell == nil {
				continue
			}
			sawRegel = true
			if v == "" { // «Disallow:» ohne Wert erlaubt alles
				continue
			}
			aktuell.regeln = append(aktuell.regeln, robotsRegel{muster: v, erlaubt: k == "allow"})
		}
	}

	var gewaehlt, stern []robotsRegel
	gefunden := false
	for _, g := range gruppen {
		for _, a := range g.agenten {
			switch {
			case a == "*":
				stern = append(stern, g.regeln...)
			case a != "" && strings.Contains(agent, a):
				gewaehlt = append(gewaehlt, g.regeln...)
				gefunden = true
			}
		}
	}
	if !gefunden {
		gewaehlt = stern
	}
	return robotsRegeln{regeln: gewaehlt}
}

// erlaubt prüft einen Pfad samt Query (z. B. "/jobs?x=1"). Die längste passende
// Regel gewinnt, bei gleicher Länge gewinnt «Allow».
func (r robotsRegeln) erlaubt(pfad string) bool {
	beste := -1
	erlaubt := true
	for _, regel := range r.regeln {
		if !robotsPasst(regel.muster, pfad) {
			continue
		}
		l := len(regel.muster)
		if l > beste || (l == beste && regel.erlaubt) {
			beste, erlaubt = l, regel.erlaubt
		}
	}
	return erlaubt
}

// robotsPasst: «*» steht für beliebig viele Zeichen, «$» am Ende für das Ende des Pfads.
func robotsPasst(muster, pfad string) bool {
	ende := strings.HasSuffix(muster, "$")
	muster = strings.TrimSuffix(muster, "$")
	re := "^" + strings.ReplaceAll(regexp.QuoteMeta(muster), `\*`, ".*")
	if ende {
		re += "$"
	}
	ok, err := regexp.MatchString(re, pfad)
	return err == nil && ok
}
