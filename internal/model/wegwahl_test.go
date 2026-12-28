package model

import "testing"

func TestBewerbungsMail(t *testing.T) {
	for name, f := range map[string]struct {
		text       string
		weitere    []string
		mail       string
		bezeichnet bool
	}{
		"keine":                    {text: "Bewirb dich jetzt."},
		"eine ohne Bezeichnung":    {text: "Fragen: Anna.Muster@firma.example.", mail: "anna.muster@firma.example"},
		"im Satz bezeichnet":       {text: "Sende deine Bewerbung per E-Mail an anna@firma.example. Fragen an beat@firma.example.", mail: "anna@firma.example", bezeichnet: true},
		"beschriftet":              {text: "Fragen: beat@firma.example\nBewerbungen an: anna@firma.example", mail: "anna@firma.example", bezeichnet: true},
		"am Namen erkannt":         {text: "Fragen: beat@firma.example\njobs@firma.example", mail: "jobs@firma.example", bezeichnet: true},
		"zwei ohne Bezeichnung":    {text: "anna@firma.example oder beat@firma.example"},
		"zwei bezeichnete":         {text: "Bewerbung an anna@firma.example. Bewerbung an beat@firma.example."},
		"zweite nur als Link":      {text: "anna@firma.example", weitere: []string{"beat@firma.example"}},
		"dieselbe doppelt":         {text: "anna@firma.example", weitere: []string{"Anna@Firma.example"}, mail: "anna@firma.example"},
		"Datenschutz zählt nicht":  {text: "datenschutz@firma.example noreply@firma.example"},
		"Portal zählt nicht":       {text: "support@jobs.ch"},
		"Mail unerwünscht":         {text: "Bewerbungen per Post oder E-Mail können wir nicht berücksichtigen. Fragen: jobs@firma.example"},
		"keine per Mail":           {text: "Bitte keine Unterlagen per Mail. jobs@firma.example"},
		"«zögern Sie nicht» zählt": {text: "Zögern Sie nicht und senden Sie Ihre Bewerbung per E-Mail an anna@firma.example", mail: "anna@firma.example", bezeichnet: true},
		"nicht zusammensetzen":     {text: "jobs (at) firma.example"},
		"Bewerbung ohne Bezug":     {text: "Bewerbung online. anna@firma.example beat@firma.example"},
	} {
		t.Run(name, func(t *testing.T) {
			mail, bez := BewerbungsMail(f.text, f.weitere...)
			if mail != f.mail || bez != f.bezeichnet {
				t.Errorf("= %q, %v", mail, bez)
			}
		})
	}
}

func TestMailGueltig(t *testing.T) {
	for s, want := range map[string]bool{
		"a@b.example": true, "a@b.example\r\nBcc: c@d.example": false, "A <a@b.example>": false, "a@b.example,c@d.example": false, "a@b": false, "": false,
	} {
		if MailGueltig(s) != want {
			t.Errorf("MailGueltig(%q) != %v", s, want)
		}
	}
}
