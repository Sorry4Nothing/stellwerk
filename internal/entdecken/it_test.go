package entdecken

import "testing"

func TestIstITFirma(t *testing.T) {
	for _, c := range []struct {
		name string
		tags map[string]string
		want bool
	}{
		{"Beispiel AG", map[string]string{"office": "it"}, true},
		{"Beispiel AG", map[string]string{"office": "telecommunication"}, true},
		{"Beispiel AG", map[string]string{"craft": "electronics"}, true},
		{"Beispiel AG", map[string]string{"office": "company"}, false},
		{"Beispiel AG", map[string]string{"craft": "electronics_repair"}, false},
		{"Muster Software AG", nil, true},
		{"Muster-Informatik GmbH", nil, true},
		{"Meier IT AG", nil, true},
		{"IT-Dienste Muster", nil, true},
		{"Muster Digital", nil, true},
		{"muster data gmbh", nil, true},
		{"Muster Cloud & Hosting", nil, true},
		{"Muster Systems AG", nil, true},
		{"Muster Tech AG", nil, true},
		{"Muster Netzwerk GmbH", nil, true},
		{"Gebäudetechnik Muster AG", nil, false},
		{"Zahntechnik Muster", nil, false},
		{"Haustechnik Muster AG", nil, false},
		{"Digitaldruck Muster", nil, false},
		{"Muster Bürosoftwarehandel", nil, false},
		{"Do it yourself Muster", nil, false},
		{"Mitte AG", nil, false},
		{"Muster Bäckerei", nil, false},
		{"", nil, false},
	} {
		if got := istITFirma(c.tags, c.name); got != c.want {
			t.Errorf("istITFirma(%v, %q) = %v, erwartet %v", c.tags, c.name, got, c.want)
		}
	}
}
