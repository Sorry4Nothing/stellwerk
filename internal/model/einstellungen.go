package model

// Punkt ist eine Stelle auf der Karte (Breite und Länge in Grad).
type Punkt struct {
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Name string  `json:"name"` // Anzeigename des Dienstes, z. B. «Dorfstrasse 12, Beispieldorf»
}

// SucheZeiten sagt, ob und wann der Server selbst sucht.
type SucheZeiten struct {
	Aktiv  bool     `json:"aktiv"`
	Zeiten []string `json:"zeiten"` // HH:MM, aufsteigend
}

// Einstellungen sind die Angaben aus dem Dashboard. Sie ersetzen die
// Suchbegriffe in config.yaml; config.yaml liefert nur die Vorgaben.
type Einstellungen struct {
	Adresse      string      `json:"adresse"` // Heimadresse, nur lokal gespeichert
	Zuhause      *Punkt      `json:"zuhause"` // nil = keine Adresse oder noch nicht gefunden
	UmkreisKm    int         `json:"umkreis_km"`
	Stichwoerter []string    `json:"stichwoerter"` // «React» sucht, «-Senior» schliesst aus
	PensumMin    int         `json:"pensum_min"`   // 0 (egal), 60, 80 oder 100
	StartDatum   string      `json:"start_datum"`  // JJJJ-MM-TT oder leer
	Suche        SucheZeiten `json:"suche"`
	// BeilagenStandard sind die Beilagen für IT-Stellen, solange bei der Bewerbung nichts gewählt ist.
	BeilagenStandard []string `json:"beilagen_standard"`
	Monatsziel       int      `json:"monatsziel"` // Bewerbungen pro Monat, 0 = keines
}
