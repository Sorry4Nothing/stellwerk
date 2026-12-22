package store

import (
	"context"
	"errors"
	"testing"
)

func TestProfilVersionenBleibenErhalten(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	if _, err := s.ProfilAktuell(ctx); !errors.Is(err, ErrNichtGefunden) {
		t.Fatalf("leer: %v", err)
	}
	v1, _ := s.ProfilSpeichern(ctx, "manuell", `{"name":"Max Muster"}`)
	v2, _ := s.ProfilSpeichern(ctx, "manuell", `{"name":"Max Beispiel"}`)
	a, err := s.ProfilAktuell(ctx)
	if err != nil || a.ID != v2.ID || a.JSON != `{"name":"Max Beispiel"}` || v2.ID <= v1.ID {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO profil_version (erstellt, quelle, json) VALUES ('x', 'fremd', '{}')`); err == nil {
		t.Error("unbekannte Quelle muss die Datenbank ablehnen")
	}
}

func TestLebenslaufNurDerNeuesteIstOffen(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	l1, err := s.LebenslaufAnlegen(ctx, "pdf", 100, "lebenslauf/a.pdf", `{}`, true)
	if err != nil {
		t.Fatal(err)
	}
	l2, _ := s.LebenslaufAnlegen(ctx, "md", 50, "lebenslauf/b.md", `{}`, true)
	n, _ := s.LebenslaufNeuester(ctx)
	if n.ID != l2.ID || !n.Offen || n.Typ != "md" {
		t.Fatalf("%+v", n)
	}
	// Der erste ist erledigt und lässt sich nicht mehr entscheiden.
	if err := s.LebenslaufErledigen(ctx, l1.ID, ""); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("alter Lebenslauf: %v", err)
	}
	// Übernehmen: neue Profilversion und erledigt in einem Schritt.
	if err := s.LebenslaufErledigen(ctx, l2.ID, `{"name":"Max Muster"}`); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.ProfilAktuell(ctx); p.Quelle != "lebenslauf" || p.JSON != `{"name":"Max Muster"}` {
		t.Errorf("%+v", p)
	}
	if n, _ := s.LebenslaufNeuester(ctx); n.Offen {
		t.Error("muss erledigt sein")
	}
	if err := s.LebenslaufErledigen(ctx, l2.ID, `{"name":"zweites Mal"}`); !errors.Is(err, ErrNichtGefunden) {
		t.Errorf("zweites Mal: %v", err)
	}
	if p, _ := s.ProfilAktuell(ctx); p.JSON != `{"name":"Max Muster"}` {
		t.Errorf("zweites Mal darf nichts schreiben: %+v", p)
	}
}
