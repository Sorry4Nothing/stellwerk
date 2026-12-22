// Paket entdecken findet Firmen im Umkreis, die eine Karriereseite mit Stellen
// haben, und legt sie als Quellen an. Die Firmen kommen aus OpenStreetMap
// (Overpass): offene Daten, ausdrücklich zum Abfragen gedacht. Google Maps
// lesen wir nicht aus, das verbieten dessen Nutzungsbedingungen.
package entdecken

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// UserAgent nennt uns dem Dienst ehrlich beim Namen.
const UserAgent = "Stellwerk/1.0 (+https://github.com/Sorry4Nothing/stellwerk)"

const (
	standardOverpass = "https://overpass-api.de/api/interpreter"
	maxAntwort       = 32 << 20
)

// Overpass fragt Firmen mit Webseite ab.
type Overpass struct {
	Basis  string       // Vorgabe https://overpass-api.de/api/interpreter
	Client *http.Client // Vorgabe: 200 Sekunden Zeitlimit
}

// Firma ist ein Eintrag aus OpenStreetMap mit Webseite.
type Firma struct {
	Name    string
	Ort     string
	Website string
	IT      bool // nach OSM-Tags oder Namen eine IT-Firma (istITFirma)
}

// sperrliste: Adressen, die keine Firmenseite sind.
var sperrliste = []string{"facebook.", "instagram.", "linkedin.", "xing.", "twitter.", "x.com", "youtube.", "google.", "tripadvisor.", "wikipedia."}

// Firmen liefert Büros, Handwerk, Industrie, Gesundheit, Schulen und Gemeinden
// mit Webseite im Umkreis. Ladengeschäfte und Gastronomie lassen wir weg: sie
// haben fast nie eine Stellenseite. Der Mittelpunkt wird auf zwei Stellen
// (rund einen Kilometer) gerundet, die genaue Heimadresse geht nicht nach aussen.
func (o *Overpass) Firmen(ctx context.Context, mitte model.Punkt, radiusKm int) ([]Firma, error) {
	radiusKm = max(radiusKm, 1) // die Obergrenze setzen die Einstellungen
	rund := func(v float64) float64 { return math.Round(v*100) / 100 }
	umkreis := fmt.Sprintf("(around:%d,%.2f,%.2f)", radiusKm*1000, rund(mitte.Lat), rund(mitte.Lon))
	const web = `["name"][~"^(contact:)?website$"~"."]`
	var q strings.Builder
	q.WriteString("[out:json][timeout:180];(")
	for _, f := range []string{
		`["office"]`, `["craft"]`, `["industrial"]`, `["healthcare"]`, `["man_made"="works"]`,
		`["amenity"~"^(hospital|clinic|school|university|college|research_institute|townhall)$"]`,
	} {
		q.WriteString("nwr" + umkreis + web + f + ";")
	}
	q.WriteString(");out tags center;")

	basis := o.Basis
	if basis == "" {
		basis = standardOverpass
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, basis, strings.NewReader(url.Values{"data": {q.String()}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := o.Client
	if c == nil {
		c = &http.Client{Timeout: 200 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Overpass: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Overpass: HTTP %d", resp.StatusCode)
	}
	var antwort struct {
		Elements []struct {
			Tags map[string]string `json:"tags"`
		} `json:"elements"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAntwort)).Decode(&antwort); err != nil {
		return nil, fmt.Errorf("Overpass: Antwort nicht lesbar: %w", err)
	}
	var out []Firma
	for _, e := range antwort.Elements {
		site := e.Tags["website"]
		if site == "" {
			site = e.Tags["contact:website"]
		}
		wurzel, ok := wurzelAdresse(site)
		if !ok {
			continue
		}
		ort := e.Tags["addr:city"]
		if ort == "" {
			ort = e.Tags["addr:place"]
		}
		name := strings.TrimSpace(e.Tags["name"])
		out = append(out, Firma{Name: name, Ort: ort, Website: wurzel, IT: istITFirma(e.Tags, name)})
	}
	return out, nil
}

// wurzelAdresse macht aus einer Angabe wie «www.beispiel.ch/de/» die Startseite
// «https://www.beispiel.ch/». Soziale Netze und ähnliche Seiten gelten nicht.
func wurzelAdresse(roh string) (string, bool) {
	roh = strings.TrimSpace(roh)
	if roh == "" {
		return "", false
	}
	if !strings.Contains(roh, "://") {
		roh = "https://" + roh
	}
	u, err := url.Parse(roh)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.Contains(u.Hostname(), ".") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range sperrliste {
		if strings.Contains(host, s) {
			return "", false
		}
	}
	return "https://" + host + "/", true
}

// hostSchluessel vergleicht Hosts ohne «www.».
func hostSchluessel(adresse string) string {
	u, err := url.Parse(adresse)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
