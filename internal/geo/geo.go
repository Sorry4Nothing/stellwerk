// Paket geo macht aus einer Adresse oder einem Ort Koordinaten, über
// OpenStreetMap Nominatim. Das geschieht nur auf dem Server, nie im Browser.
// Regeln des Dienstes: ehrlicher User-Agent, höchstens eine Anfrage pro
// Sekunde, jedes Ergebnis wird gespeichert und nie ein zweites Mal gefragt.
// Adressen und Orte kommen nie in ein Log.
package geo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// UserAgent nennt uns dem Dienst ehrlich beim Namen (Nutzungsrichtlinie von Nominatim).
const UserAgent = "Stellwerk/1.0 (+https://github.com/Sorry4Nothing/stellwerk)"

const (
	standardBasis   = "https://nominatim.openstreetmap.org"
	standardAbstand = 1100 * time.Millisecond // etwas mehr als die erlaubte eine Anfrage pro Sekunde
	maxAnfrage      = 200                     // Zeichen
	maxAntwort      = 1 << 20                 // Byte
	pauseNachFehler = time.Minute
)

var (
	// ErrNichtGefunden: der Dienst kennt die Adresse oder den Ort nicht.
	ErrNichtGefunden = errors.New("Adresse nicht gefunden")
	// ErrNichtErreichbar: der Dienst antwortet nicht oder falsch. Wird nicht gespeichert.
	ErrNichtErreichbar = errors.New("Adressdienst nicht erreichbar")
)

// Cache ist der Zwischenspeicher (umgesetzt von store.Store).
type Cache interface {
	GeoLesen(ctx context.Context, anfrage string) (p *model.Punkt, bekannt bool, err error)
	GeoSchreiben(ctx context.Context, anfrage string, p *model.Punkt) error
}

// Geocoder fragt Nominatim, höflich und mit Zwischenspeicher. Nullwerte genügen
// bis auf Cache.
type Geocoder struct {
	Cache   Cache
	Basis   string        // Vorgabe https://nominatim.openstreetmap.org
	Client  *http.Client  // Vorgabe: 8 Sekunden Zeitlimit
	Abstand time.Duration // Vorgabe 1,1 s zwischen zwei Anfragen
	Land    string        // Länderfilter (ISO-Kürzel, kommagetrennt), Vorgabe «ch»
	Log     *slog.Logger
	Kontext context.Context // für die Hintergrundsuche, Vorgabe context.Background()

	mu     sync.Mutex // eine Anfrage zugleich, mit Abstand
	letzte time.Time

	qmu        sync.Mutex
	vorgemerkt map[string]string // Schlüssel -> Ortstext, noch zu fragen
	laeuft     bool
	pause      time.Time // bis dahin keine neuen Anfragen im Hintergrund
	wg         sync.WaitGroup
}

// schluessel vereinheitlicht einen Text für den Zwischenspeicher.
func schluessel(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func (g *Geocoder) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 8 * time.Second}
}

// Zwischengespeichert fragt nur den Speicher, nie das Netz.
// bekannt = false: noch nie gefragt. p = nil bei bekannt: der Dienst kannte den Ort nicht.
func (g *Geocoder) Zwischengespeichert(ctx context.Context, text string) (p *model.Punkt, bekannt bool, err error) {
	return g.Cache.GeoLesen(ctx, schluessel(text))
}

// Suchen liefert die Koordinaten, aus dem Speicher oder, einmalig, von Nominatim.
// Fehler: ErrNichtGefunden oder ErrNichtErreichbar.
func (g *Geocoder) Suchen(ctx context.Context, text string) (model.Punkt, error) {
	key := schluessel(text)
	if key == "" || utf8.RuneCountInString(key) > maxAnfrage {
		return model.Punkt{}, ErrNichtGefunden
	}
	if p, bekannt, err := g.Cache.GeoLesen(ctx, key); err != nil {
		return model.Punkt{}, err
	} else if bekannt {
		return alsErgebnis(p)
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	// Während wir auf die Reihe gewartet haben, kann ein anderer denselben Ort geholt haben.
	if p, bekannt, err := g.Cache.GeoLesen(ctx, key); err != nil {
		return model.Punkt{}, err
	} else if bekannt {
		return alsErgebnis(p)
	}
	if err := g.warten(ctx); err != nil {
		return model.Punkt{}, err
	}
	p, err := g.abrufen(ctx, key)
	g.letzte = time.Now()
	if err != nil && !errors.Is(err, ErrNichtGefunden) {
		return model.Punkt{}, err
	}
	// Auch «nicht gefunden» wird gespeichert, damit nie doppelt gefragt wird.
	if werr := g.Cache.GeoSchreiben(ctx, key, p); werr != nil {
		return model.Punkt{}, werr
	}
	return alsErgebnis(p)
}

func alsErgebnis(p *model.Punkt) (model.Punkt, error) {
	if p == nil {
		return model.Punkt{}, ErrNichtGefunden
	}
	return *p, nil
}

// warten sorgt für den Abstand zur letzten Anfrage. Aufrufer hält g.mu.
func (g *Geocoder) warten(ctx context.Context) error {
	abstand := g.Abstand
	if abstand == 0 {
		abstand = standardAbstand
	}
	rest := time.Until(g.letzte.Add(abstand))
	if rest <= 0 {
		return nil
	}
	t := time.NewTimer(rest)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type nominatimTreffer struct {
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	DisplayName string `json:"display_name"`
}

// abrufen fragt Nominatim. Es gibt (nil, ErrNichtGefunden) zurück, wenn es keinen Treffer gibt.
func (g *Geocoder) abrufen(ctx context.Context, anfrage string) (*model.Punkt, error) {
	basis := g.Basis
	if basis == "" {
		basis = standardBasis
	}
	land := g.Land
	if land == "" {
		land = "ch"
	}
	q := url.Values{"q": {anfrage}, "format": {"jsonv2"}, "limit": {"1"}, "countrycodes": {land}, "accept-language": {"de"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(basis, "/")+"/search?"+q.Encode(), nil)
	if err != nil {
		return nil, ErrNichtErreichbar
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := g.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Der Fehler enthielte die Adresse (sie steht in der URL): nicht ins Log.
		g.log().Warn("Adressdienst nicht erreichbar")
		return nil, ErrNichtErreichbar
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		g.log().Warn("Adressdienst antwortet mit Fehler", "status", resp.StatusCode)
		return nil, ErrNichtErreichbar
	}
	var treffer []nominatimTreffer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAntwort)).Decode(&treffer); err != nil {
		g.log().Warn("Antwort des Adressdienstes nicht lesbar")
		return nil, ErrNichtErreichbar
	}
	if len(treffer) == 0 {
		return nil, ErrNichtGefunden
	}
	lat, e1 := strconv.ParseFloat(treffer[0].Lat, 64)
	lon, e2 := strconv.ParseFloat(treffer[0].Lon, 64)
	if e1 != nil || e2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, ErrNichtErreichbar
	}
	name := treffer[0].DisplayName
	if utf8.RuneCountInString(name) > 200 {
		name = string([]rune(name)[:200])
	}
	return &model.Punkt{Lat: lat, Lon: lon, Name: name}, nil
}

func (g *Geocoder) log() *slog.Logger {
	if g.Log != nil {
		return g.Log
	}
	return slog.Default()
}

// Vormerken lässt einen Ort im Hintergrund nachschlagen (ein Ort nach dem anderen,
// mit Abstand). Das Ergebnis liegt danach im Speicher. Nach einem Ausfall des
// Dienstes ruht die Hintergrundsuche eine Minute.
func (g *Geocoder) Vormerken(text string) {
	key := schluessel(text)
	if key == "" || utf8.RuneCountInString(key) > maxAnfrage {
		return
	}
	g.qmu.Lock()
	defer g.qmu.Unlock()
	if time.Now().Before(g.pause) {
		return
	}
	if g.vorgemerkt == nil {
		g.vorgemerkt = map[string]string{}
	}
	g.vorgemerkt[key] = text
	if !g.laeuft {
		g.laeuft = true
		g.wg.Add(1)
		go g.hintergrund()
	}
}

func (g *Geocoder) hintergrund() {
	defer g.wg.Done()
	ctx := g.Kontext
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		g.qmu.Lock()
		var text string
		for k, v := range g.vorgemerkt {
			text = v
			delete(g.vorgemerkt, k)
			break
		}
		if text == "" || ctx.Err() != nil {
			g.laeuft = false
			g.qmu.Unlock()
			return
		}
		g.qmu.Unlock()

		_, err := g.Suchen(ctx, text)
		if err != nil && !errors.Is(err, ErrNichtGefunden) {
			g.qmu.Lock()
			g.pause = time.Now().Add(pauseNachFehler)
			g.vorgemerkt = nil
			g.laeuft = false
			g.qmu.Unlock()
			return
		}
	}
}

// Warten blockiert, bis die Hintergrundsuche fertig ist (für Tests und das Herunterfahren).
func (g *Geocoder) Warten() { g.wg.Wait() }

// Entfernung gibt die Luftlinie zwischen zwei Punkten in Kilometern zurück (Haversine).
func Entfernung(a, b model.Punkt) float64 {
	const radius = 6371.0088
	rad := func(g float64) float64 { return g * math.Pi / 180 }
	dLat, dLon := rad(b.Lat-a.Lat), rad(b.Lon-a.Lon)
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(rad(a.Lat))*math.Cos(rad(b.Lat))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * radius * math.Asin(math.Sqrt(h))
}
