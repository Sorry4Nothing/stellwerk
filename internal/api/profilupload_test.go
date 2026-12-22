package api

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/profil"
)

const testLebenslauf = `Max Muster
Informatiker EFZ

max.muster@example.ch
Wohnort: Musterstadt

Kenntnisse
Im Alltag: Go, SQL
Grundlagen: Kubernetes

Berufserfahrung
2021–2025 Applikationsentwicklung
Beispiel AG in Musterstadt
`

type ablauf struct {
	*testUmgebung
	daten string
}

func neuerAblauf(t *testing.T, mod func(*Deps)) *ablauf {
	t.Helper()
	daten := t.TempDir()
	u := neueUmgebung(t, func(d *Deps) {
		d.DatenOrdner = daten
		if mod != nil {
			mod(d)
		}
	})
	return &ablauf{u, daten}
}

// hochladen schickt eine Datei als multipart-Anfrage. feld = "datei" ist der richtige Name.
func (u *testUmgebung) hochladen(feld, dateiname string, inhalt []byte) *httptest.ResponseRecorder {
	u.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="`+feld+`"; filename="`+dateiname+`"`)
	h.Set("Content-Type", "application/octet-stream")
	p, _ := mw.CreatePart(h)
	p.Write(inhalt)
	mw.Close()
	r := httptest.NewRequest("POST", "/api/v1/profile/upload", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	u.h.ServeHTTP(rec, r)
	return rec
}

func (a *ablauf) dateien() []string {
	a.t.Helper()
	eintraege, _ := os.ReadDir(filepath.Join(a.daten, "lebenslauf"))
	var namen []string
	for _, e := range eintraege {
		namen = append(namen, e.Name())
	}
	return namen
}

func stand(t *testing.T, rec *httptest.ResponseRecorder) profilStandAntwort {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("Status %d: %s", rec.Code, rec.Body)
	}
	return lies[profilStandAntwort](t, rec)
}

func fehlerText(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("Status %d, erwartet %d: %s", rec.Code, status, rec.Body)
	}
	return lies[map[string]string](t, rec)["fehler"]
}

func TestProfilLeerAmAnfang(t *testing.T) {
	a := neuerAblauf(t, nil)
	s := stand(t, a.anfrage("GET", "/api/v1/profile/structured", ""))
	if s.Version != 0 || s.Lebenslauf != nil || s.Aktualisiert != nil || s.UploadID != 0 {
		t.Errorf("%+v", s)
	}
	// Listen sind nie null, sonst bricht das Dashboard.
	if !strings.Contains(a.anfrage("GET", "/api/v1/profile/structured", "").Body.String(), `"kenntnisse":[]`) {
		t.Error("kenntnisse muss [] sein")
	}
	if rec := a.anfrage("GET", "/api/v1/profile/cv", ""); rec.Code != 404 {
		t.Errorf("cv ohne Upload: %d", rec.Code)
	}
}

func TestProfilSpeichernPrueftUndVersioniert(t *testing.T) {
	a := neuerAblauf(t, nil)
	gut := `{"name":"Max Muster","titel":"","kenntnisse":[{"name":"Go","stufe":"alltag"}],"erfahrung":[],"angaben":{"email":"max@example.ch","telefon":"","wohnort":"","sprachen":"","ausweis":"","verfuegbar_ab":"","pensum":""}}`
	s1 := stand(t, a.anfrage("PUT", "/api/v1/profile/structured", gut))
	s2 := stand(t, a.anfrage("PUT", "/api/v1/profile/structured", gut))
	if s1.Version == 0 || s2.Version <= s1.Version || s2.Profil.Kenntnisse[0].Name != "Go" || s2.Aktualisiert == nil {
		t.Errorf("%+v %+v", s1, s2)
	}
	schlecht := map[string]struct {
		body   string
		status int
		text   string
	}{
		"doppelt":          {`{"kenntnisse":[{"name":"Go","stufe":"gut"},{"name":"go","stufe":"gut"}]}`, 422, "Go steht schon in deinem Profil"},
		"Stufe":            {`{"kenntnisse":[{"name":"Go","stufe":"profi"}]}`, 422, "keine gültige Stufe"},
		"Mail":             {`{"angaben":{"email":"max.example.ch"}}`, 422, "E-Mail-Adresse"},
		"unbekanntes Feld": {`{"admin":true}`, 400, "Ungültige Eingabe"},
		"kein JSON":        {`[`, 400, "Ungültige Eingabe"},
	}
	for n, c := range schlecht {
		if got := fehlerText(t, a.anfrage("PUT", "/api/v1/profile/structured", c.body), c.status); !strings.Contains(got, c.text) {
			t.Errorf("%s: %q", n, got)
		}
	}
	// Abgelehnte Eingaben ändern nichts.
	if s := stand(t, a.anfrage("GET", "/api/v1/profile/structured", "")); s.Version != s2.Version {
		t.Errorf("Version änderte sich: %d", s.Version)
	}
}

func TestLebenslaufHochladenUebernehmen(t *testing.T) {
	a := neuerAblauf(t, nil)
	rec := a.hochladen("datei", "../../Mein Lebenslauf (echt).md", []byte(testLebenslauf))
	s := stand(t, rec)
	if s.UploadID == 0 || s.Lebenslauf == nil || s.Lebenslauf.Typ != "md" || s.Lebenslauf.Groesse != len(testLebenslauf) {
		t.Fatalf("%+v", s)
	}
	if strings.Contains(rec.Body.String(), "echt") {
		t.Error("der Dateiname des Nutzers darf nirgends auftauchen")
	}
	if s.Version != 0 || len(s.Profil.Kenntnisse) != 0 {
		t.Errorf("ein Upload darf das Profil nicht ändern: %+v", s.Profil)
	}
	var ids []string
	for _, u := range s.Unterschiede {
		ids = append(ids, u.ID)
	}
	want := []string{"k:go", "k:sql", "k:kubernetes", "e:applikationsentwicklung", "a:name", "a:titel", "a:email", "a:wohnort"}
	if strings.Join(ids, " ") != strings.Join(want, " ") {
		t.Errorf("IDs %v", ids)
	}

	// Ablage: ein Server-Name im Unterordner, nichts vom Namen des Nutzers, nichts ausserhalb.
	namen := a.dateien()
	if len(namen) != 1 || !strings.HasPrefix(namen[0], "lebenslauf-") || !strings.HasSuffix(namen[0], ".md") || strings.Contains(namen[0], "echt") {
		t.Errorf("Dateien: %v", namen)
	}
	if _, err := os.Stat(filepath.Join(a.daten, "..", "..", "Mein Lebenslauf (echt).md")); err == nil {
		t.Error("Pfad aus dem Dateinamen wurde benutzt")
	}

	// Übernehmen: nur zwei Unterschiede.
	body := `{"upload_id":` + itoa(s.UploadID) + `,"ids":["k:go","a:email"]}`
	s2 := stand(t, a.anfrage("POST", "/api/v1/profile/apply", body))
	if s2.Version == 0 || len(s2.Profil.Kenntnisse) != 1 || s2.Profil.Kenntnisse[0] != (profil.Kenntnis{Name: "Go", Stufe: "alltag"}) || s2.Profil.Angaben.Email != "max.muster@example.ch" {
		t.Errorf("%+v", s2)
	}
	if s2.UploadID != 0 || len(s2.Unterschiede) != 0 {
		t.Errorf("Entscheidung ist gefallen, es darf nichts mehr offen sein: %+v", s2)
	}
	// Dieselbe Entscheidung ein zweites Mal: nicht mehr aktuell.
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", body), http.StatusConflict)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestNichtsUebernehmenSchliesstDieEntscheidung(t *testing.T) {
	a := neuerAblauf(t, nil)
	s := stand(t, a.hochladen("datei", "cv.txt", []byte(testLebenslauf)))
	s2 := stand(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":`+itoa(s.UploadID)+`,"ids":[]}`))
	if s2.Version != 0 || s2.UploadID != 0 || len(s2.Unterschiede) != 0 || s2.Lebenslauf == nil {
		t.Errorf("%+v", s2)
	}
}

func TestApplyFehler(t *testing.T) {
	a := neuerAblauf(t, nil)
	s := stand(t, a.hochladen("datei", "cv.txt", []byte(testLebenslauf)))
	id := itoa(s.UploadID)
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":`+id+`,"ids":["k:gibtsnicht"]}`), 422)
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":0,"ids":[]}`), 400)
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":`+id+`,"ids":[],"x":1}`), 400)
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":999,"ids":[]}`), 409)
	// Ein neuerer Upload macht den alten ungültig.
	stand(t, a.hochladen("datei", "neu.txt", []byte(testLebenslauf+"\nPostgreSQL\n")))
	fehlerText(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":`+id+`,"ids":["k:go"]}`), 409)
	// Nach den Fehlern ist weiter nichts im Profil.
	if s := stand(t, a.anfrage("GET", "/api/v1/profile/structured", "")); s.Version != 0 {
		t.Errorf("Version %d", s.Version)
	}
}

func TestKeineUnterschiedeNachZweitemUpload(t *testing.T) {
	a := neuerAblauf(t, nil)
	s := stand(t, a.hochladen("datei", "cv.md", []byte(testLebenslauf)))
	var ids []string
	for _, u := range s.Unterschiede {
		ids = append(ids, `"`+u.ID+`"`)
	}
	stand(t, a.anfrage("POST", "/api/v1/profile/apply", `{"upload_id":`+itoa(s.UploadID)+`,"ids":[`+strings.Join(ids, ",")+`]}`))

	s2 := stand(t, a.hochladen("datei", "cv.md", []byte(testLebenslauf)))
	if s2.UploadID != 0 || len(s2.Unterschiede) != 0 || s2.Lebenslauf == nil {
		t.Errorf("gleicher Lebenslauf: %+v", s2)
	}
	if len(a.dateien()) != 2 {
		t.Errorf("beide Dateien bleiben liegen: %v", a.dateien())
	}
}

func TestUploadAbgelehnt(t *testing.T) {
	a := neuerAblauf(t, nil)
	gross := append([]byte("# Max Muster\n"), bytes.Repeat([]byte("a"), profil.MaxDatei)...)
	faelle := []struct {
		name, feld, datei string
		inhalt            []byte
		status            int
		text              string
	}{
		{"Programm als PDF getarnt", "datei", "cv.pdf", []byte("MZ\x90\x00\x03"), 415, "Diese Datei geht nicht"},
		{"Skript", "datei", "cv.php", []byte("<?php echo 1;"), 415, "Diese Datei geht nicht"},
		{"HTML als Text", "datei", "cv.html", []byte("<html>"), 415, "Diese Datei geht nicht"},
		{"Binär als Text", "datei", "cv.txt", []byte("abc\x00\x01"), 415, "Diese Datei geht nicht"},
		{"zu gross", "datei", "cv.md", gross, 413, "grösser als 2 MB"},
		{"leer", "datei", "cv.txt", nil, 422, "nicht lesbar"},
		{"falsches Feld", "anderes", "cv.txt", []byte("Kenntnisse\nGo"), 400, "fehlt die Datei"},
		{"nichts erkannt", "datei", "cv.txt", []byte("Das ist ein Brief ohne Struktur und ohne Angaben."), 422, "nichts erkannt"},
	}
	for _, f := range faelle {
		got := fehlerText(t, a.hochladen(f.feld, f.datei, f.inhalt), f.status)
		if !strings.Contains(got, f.text) {
			t.Errorf("%s: %q", f.name, got)
		}
	}
	if n := a.dateien(); len(n) != 0 {
		t.Errorf("abgelehnte Dateien dürfen nicht liegen bleiben: %v", n)
	}
	if s := stand(t, a.anfrage("GET", "/api/v1/profile/structured", "")); s.Lebenslauf != nil {
		t.Errorf("%+v", s.Lebenslauf)
	}
}

func TestUploadKeinMultipart(t *testing.T) {
	a := neuerAblauf(t, nil)
	r := httptest.NewRequest("POST", "/api/v1/profile/upload", strings.NewReader(testLebenslauf))
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, r)
	fehlerText(t, rec, 415)
}

func TestUploadOhneDatenordner(t *testing.T) {
	u := neueUmgebung(t, nil)
	fehlerText(t, u.hochladen("datei", "cv.md", []byte(testLebenslauf)), 501)
}

type attrappeLeser struct {
	text string
	err  error
	pfad string
}

func (l *attrappeLeser) Text(_ context.Context, _ string, _ []byte, pfad string) (string, error) {
	l.pfad = pfad
	return l.text, l.err
}

func TestPDFLeserFehlerZeigtKeineInterna(t *testing.T) {
	leser := &attrappeLeser{err: errors.New("pypdf: Traceback in /opt/stellwerk/geheim.py")}
	a := neuerAblauf(t, func(d *Deps) { d.Textleser = leser })
	got := fehlerText(t, a.hochladen("datei", "cv.pdf", []byte("%PDF-1.7 erfunden")), 422)
	if !strings.Contains(got, "Datei nicht lesbar") || strings.Contains(got, "geheim") || strings.Contains(got, "Traceback") {
		t.Errorf("%q", got)
	}
	if n := a.dateien(); len(n) != 0 {
		t.Errorf("Datei bleibt liegen: %v", n)
	}
	// Mit Text klappt dasselbe, und der Leser bekommt den Servernamen, nicht den des Nutzers.
	leser.err, leser.text = nil, testLebenslauf
	s := stand(t, a.hochladen("datei", "Gehalt 2026.pdf", []byte("%PDF-1.7 erfunden")))
	if s.Lebenslauf == nil || s.Lebenslauf.Typ != "pdf" || strings.Contains(leser.pfad, "Gehalt") || !strings.HasPrefix(leser.pfad, a.daten) {
		t.Errorf("%+v pfad=%s", s.Lebenslauf, leser.pfad)
	}
}

func TestLebenslaufDownload(t *testing.T) {
	a := neuerAblauf(t, nil)
	stand(t, a.hochladen("datei", "x.md", []byte(testLebenslauf)))
	rec := a.anfrage("GET", "/api/v1/profile/cv", "")
	if rec.Code != 200 || rec.Body.String() != testLebenslauf {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
	h := rec.Header()
	if h.Get("Content-Disposition") != `attachment; filename="Lebenslauf.md"` || !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("Kopfzeilen: %v", h)
	}
}

func TestNeueProfilRoutenBraucheToken(t *testing.T) {
	u := neueUmgebung(t, nil)
	for _, r := range []struct{ m, p string }{
		{"GET", "/api/v1/profile/structured"}, {"PUT", "/api/v1/profile/structured"},
		{"POST", "/api/v1/profile/upload"}, {"POST", "/api/v1/profile/apply"}, {"GET", "/api/v1/profile/cv"},
	} {
		rec := httptest.NewRecorder()
		u.h.ServeHTTP(rec, httptest.NewRequest(r.m, r.p, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s ohne Token: %d", r.m, r.p, rec.Code)
		}
	}
}
