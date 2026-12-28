package model

import "time"

// Beilage ist eine Datei aus dem Ordner «Beilagen» der Ablage.
type Beilage struct {
	Name    string `json:"name"`
	Typ     string `json:"typ"` // pdf, jpg oder png
	Groesse int64  `json:"groesse"`
}

// AblageStand sagt, ob der Ordner aus STELLWERK_ABLAGE da ist und was noch zu kopieren ist.
type AblageStand struct {
	Eingerichtet bool       `json:"eingerichtet"`
	Erreichbar   bool       `json:"erreichbar"`
	Geprueft     *time.Time `json:"geprueft"` // letzter Abgleich, null = noch keiner
	Offen        int        `json:"offen"`    // Dossiers, deren Kopie noch aussteht
	Fehler       string     `json:"fehler"`   // kurzer Satz ohne Pfade, leer = alles gut
}

// Herkunft der gewählten Beilagen.
const (
	BeilagenEigene   = "eigene"   // für diese Bewerbung gewählt
	BeilagenStandard = "standard" // Standard für IT-Stellen aus den Einstellungen
	BeilagenKeine    = "keine"    // nichts gewählt, kein Standard
)

// BeilagenWahl sind die Beilagen einer Bewerbung, in der Reihenfolge der PDF.
type BeilagenWahl struct {
	Namen    []string `json:"namen"`
	Herkunft string   `json:"herkunft"`
}

// GrosseBewerbung: ab dieser Grösse (Bytes) warnt das Dashboard, weil viele Postfächer grosse Mails ablehnen.
const GrosseBewerbung = 10_000_000

// BewerbungPDF ist die fertige PDF aus Anschreiben, Lebenslauf und Beilagen.
type BewerbungPDF struct {
	Version  int      `json:"version"`
	Groesse  int64    `json:"groesse"`
	Gross    bool     `json:"gross"` // ab GrosseBewerbung
	SHA256   string   `json:"sha256"`
	Beilagen []string `json:"beilagen"`
	Quelle   string   `json:"-"` // Prüfsumme der Dateien, aus denen sie entstand (dossier.Quelle)
}
