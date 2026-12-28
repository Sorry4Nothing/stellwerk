// Stellwerk sucht Stellen, filtert sie grob und führt Bewerbungen.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // Zeitzonen-Daten einbetten, damit Europe/Zurich auch im schlanken Container gefunden wird

	"github.com/Sorry4Nothing/stellwerk/internal/ablage"
	"github.com/Sorry4Nothing/stellwerk/internal/angaben"
	"github.com/Sorry4Nothing/stellwerk/internal/api"
	"github.com/Sorry4Nothing/stellwerk/internal/backup"
	"github.com/Sorry4Nothing/stellwerk/internal/bewertung"
	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/adzuna"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/firmen"
	"github.com/Sorry4Nothing/stellwerk/internal/crawler/mail"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
	"github.com/Sorry4Nothing/stellwerk/internal/dossier"
	"github.com/Sorry4Nothing/stellwerk/internal/einstellungen"
	"github.com/Sorry4Nothing/stellwerk/internal/entdecken"
	"github.com/Sorry4Nothing/stellwerk/internal/entwurf"
	"github.com/Sorry4Nothing/stellwerk/internal/geo"
	"github.com/Sorry4Nothing/stellwerk/internal/importer"
	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/runner"
	"github.com/Sorry4Nothing/stellwerk/internal/server"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
	"github.com/Sorry4Nothing/stellwerk/internal/versand"
	"github.com/Sorry4Nothing/stellwerk/internal/vorfilter"
	"github.com/Sorry4Nothing/stellwerk/internal/vorlage"
	"github.com/Sorry4Nothing/stellwerk/internal/web"
)

// sicherungenBehalten: so viele tägliche Sicherungen bleiben, lokal und in der Ablage.
const sicherungenBehalten = 14

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	var err error
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		err = healthcheck() // für den Docker-Healthcheck: das Image hat kein curl
	} else if len(os.Args) == 3 && os.Args[1] == "import" {
		err = importieren(log, os.Args[2]) // stellwerk import <datei>: Stellenliste einlesen
	} else if len(os.Args) >= 2 && os.Args[1] == "bewertung-vergleich" {
		err = vergleichen(log, os.Args[2:], os.Stdout) // Modelle nebeneinander prüfen, schreibt nichts in die Datenbank
	} else if len(os.Args) >= 2 && os.Args[1] == "anschreiben-probe" {
		err = probieren(log, os.Args[2:], os.Stdout) // Probebriefe je Modell, ändert nichts an den Stellen
	} else if len(os.Args) >= 2 && os.Args[1] == "dubletten-paare" {
		err = dublettenPaare(os.Args[2:], os.Stdout) // zeigt Paare mit Titelanfang, ändert nichts
	} else if len(os.Args) >= 2 && os.Args[1] == "dubletten-zusammenfuehren" {
		err = dublettenZusammenfuehren(os.Args[2:], os.Stdout) // fasst genau die genannten Paare zusammen
	} else {
		err = run(log)
	}
	if err != nil {
		log.Error("Programm beendet", "fehler", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}

	// Bei Strg+C oder docker stop sauber herunterfahren.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d, err := db.Oeffnen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	st := store.New(d)

	if err := quellenAusFirmenliste(ctx, st, cfg.FirmenPfad, log); err != nil {
		return err
	}
	adapter := map[string]crawler.Adapter{} // die Firmen folgen unten, sie brauchen die Regeln des Vorfilters
	// Quellen mit Schlüssel: jede Quelle trägt sich hier selbst ein, in einem eigenen Block.
	// Muster: schluesselQuelle(ctx, st, "Name", model.ArtX, cfg.XKey != "", log), dann bei
	// gesetztem Schlüssel adapter[model.ArtX] = ...Neu(...). Ohne Schlüssel kein Adapter, keine Anfrage.
	//
	// adzuna (#72):
	if err := schluesselQuelle(ctx, st, "Adzuna", model.ArtAdzuna, cfg.AdzunaID != "" && cfg.AdzunaKey != "", log); err != nil {
		return err
	}
	if cfg.AdzunaID != "" && cfg.AdzunaKey != "" {
		adzunaEinst := &einstellungen.Dienst{Store: st, Datei: cfg.Datei, Log: log}
		adapter[model.ArtAdzuna] = adzuna.Neu(cfg.AdzunaID, cfg.AdzunaKey, adzuna.Optionen{
			Umkreis: func(ctx context.Context) int { // Umkreis aus den Einstellungen, bei jedem Lauf neu gelesen
				if e, err := adzunaEinst.Lesen(ctx); err == nil {
					return e.UmkreisKm
				}
				return 0
			},
		})
	}
	// job-mails (#87):
	if err := mailEinrichten(ctx, st, cfg.Mail, adapter, log); err != nil {
		return err
	}
	//
	// Suchbegriffe, Stichwörter und Suchzeiten kommen aus den Einstellungen im Dashboard,
	// dann aus config.yaml; K.o.-Wörter und Mindestpensum zusätzlich aus dem Suchprofil (STELLWERK_PROFIL). Der Vorfilter und der Runner lesen sie bei jedem Lauf neu.
	einst := &einstellungen.Dienst{Store: st, Datei: cfg.Datei, Log: log, Profil: &vorfilter.ProfilDatei{Pfad: cfg.ProfilPfad, Log: log}}
	pruefen := einst.VorfilterFunc()
	// Der Vorfilter läuft sonst nur beim Anlegen: nach geänderten Regeln, Profil oder Text prüft dieser Teil alle neuen Stellen nochmals.
	neu := &vorfilter.Neupruefer{Speicher: st, Pruefen: pruefen, Log: log}
	// Jobseiten ohne ausgeschriebene Stelle: IT-Firmen, die Initiativbewerbungen annehmen, kommen in eine eigene Liste.
	initiativ := &entdecken.Initiativ{Speicher: st, Log: log}
	neu.KeineStelle = initiativ.AusStelle
	titelPasst := func(j model.Job) bool { return vorfilter.TitelPasst(einst.Vorfilter(ctx), j) }
	adapter[model.ArtFirma] = firmen.NeuMit(firmen.Optionen{
		Melden: initiativ.Melden,
		Bekannt: func(ctx context.Context, adresse string) []model.NeueStelle {
			b, err := st.BekannteMitText(ctx, adresse)
			if err != nil {
				log.Warn("Bekannte Stellen lesen", "fehler", err) // dann wird die Seite einfach nochmals gelesen
			}
			return b
		},
		Passt: func(titel string) bool { return titelPasst(model.Job{Titel: titel}) },
	})
	neuPruefen := func(ctx context.Context) { _, _ = neu.Lauf(ctx) }
	lauf := &runner.Runner{
		Store:      st,
		Client:     crawler.NewClient(),
		Adapter:    adapter,
		Suche:      cfg.Datei.Suche,
		SucheLesen: einst.Suche,
		Vorfilter:  pruefen,
		Log:        log,
	}
	lauf.VorfilterNeu = neuPruefen
	// Lokales Modell für die Bewertung (#88): ohne Adresse oder Modelle bleibt es aus, ohne Dienst und ohne Anfrage.
	var bewerter *bewertung.Dienst
	if cfg.LLMURL != "" && len(cfg.LLMModelle) > 0 {
		llm, err := bewertung.NeuClient(cfg.LLMURL, cfg.LLMModelle, cfg.LLMZeitlimit)
		if err != nil {
			return err
		}
		bewerter = &bewertung.Dienst{Store: st, Client: llm, ProfilPfad: cfg.ProfilPfad, PromptPfad: cfg.BewertungPrompt, Regeln: einst.Vorfilter, AlteNeu: cfg.LLMAlteNeu, ExternNeu: cfg.LLMExternNeu, Log: log}
		lauf.Nachlauf = bewerter.Anstossen
		bewerter.Anstossen(ctx) // Rückstand vom letzten Mal
		log.Info("Bewertung mit lokalem Modell eingerichtet", "modelle", len(cfg.LLMModelle))
	} else if cfg.LLMURL != "" || len(cfg.LLMModelle) > 0 {
		log.Warn("Bewertung bleibt aus: STELLWERK_LLM_URL und STELLWERK_LLM_MODELLE müssen beide gesetzt sein")
	}
	defer bewerter.Warten() // beim Beenden das Modell noch entladen lassen
	client := lauf.Client
	entdecker := &entdecken.Dienst{Speicher: st, Firmen: &entdecken.Overpass{Basis: cfg.OverpassURL}, Client: client, Einladung: initiativ.Melden, Log: log}
	// Mitte und Umkreis aus den Einstellungen; ohne Adresse und Umkreis gibt es nichts zu entdecken.
	ort := func(ctx context.Context) (model.Punkt, int, bool) {
		e, err := einst.Lesen(ctx)
		if err != nil || e.Zuhause == nil || e.UmkreisKm <= 0 {
			return model.Punkt{}, 0, false
		}
		return *e.Zuhause, e.UmkreisKm, true
	}
	// Der Suchlauf stösst nur die Firmenliste an; geprüft wird laufend im Hintergrund.
	lauf.Entdecken = func(ctx context.Context) {
		if mitte, km, ok := ort(ctx); ok {
			if err := entdecker.Aktualisieren(ctx, mitte, km); err != nil && ctx.Err() == nil {
				log.Warn("Firmenliste holen fehlgeschlagen", "fehler", err)
			}
		}
	}
	go neuPruefen(ctx) // einmal beim Start: Regeln oder Profil können sich seit dem letzten Lauf geändert haben
	// Fehlenden Inserat-Text holt der Lauf nach dem Durchgang bei der Karriereseite der Firma.
	// Der Vorfilter prüft die Stellen am Ende des Durchgangs ohnehin neu (VorfilterNeu), darum bleibt NachText leer.
	lauf.TextErgaenzen = (&entdecken.TextErgaenzer{Speicher: st, Client: client, Passt: titelPasst, Log: log}).Ergaenzen
	go entdecker.Laufend(ctx, ort)
	if _, err := runner.UhrzeitenLesen(cfg.Datei.Lauf.Zeiten); err != nil {
		return err
	}
	zone, err := time.LoadLocation(cfg.Zeitzone)
	if err != nil {
		return fmt.Errorf("Zeitzone %q: %w", cfg.Zeitzone, err)
	}
	go lauf.PlanenDynamisch(ctx, func(ctx context.Context) ([]runner.Uhrzeit, bool) {
		texte, aktiv := einst.Zeiten(ctx)
		z, err := runner.UhrzeitenLesen(texte)
		if err != nil {
			z, _ = runner.UhrzeitenLesen(nil) // gespeicherte Zeiten sind geprüft; im Zweifel die Vorgabe
		}
		return z, aktiv
	}, zone)
	go backup.Taeglich(ctx, d, cfg.BackupOrdner, sicherungenBehalten, zone, log)

	// Ablage (STELLWERK_ABLAGE): Kopien von Dossiers und Sicherungen, dazu die Beilagen. Ohne Ordner tut sie nichts.
	ablageDienst := ablage.Neu(ablage.Angaben{Store: st, Ordner: cfg.Ablage, DatenOrdner: cfg.DatenOrdner,
		BackupOrdner: cfg.BackupOrdner, Behalten: sicherungenBehalten, Zone: zone, Einstellungen: einst, Log: log})
	go ablageDienst.Laufend(ctx)

	dossiers := dossier.Neu(st, cfg.DatenOrdner).WithBeilagen(ablageDienst.Holen).WithNachErzeugen(ablageDienst.Vormerken)
	// Bewerbungen per Mail (#132) und Online-Formular (#133): ohne STELLWERK_VERSAND bleibt es beim Prüfen, es geht nichts raus.
	var zuordnen func(context.Context, []model.FormularFeld, []string) (map[string]string, error)
	if bewerter.Eingerichtet() {
		zuordnen = bewerter.Client.Zuordnen
	}
	versender := versand.Neu(versand.Angaben{Store: st, Dossiers: dossiers, Beilagen: ablageDienst.Wahl, BeilagenHolen: ablageDienst.Holen,
		Browser: versand.NeuerBrowser(cfg.Browser), Zuordnen: zuordnen, Kontext: ctx, DatenOrdner: cfg.DatenOrdner,
		Konfig: cfg.Versand, Zone: zone, Log: log,
		Ziel: func(ctx context.Context) int {
			e, err := einst.Lesen(ctx)
			if err != nil {
				log.Warn("Monatsziel lesen", "fehler", err)
			}
			return e.Monatsziel
		},
		Nachweis: func(ctx context.Context) bool {
			e, err := einst.Lesen(ctx)
			if err != nil {
				log.Warn("Einstellung Nachweis lesen", "fehler", err)
			}
			return e.Nachweis
		},
		Gesendet: func(ctx context.Context, id string) (bool, error) { return mail.Gesendet(ctx, cfg.Mail, id) },
	})
	log.Info("Versand", "modus", cfg.Versand.Modus, "formulare", cfg.Browser.URL != "")
	go versender.Laufend(ctx)
	defer func() { // eine begonnene Mail noch fertig senden, bevor die Datenbank schliesst
		stop()
		versender.Warten()
	}()

	// Anschreiben und Lebenslauf aus der eigenen Vorlage (#136): ohne Browser-Dienst gibt es kein PDF, ohne Modell
	// schreibt der Nutzer die Texte selbst.
	teile := entwurf.Teile{Store: st, Angaben: angaben.NeuerSpeicher(cfg.DatenOrdner), Dossiers: dossiers, Beilagen: ablageDienst,
		Einstellungen: einst.Lesen, Kontext: ctx, Zone: zone, Log: log}
	if druck := vorlage.NeuerDrucker(cfg.Browser); druck != nil {
		teile.Drucker = druck
	}
	if bewerter.Eingerichtet() {
		teile.Schreiber = bewerter.Client
	}
	briefe := entwurf.Neu(teile)
	briefeFertig := make(chan struct{})
	go func() { defer close(briefeFertig); briefe.Laufend(ctx) }()
	defer func() { // ein laufender Durchgang hält sein Ergebnis noch fest
		stop()
		<-briefeFertig
		briefe.Warten()
	}()

	deps := api.Deps{
		Angaben:        briefe,
		Anschreiben:    briefe,
		Store:          st,
		Log:            log,
		Token:          cfg.Token,
		Vorfilter:      pruefen,
		NeuPruefen:     neuPruefen,
		Laeufe:         lauf,
		Dossier:        dossiers,
		Versand:        versender,
		Ablage:         ablageDienst,
		Einstellungen:  einst,
		Geo:            &geo.Geocoder{Cache: st, Basis: cfg.GeoURL, Log: log, Kontext: ctx},
		APIPortAktiv:   cfg.APIAdresse != "",
		ProfilPfad:     cfg.ProfilPfad,
		DatenOrdner:    cfg.DatenOrdner,
		StammdatenPfad: cfg.StammdatenPfad,
		Bewertung:      bewerter,
	}

	// Dashboard-Port: Oberfläche und API ohne Token. Das Netz ist hier die
	// Zugangskontrolle: dieser Port gehört nur ins Heimnetz oder ins Tailscale,
	// nie ins Internet.
	dashAPI, err := api.HandlerOhneAnmeldung(deps)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", server.Health(d.PingContext))
	mux.Handle("/api/", dashAPI)
	mux.Handle("/", web.Handler())
	srvs := []*http.Server{server.Neu(cfg.Adresse, mux)}

	// API-Port mit Token für den MCP-Server, nur wenn STELLWERK_API_ADRESSE
	// gesetzt ist. Nicht nach aussen veröffentlichen.
	if cfg.APIAdresse != "" {
		tokenAPI, err := api.Handler(deps)
		if err != nil {
			return err
		}
		apiMux := http.NewServeMux()
		apiMux.Handle("/api/", tokenAPI)
		srvs = append(srvs, server.Neu(cfg.APIAdresse, apiMux))
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, s := range srvs {
			_ = s.Shutdown(shutdownCtx)
		}
	}()

	// Jeder Server läuft in einer eigenen Goroutine; der erste Fehler beendet das Programm.
	fehler := make(chan error, len(srvs))
	for _, s := range srvs {
		log.Info("Server startet", "adresse", s.Addr)
		go func() { fehler <- s.ListenAndServe() }()
	}
	for range srvs {
		if err := <-fehler; err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop()
			return err
		}
	}
	return nil
}

// quellenAusFirmenliste legt für jede Firma der Liste eine Quelle an (falls ein Pfad
// gesetzt ist). Bestehende Quellen bleiben unverändert.
func quellenAusFirmenliste(ctx context.Context, st *store.Store, pfad string, log *slog.Logger) error {
	if pfad == "" {
		return nil
	}
	liste, err := firmen.Laden(pfad)
	if errors.Is(err, fs.ErrNotExist) {
		// Ohne Liste läuft Stellwerk trotzdem; Quellen kommen dann nur aus der Datenbank.
		log.Warn("Firmenliste fehlt, keine Firmen-Quellen angelegt", "pfad", pfad)
		return nil
	}
	if err != nil {
		return fmt.Errorf("Firmenliste: %w", err)
	}
	for _, f := range liste {
		name, adresse := f.Quelle()
		if _, err := st.QuelleAnlegen(ctx, name, model.ArtFirma, adresse); err != nil {
			return fmt.Errorf("Quelle %q: %w", name, err)
		}
	}
	log.Info("Firmenliste gelesen", "firmen", len(liste))
	return nil
}

// importieren liest eine Stellenliste (Markdown-Tabelle) in die Datenbank und beendet sich.
func importieren(log *slog.Logger, datei string) error {
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}
	f, err := os.Open(datei)
	if err != nil {
		return err
	}
	defer f.Close()
	zeilen, fehler := importer.Lesen(f)
	for _, e := range fehler {
		log.Warn("Zeile übersprungen", "fehler", e)
	}

	ctx := context.Background()
	d, err := db.Oeffnen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	st := store.New(d)
	einst := &einstellungen.Dienst{Store: st, Datei: cfg.Datei, Profil: &vorfilter.ProfilDatei{Pfad: cfg.ProfilPfad, Log: log}}
	erg, err := importer.Importieren(ctx, st, zeilen, einst.VorfilterFunc())
	if err != nil {
		return err
	}
	log.Info("Import fertig", "neu", erg.Neu, "schon_vorhanden", erg.Bekannt, "uebersprungen", len(fehler))
	return nil
}

// healthcheck fragt den eigenen /health ab und beendet sich mit Fehler, wenn er nicht ok antwortet.
func healthcheck() error {
	adresse := os.Getenv("STELLWERK_ADDR")
	if adresse == "" {
		adresse = ":8080"
	}
	if adresse[0] == ':' {
		adresse = "127.0.0.1" + adresse
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + adresse + "/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: HTTP %d", resp.StatusCode)
	}
	return nil
}
