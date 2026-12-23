package mail

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// Erfundene Mail im Aufbau eines Job-Alerts: pro Stelle eine Zeile mit Logo-Link ohne Text, dann
// Titel-Link in fetter Schrift und darunter der Absatz «body2» mit «Firma, Ort».
const alertTracking = "?hash=0123456789abcdef&profile-id=11111111-2222-3333-4444-555555555555&reference-date=2026-12-23" +
	"&utm_source=automail&utm_medium=email&utm_campaign=wb%3Ajobs%7Ccd%3Ajob-alert&utm_content=job-link" +
	"&uid=aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee&mid=99999999-8888-7777-6666-555555555555"

func alertZeile(id, titel, firmaOrt string) string {
	link := "https://jobs.example.com/de/stellenangebote/detail/" + id + alertTracking
	return fmt.Sprintf(`<table><tbody><tr>
<td style="width: 64px;"><a class="link" href="%[1]s"><img width="64" src="https://media.example.com/logo.png" /></a></td>
<td style="padding-left: 16px;">
<p style="margin: 0 0 4px;"><a class="link body1" href="%[1]s"><b>%[2]s</b></a></p>
<p class="body2 gray700" style="margin: 0;">%[3]s</p>
</td></tr></tbody></table>`, link, titel, firmaOrt)
}

type alertStelle struct{ id, titel, firmaOrt string }

var alertStellen = []alertStelle{
	{"a0000001-0000-4000-8000-000000000001", "Backend Entwickler (m/w)", "Beispiel Technik AG, Bülach"},
	{"a0000002-0000-4000-8000-000000000002", "Software Engineer - Simulation &amp; Spiele", "Muster Software GmbH, Zurich"},
	{"a0000003-0000-4000-8000-000000000003", "Senior Mobile Entwickler (a) (80–100 %)", "Probe &amp; Partner AG, Stadt Zürich"},
	{"a0000004-0000-4000-8000-000000000004", "Junior Entwickler 80%-100%", "Test Vision AG, Wallisellen"},
	{"a0000005-0000-4000-8000-000000000005", "Entwickler (m/f) - 100%", "Demo Development GmbH, Zuerich"},
	{"a0000006-0000-4000-8000-000000000006", "Applikationsentwickler C# / .Net (m/w/d)", "Fiktiv, Meier &amp; Co, Schlieren"},
}

func alertHTML(stellen []alertStelle) string {
	var b strings.Builder
	b.WriteString(`<html><body><p>Hier schon mal ein paar ausgewählte Jobs</p>`)
	for _, s := range stellen {
		b.WriteString(alertZeile(s.id, s.titel, s.firmaOrt))
	}
	b.WriteString(`<p><a href="https://jobs.example.com/de/konto/job-alarm/` + alertTracking + `">Einstellungen</a></p></body></html>`)
	return b.String()
}

func alertText(stellen []alertStelle) string {
	var b strings.Builder
	b.WriteString("Dein Job Alert ist nun aktiv\n\n")
	for _, s := range stellen {
		titel, firmaOrt := strings.ReplaceAll(s.titel, "&amp;", "&"), strings.ReplaceAll(s.firmaOrt, "&amp;", "&")
		fmt.Fprintf(&b, "- %s, %s\n  https://jobs.example.com/de/stellenangebote/detail/%s%s\n\n", titel, firmaOrt, s.id, alertTracking)
	}
	b.WriteString("Einstellungen: https://jobs.example.com/de/konto/job-alarm/" + alertTracking + "\n")
	return b.String()
}

var alertErwartet = []struct {
	titel, firma, ort string
	min, max          int
}{
	{"Backend Entwickler (m/w)", "Beispiel Technik AG", "Bülach", 0, 0},
	{"Software Engineer - Simulation & Spiele", "Muster Software GmbH", "Zurich", 0, 0},
	{"Senior Mobile Entwickler (a) (80–100 %)", "Probe & Partner AG", "Stadt Zürich", 80, 100},
	{"Junior Entwickler 80%-100%", "Test Vision AG", "Wallisellen", 80, 100},
	{"Entwickler (m/f) - 100%", "Demo Development GmbH", "Zuerich", 100, 100},
	{"Applikationsentwickler C# / .Net (m/w/d)", "Fiktiv, Meier & Co", "Schlieren", 0, 0},
}

func pruefeAlert(t *testing.T, wo string, m Mail, anzahl int) {
	t.Helper()
	got := (LinkParser{}).Lesen(m)
	if len(got) != anzahl {
		t.Fatalf("%s: %d Stellen, erwartet %d: %+v", wo, len(got), anzahl, got)
	}
	for i, w := range alertErwartet[:anzahl] {
		s := got[i]
		if s.Titel != w.titel || s.Firma != w.firma || s.Ort != w.ort || s.PensumMin != w.min || s.PensumMax != w.max {
			t.Errorf("%s, Stelle %d: %+v, erwartet %+v", wo, i+1, s, w)
		}
		if want := "https://jobs.example.com/de/stellenangebote/detail/" + alertStellen[i].id; s.URL != want {
			t.Errorf("%s, Stelle %d: Adresse %q, erwartet ohne persönliche Parameter %q", wo, i+1, s.URL, want)
		}
	}
}

func TestLinkParserAlertHTML(t *testing.T) {
	pruefeAlert(t, "HTML", Mail{HTML: alertHTML(alertStellen)}, len(alertStellen))
}

func TestLinkParserAlertTextAlsErsatz(t *testing.T) {
	// Das HTML liefert keine Stelle: der Textteil gilt. Ohne die sechste Stelle: ein Komma im
	// Firmennamen lässt sich im Text nicht von einem im Titel unterscheiden.
	pruefeAlert(t, "Text", Mail{HTML: "<p>Kein Aufbau</p>", Text: alertText(alertStellen[:5])}, 5)
	pruefeAlert(t, "nur Text", Mail{Text: alertText(alertStellen[:5])}, 5)
	// Liefert das HTML Stellen, zählt der Text nicht zusätzlich.
	if got := (LinkParser{}).Lesen(Mail{HTML: alertHTML(alertStellen[:1]), Text: alertText(alertStellen)}); len(got) != 1 {
		t.Errorf("HTML geht vor Text: %+v", got)
	}
}

func TestLinkParserAlertBehaeltAndereParameter(t *testing.T) {
	h := strings.Replace(alertHTML(alertStellen[:1]), "detail/"+alertStellen[0].id+"?hash=", "detail/"+alertStellen[0].id+"?lang=de&hash=", 2)
	got := (LinkParser{}).Lesen(Mail{HTML: h})
	if len(got) != 1 || got[0].URL != "https://jobs.example.com/de/stellenangebote/detail/"+alertStellen[0].id+"?lang=de" {
		t.Errorf("fremde Parameter bleiben: %+v", got)
	}
}

func TestLinkParserAlertRatetNicht(t *testing.T) {
	zeile := func(absatz string) Mail {
		l := "https://jobs.example.com/de/stellenangebote/detail/b0000001-0000-4000-8000-000000000001"
		return Mail{HTML: `<table><tr><td><a href="` + l + `"><img src="x.png"></a></td><td><p><a href="` + l + `"><b>Entwickler Support</b></a></p>` + absatz + `</td></tr></table>`}
	}
	for name, absatz := range map[string]string{
		"ohne Komma":         `<p class="body2">Beispiel Technik AG</p>`,
		"leere Firma":        `<p class="body2">, Bülach</p>`,
		"leerer Ort":         `<p class="body2">Beispiel Technik AG, </p>`,
		"anderer Absatz":     `<p class="klein">Beispiel Technik AG, Bülach</p>`,
		"fehlender Absatz":   ``,
		"Absatz zu weit weg": `<div><p>x</p></div><p class="body2">Beispiel Technik AG, Bülach</p>`,
	} {
		got := (LinkParser{}).Lesen(zeile(absatz))
		if len(got) != 1 || got[0].Firma != "" || got[0].Ort != "" {
			t.Errorf("%s: Firma und Ort dürfen nicht geraten werden: %+v", name, got)
		}
	}
	// Text: weniger als zwei Kommas heisst, die ganze Zeile ist der Titel.
	got := (LinkParser{}).Lesen(Mail{Text: "- Entwickler, Bülach\n  https://jobs.example.com/de/stellenangebote/detail/b1?uid=7\n"})
	if len(got) != 1 || got[0].Titel != "Entwickler, Bülach" || got[0].Firma != "" || got[0].Ort != "" || got[0].URL != "https://jobs.example.com/de/stellenangebote/detail/b1" {
		t.Errorf("Textzeile mit einem Komma: %+v", got)
	}
	// Ein Aufzählungspunkt, dessen nächste Zeile kein Stellenlink ist, ist keine Stelle.
	if got := (LinkParser{}).Lesen(Mail{Text: "- Einstellungen, Konto, Hilfe\n  https://jobs.example.com/de/konto/\n"}); len(got) != 0 {
		t.Errorf("kein Stellenlink: %+v", got)
	}
}

func TestPensumAusTitel(t *testing.T) {
	for titel, want := range map[string][2]int{
		"Entwickler 80%-100%":                  {80, 100},
		"Entwickler (80–100 %)":                {80, 100},
		"Entwickler (80 - 100%)":               {80, 100},
		"Entwickler 80 bis 100 %":              {80, 100},
		"Entwickler (m/f) - 100%":              {100, 100},
		"Entwickler 60 %":                      {60, 60},
		"Entwickler":                           {0, 0},
		"Entwickler 60 % oder 80 %":            {0, 0}, // zwei Angaben: nicht eindeutig
		"Entwickler 120 %":                     {0, 0},
		"Entwickler 100%-80%":                  {0, 0},
		"Entwickler Java 17 und Spring Boot 3": {0, 0},
	} {
		if min, max := model.PensumImTitel(titel); [2]int{min, max} != want {
			t.Errorf("%q: %d–%d, erwartet %v", titel, min, max, want)
		}
	}
}
