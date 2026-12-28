package model

import "testing"

func TestFirmaKey(t *testing.T) {
	gleich := [][2]string{
		{"Muster AG", "Muster AG Schweiz"},
		{"Muster AG", "muster ag (CH)"},
		{"Beispiel GmbH", "Beispiel Switzerland Ltd"},
		{"Muster Holding AG", "Muster Group"},
		{"Muster Sàrl", "Muster SA"},
	}
	for _, p := range gleich {
		if a, b := FirmaKey(p[0], ""), FirmaKey(p[1], ""); a != b || a == "" {
			t.Errorf("%q und %q: %q != %q", p[0], p[1], a, b)
		}
	}
	if FirmaKey("Muster AG Zürich", "8000 Zürich") != FirmaKey("Muster AG", "Zürich") {
		t.Error("Ortszusatz am Ende müsste wegfallen")
	}
	if FirmaKey("Muster AG", "") == FirmaKey("Muster Bau AG", "") {
		t.Error("verschiedene Firmen")
	}
	if FirmaKey("Schweiz AG", "") != "" || FirmaKey("", "") != "" {
		t.Error("ohne Rest muss der Schlüssel leer sein")
	}
	// Die Firma besteht nur aus dem Ort: der Name bleibt stehen.
	if FirmaKey("Zürich", "Zürich") != "zuerich" {
		t.Error("Firma darf nicht ganz wegfallen")
	}
}

func TestAdresseKey(t *testing.T) {
	gleich := []string{
		"https://muster.example/jobs/42",
		"https://MUSTER.example/jobs/42/",
		"http://muster.example/jobs/42?utm_source=x&utm_medium=y",
		"https://muster.example/jobs/42?gclid=abc&fbclid=def#bewerben",
		// Persönliche und pro Mail wechselnde Parameter eines Job-Alerts.
		"https://muster.example/jobs/42?hash=0a1b&profile-id=1111&reference-date=2026-12-23&uid=2222&mid=3333&utm_source=automail",
		"https://muster.example/jobs/42?UID=9&Hash=ff&Reference-Date=2027-01-02",
	}
	for _, u := range gleich {
		if AdresseKey(u) != AdresseKey(gleich[0]) || AdresseKey(u) == "" {
			t.Errorf("%q: %q", u, AdresseKey(u))
		}
	}
	if AdresseKey("https://muster.example/jobs?id=1") == AdresseKey("https://muster.example/jobs?id=2") {
		t.Error("andere Parameter sind andere Stellen")
	}
	if AdresseKey("https://muster.example/Jobs/42") == AdresseKey("https://muster.example/jobs/42") {
		t.Error("der Pfad unterscheidet Gross/Klein")
	}
	for _, u := range []string{"", "ftp://x.example/a", "https://muster.example", "https://muster.example/", "kein link"} {
		if AdresseKey(u) != "" {
			t.Errorf("%q sollte keine Adresse sein: %q", u, AdresseKey(u))
		}
	}
}

func TestGleicheStelle(t *testing.T) {
	m := NeueMerkmale
	faelle := []struct {
		name       string
		a, b       Merkmale
		gleich     bool
		gleicheAdr bool
	}{
		{"Firma mit Zusatz, Ort mit PLZ",
			m("Muster AG", "ICT Supporter (m/w/d) 80-100%", "Zürich"), m("Muster AG Schweiz", "ICT-Supporter", "8000 Zürich"), true, true},
		{"Ort mit Kanton und leerer Ort",
			m("Muster AG", "Sachbearbeiter Buchhaltung", "Zürich, ZH"), m("Muster", "Sachbearbeiter Buchhaltung 100%", ""), true, true},
		{"Füllwörter und Reihenfolge",
			m("Muster AG", "Leiter der Buchhaltung", "Bern"), m("Muster AG", "Buchhaltung Leiter", "Bern"), true, true},
		{"Backend gegen Frontend",
			m("Muster AG", "Software Engineer Backend", "Zürich"), m("Muster AG", "Software Engineer Frontend", "Zürich"), false, false},
		{"Senior gegen Junior",
			m("Muster AG", "Senior Entwickler", "Zürich"), m("Muster AG", "Junior Entwickler", "Zürich"), false, false},
		{"Senior gegen unbestimmt",
			m("Muster AG", "Entwickler Java Backend Zürich Team", "Zürich"), m("Muster AG", "Senior Entwickler Java Backend Zürich Team", "Zürich"), false, false},
		{"Stufenzahl",
			m("Muster AG", "Support Level 1 Helpdesk Mitarbeiter", "Zürich"), m("Muster AG", "Support Level 2 Helpdesk Mitarbeiter", "Zürich"), false, false},
		{"anderer Ort",
			m("Muster AG", "ICT Supporter", "Zürich"), m("Muster AG", "ICT Supporter", "Bern"), false, true},
		{"gleicher Ortsname, anderer Kanton",
			m("Muster AG", "ICT Supporter", "Muri BE"), m("Muster AG", "ICT Supporter", "Muri AG"), false, true},
		{"andere Firma",
			m("Muster AG", "ICT Supporter", "Zürich"), m("Beispiel AG", "ICT Supporter", "Zürich"), false, false},
		{"leere Firma gegen leere Firma",
			m("", "Sachbearbeiter Buchhaltung", "Zürich"), m("", "Buchhaltung Sachbearbeiter 80%", "Zürich"), false, true},
		{"leerer Titel",
			m("Muster AG", "(m/w/d)", "Zürich"), m("Muster AG", "100%", "Zürich"), false, false},
	}
	for _, f := range faelle {
		if got := f.a.GleicheStelle(f.b); got != f.gleich {
			t.Errorf("%s: GleicheStelle = %v, erwartet %v", f.name, got, f.gleich)
		}
		if got := f.b.GleicheStelle(f.a); got != f.gleich {
			t.Errorf("%s: nicht symmetrisch", f.name)
		}
		if got := f.a.GleicheStelleAnGleicherAdresse(f.b); got != f.gleicheAdr {
			t.Errorf("%s: GleicheStelleAnGleicherAdresse = %v, erwartet %v", f.name, got, f.gleicheAdr)
		}
	}
}

func TestTitelWoerter(t *testing.T) {
	got := NeueMerkmale("Muster AG", "Leiter der Buchhaltung (m/w/d) 80-100%", "").TitelWoerter()
	if len(got) != 2 || got[0] != "buchhaltung" || got[1] != "leiter" {
		t.Fatalf("%v", got)
	}
}

func TestUmlauteVereinheitlichen(t *testing.T) {
	gleich := [][2]string{
		{"Zürich", "Zuerich"},
		{"ZÜRICH", "zuerich"},
		{"Müller Software AG", "Mueller Software AG"},
		{"Grosse Straße", "Grosse Strasse"},
		{"Köln", "Koeln"},
		{"Bäckerei", "Baeckerei"},
		{"Genève", "Geneve"},
		{"Café Beispiel", "Cafe Beispiel"},
		{"Piñata", "Pinata"},
		{"Ça va", "Ca va"},
	}
	for _, p := range gleich {
		if a, b := normal(p[0]), normal(p[1]); a != b {
			t.Errorf("%q = %q, %q = %q", p[0], a, p[1], b)
		}
		if DedupeKey("Müller AG", "Entwickler", p[0]) != DedupeKey("Müller AG", "Entwickler", p[1]) {
			t.Errorf("DedupeKey unterscheidet %q und %q", p[0], p[1])
		}
	}
	if normal("Ünïcödé Ärger") != "uenicoede aerger" {
		t.Errorf("normal: %q", normal("Ünïcödé Ärger"))
	}
	// Verschiedene Wörter bleiben verschieden.
	if normal("Muller") == normal("Müller") {
		t.Error("«Muller» und «Müller» sind verschiedene Namen")
	}
}

func TestMerkmaleMitUmlauten(t *testing.T) {
	a := NeueMerkmale("Müller Software AG", "Entwickler für Webanwendungen (m/w/d)", "8000 Zürich, ZH")
	b := NeueMerkmale("Mueller Software AG Schweiz", "Entwickler fuer Webanwendungen", "Zuerich")
	if a.Firma != b.Firma || a.Stadt != b.Stadt || !a.GleicheStelle(b) {
		t.Errorf("%+v / %+v", a, b)
	}
	if a.Firma != "mueller software" || a.Stadt != "zuerich" || a.Kanton != "zh" {
		t.Errorf("%+v", a)
	}
	// Firma mit Ortszusatz am Ende: auch dann, wenn nur eine Seite Umlaute ausschreibt.
	if FirmaKey("Müller Zürich AG", "Zuerich") != FirmaKey("Mueller AG", "Zürich") {
		t.Error("Ortszusatz mit Umlaut müsste wegfallen")
	}
}

func TestAdresseBereinigen(t *testing.T) {
	for roh, want := range map[string]string{
		"https://muster.example/jobs/42": "https://muster.example/jobs/42",
		"https://muster.example/jobs/42?hash=0a&profile-id=1&uid=2&mid=3&reference-date=x": "https://muster.example/jobs/42",
		"https://muster.example/jobs/42?utm_source=a&lang=de&uid=2&b=%C3%BC&utm_x":         "https://muster.example/jobs/42?lang=de&b=%C3%BC",
		"https://muster.example/jobs/42?id=7&gclid=1#bewerben":                             "https://muster.example/jobs/42?id=7#bewerben",
		"  https://muster.example/jobs/42?mid=1  ":                                         "https://muster.example/jobs/42",
		"ftp://muster.example/jobs/42?uid=1":                                               "ftp://muster.example/jobs/42?uid=1",
		"kein link":                                                                        "kein link",
		"":                                                                                 "",
	} {
		if got := AdresseBereinigen(roh); got != want {
			t.Errorf("%q: %q, erwartet %q", roh, got, want)
		}
	}
}

func TestOrtZuerichSchreibweisen(t *testing.T) {
	ref := NeueMerkmale("Muster AG", "Entwickler", "Zürich")
	for _, ort := range []string{"Zurich", "Zürich", "Zuerich", "Stadt Zürich", "Stadt Zurich", "8000 Zürich", "Zürich, ZH", "stadt zuerich"} {
		m := NeueMerkmale("Muster AG", "Entwickler", ort)
		if m.Stadt != "zuerich" || !m.GleicheStelle(ref) {
			t.Errorf("%q: Stadt %q", ort, m.Stadt)
		}
	}
	// Andere Orte bleiben andere Orte; «Stadt» allein oder in anderen Namen bleibt.
	for _, ort := range []string{"Zug", "Winterthur", "Stadtbach"} {
		if NeueMerkmale("Muster AG", "Entwickler", ort).GleicheStelle(ref) {
			t.Errorf("%q ist nicht Zürich", ort)
		}
	}
	if m := NeueMerkmale("Muster AG", "Entwickler", "Stadt"); m.Stadt != "stadt" {
		t.Errorf("«Stadt» allein bleibt: %q", m.Stadt)
	}
	// Die Firma verliert den Ortszusatz auch bei der anderen Schreibweise.
	if FirmaKey("Muster Zurich", "Zürich") != "muster" || FirmaKey("Muster Zürich", "Stadt Zurich") != "muster" {
		t.Errorf("Ortszusatz: %q %q", FirmaKey("Muster Zurich", "Zürich"), FirmaKey("Muster Zürich", "Stadt Zurich"))
	}
}

func TestFirmaMitZusatz(t *testing.T) {
	faelle := []struct {
		a, b   string
		gleich bool
	}{
		{"Stadt Musterwil – Amt Beispiel", "Stadt Musterwil, Amt Beispiel (ABC)", true},
		{"Stadt Musterwil - Amt Beispiel", "Stadt Musterwil | Amt Beispiel | ABC", true},
		{"Stadt Musterwil (Amt Beispiel)", "Stadt Musterwil / Amt Beispiel", true},
		{"Muster AG (Zürich)", "Muster AG (Bern)", true},
		{"Muster AG (Zurich)", "Muster AG", true},
		{"Muster AG, 3000 Bern", "Muster AG Bern", true},
		{"Muster AG (BE)", "Muster (Schweiz) AG", true},
		{"Muster AG (Abteilung Bau)", "Muster AG, Abteilung Bau (IT)", true},
		{"Spital Muster (KSM)", "Spital Muster KSM", true},
		{"Muster AG (ABC)", "MUSTER AG (ABC)", true},
		{"Muster AG (ABC)", "muster ag (abc)", true},
		{"Muster (IT) Services AG", "Muster IT Services AG", true},
		{"Muster AG, Zürich", "Muster Zürich", true},
		{"MUSTER (BAU)", "Muster Bau", true},
		{"Meier-Muster AG", "Meier Muster", true},
		// Gegenbeispiele: anderes Amt, anderer Bereich, anderes Kürzel, anderer Name.
		{"Stadt Musterwil – Amt Beispiel", "Stadt Musterwil – Amt Probe", false},
		{"Stadt Musterwil (Amt Beispiel)", "Stadt Musterwil (Amt Probe)", false},
		{"Stadt Musterwil – Amt Beispiel", "Stadt Musterwil", false},
		{"Stadt Musterwil (ABC)", "Stadt Musterwil (DEF)", false},
		{"Stadt Musterwil – Amt Beispiel (ABC)", "Stadt Musterwil, Amt Beispiel (DEF)", false},
		{"Stadt Musterwil", "Stadt Musterwil (ABC)", false},
		{"Muster AG (IT)", "Muster AG", false},
		{"Muster (IT) Services AG", "Muster Services AG", false},
		{"Klinik Muster AG (Chirurgie)", "Klinik Muster AG (Radiologie)", false},
		{"Amt Beispiel, Stadt Zürich", "Amt Beispiel, Stadt Bern", false},
		{"Muster AG, Stadt Bern", "Muster AG", false},
		{"Spital Bern", "Spital Zürich", false},
		{"Spital (Bern)", "Spital (Zürich)", false},
		{"Muster AG", "Muster Bau AG", false},
		{"", "(ABC)", false},
	}
	for _, f := range faelle {
		a, b := NeueMerkmale(f.a, "Koch", "Musterhausen"), NeueMerkmale(f.b, "Koch", "Musterhausen")
		if a.GleicheFirma(b) != f.gleich || b.GleicheFirma(a) != f.gleich {
			t.Errorf("%q und %q: erwartet %v (%q %q / %q %q)", f.a, f.b, f.gleich, a.Firma, a.Kuerzel, b.Firma, b.Kuerzel)
		}
	}
}

// Der Standort im Firmennamen gilt als Ort, wenn die Stelle keinen nennt.
func TestStandortImFirmennamen(t *testing.T) {
	for _, f := range []struct {
		firmaA, ortA, firmaB, ortB string
		gleich, wohl               bool // GleicheStelle, WohlGleicheFirma
	}{
		{"Muster AG (Zürich)", "", "Muster AG (Bern)", "", false, false},
		{"Muster AG (Zürich)", "", "Muster AG", "Bern", false, false},
		{"Muster AG (Zürich)", "Zürich", "Muster AG (Bern)", "", false, false},
		{"Muster AG (Wil SG)", "", "Muster AG (Wil ZH)", "", false, false},
		{"Muster AG (Zürich)", "", "Muster AG", "", false, true},
		{"Muster AG (Zürich)", "", "Muster AG", "8000 Zürich", true, true},
		{"Muster AG (Zürich)", "Winterthur", "Muster AG (Bern)", "Winterthur", true, true},
		{"Pro Muster, Beratung (BE)", "", "Pro Muster, Beratung", "Zürich", false, false}, // Kanton ist kein Kürzel
		// Bisher gleich, bleibt gleich.
		{"Muster AG (Zürich)", "", "Muster AG (Zürich)", "Bern", true, true},
		{"Muster AG, Zürich", "", "Muster Zürich", "", true, true},
		{"Muster AG, Zürich", "Bern", "Muster Zürich", "", true, true},
		{"Spital Muster (KSM)", "", "Spital Muster KSM", "", true, true},
	} {
		a, b := NeueMerkmale(f.firmaA, "Koch", f.ortA), NeueMerkmale(f.firmaB, "Koch", f.ortB)
		if a.GleicheStelle(b) != f.gleich || b.GleicheStelle(a) != f.gleich || a.WohlGleicheFirma(b) != f.wohl || b.WohlGleicheFirma(a) != f.wohl {
			t.Errorf("%+v: gleich %v, wohl %v", f, a.GleicheStelle(b), a.WohlGleicheFirma(b))
		}
	}
}

func TestJobsChAdresse(t *testing.T) {
	const uuid = "a0000001-0000-4000-8000-00000000000b"
	for roh, want := range map[string]string{
		"https://www.jobs.ch/de/stellenangebote/detail/" + uuid + "/?pid=1":            "https://www.jobs.ch/de/stellenangebote/detail/" + uuid + "/",
		"https://jobs.ch/x?PID=1&lang=de":                                              "https://jobs.ch/x?lang=de",
		"https://jobs.ch.beispiel.example/detail/1?pid=1":                              "https://jobs.ch.beispiel.example/detail/1?pid=1",
		"https://meinejobs.ch/detail/1?pid=1":                                          "https://meinejobs.ch/detail/1?pid=1",
		"https://jobs.ch@beispiel.example/detail/1?pid=1":                              "https://jobs.ch@beispiel.example/detail/1?pid=1",
		"https://muster.example/karriere?pid=7&utm_source=x&url=https://www.jobs.ch/x": "https://muster.example/karriere?pid=7&url=https://www.jobs.ch/x",
	} {
		if got := AdresseBereinigen(roh); got != want {
			t.Errorf("%q: %q, erwartet %q", roh, got, want)
		}
	}
	for roh, want := range map[string]string{
		"https://www.jobs.ch/de/stellenangebote/detail/" + uuid + "/?pid=1":                        "jobs.ch#" + uuid,
		"http://jobs.ch/fr/offres-emplois/detail/A0000001-0000-4000-8000-00000000000B?source=mail": "jobs.ch#" + uuid,
		"https://www.jobs.ch/de/stellenangebote/detail/12345/":                                     "jobs.ch#12345",
		"https://www.jobs.ch/de/stellenangebote/detail/12345-koch/":                                "www.jobs.ch/de/stellenangebote/detail/12345-koch",
		"https://www.jobs.ch/de/firmen/12345/?pid=1":                                               "www.jobs.ch/de/firmen/12345",
		"https://meinejobs.ch/detail/12345?pid=1":                                                  "meinejobs.ch/detail/12345?pid=1",
		"https://jobs.ch.beispiel.example/detail/12345":                                            "jobs.ch.beispiel.example/detail/12345",
	} {
		got := AdresseKey(roh)
		if got != want || IstInseratKey(got) != (want[:8] == "jobs.ch#") {
			t.Errorf("%q: %q, erwartet %q", roh, got, want)
		}
	}
}

func TestGleicheStelleBeiInseratNummer(t *testing.T) {
	const nr, liste = "jobs.ch#12345", "muster.example/karriere"
	a := NeueMerkmale("Muster AG", "Softwareentwickler", "Zürich")
	for _, b := range []Merkmale{
		NeueMerkmale("Muster AG", "Software-Entwickler Senior", "Bern"),
		NeueMerkmale("", "Koch", ""),
		NeueMerkmale("Personal Beispiel AG", "Senior Softwareentwickler", "Zürich"),
	} {
		if !a.GleicheStelleBeiAdresse(b, nr) || !b.GleicheStelleBeiAdresse(a, nr) {
			t.Errorf("gleiche Nummer müsste genügen: %+v", b)
		}
		if a.GleicheStelleBeiAdresse(b, liste) {
			t.Errorf("andere Adressen brauchen einen ähnlichen Titel: %+v", b)
		}
	}
	if a.GleicheStelleBeiAdresse(NeueMerkmale("Beispiel GmbH", "Koch", "Zürich"), nr) {
		t.Error("weder Firma noch Titel gemeinsam: falscher Link")
	}
}
