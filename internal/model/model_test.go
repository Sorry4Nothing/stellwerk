package model

import "testing"

func TestDedupeKey(t *testing.T) {
	a := DedupeKey("Muster AG", "ICT Supporter 80-100% (m/w/d)", "Musterstadt")
	b := DedupeKey("muster ag", "ICT-Supporter (w/m/d)", " Musterstadt ")
	if a != b {
		t.Fatalf("gleiche Stelle, verschiedene Schlüssel:\n%q\n%q", a, b)
	}
	if a == DedupeKey("Muster AG", "ICT Supporter", "Beispieldorf") {
		t.Fatal("anderer Ort muss anderer Schlüssel sein")
	}
}

func TestStatusGueltig(t *testing.T) {
	if !StatusBeworben.Gueltig() || Status("quatsch").Gueltig() {
		t.Fatal("Status-Prüfung falsch")
	}
}
