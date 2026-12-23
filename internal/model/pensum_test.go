package model

import "testing"

func TestPensumImTitel(t *testing.T) {
	for titel, want := range map[string][2]int{
		"Entwickler 80%-100%":       {80, 100},
		"Entwickler (80–100 %)":     {80, 100},
		"Entwickler (m/f) - 100%":   {100, 100},
		"Entwickler":                {0, 0},
		"Entwickler 60 % oder 80 %": {0, 0},
		"Entwickler 100%-80%":       {0, 0},
		"Entwickler 120 %":          {0, 0},
	} {
		if min, max := PensumImTitel(titel); [2]int{min, max} != want {
			t.Errorf("%q: %d–%d, erwartet %v", titel, min, max, want)
		}
	}
}

func TestGedankenstrichRepariert(t *testing.T) {
	if got := GedankenstrichRepariert("A\u009680\u0096100\u0085"); got != "A–80–100\u0085" {
		t.Errorf("%q", got)
	}
}
