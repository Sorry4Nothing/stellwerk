# Stellwerk

[![CI](https://github.com/Sorry4Nothing/stellwerk/actions/workflows/ci.yml/badge.svg)](https://github.com/Sorry4Nothing/stellwerk/actions/workflows/ci.yml)

Stellwerk sucht automatisch IT-Stellen, filtert sie grob, zeigt sie in einem Dashboard und führt Bewerbungen vom Fund bis zur Antwort. Bewerben tut immer der Mensch: Stellwerk verschickt nur, was er geprüft und freigegeben hat.

Status: im Aufbau.

## So sieht es aus

Dunkles Dashboard mit erfundenen Beispieldaten (Firmen, Orte und Personen gibt es nicht).

![Karte: offene Stellen mit Match-Wert und Entfernung rund um das Zuhause, links die Liste nach Match sortiert](docs/bilder/karte.png)

![Stellen: Liste der noch nicht beworbenen Stellen mit Match in Prozent, Firma, Ort, Pensum und Funddatum](docs/bilder/stellen.png)

![Bewerbungen: Sankey-Diagramm von allen Stellen über Beworben und Gespräch bis zur Zusage oder Absage, oben die Hinweise zum Nachfassen und zu anstehenden Gesprächen](docs/bilder/bewerbungen.png)

![Statistik: Quoten von der Bewerbung bis zur Zusage, Stand der Bewerbungen, Antwortdauer, Gesprächsquote nach Match und Quelle, Bewerbungen pro Monat](docs/bilder/statistik.png)

## Architektur

```mermaid
flowchart LR
    subgraph heim["Stellwerk (ein Container im Heimnetz)"]
        S["Scheduler<br/>mehrmals täglich"] --> A["Adapter<br/>Firmen-Karriereseiten"]
        A --> V["Vorfilter"]
        V --> DB[("SQLite")]
        DB <--> API["API /api/v1"]
        API --> D["Dashboard<br/>Port 8080, ohne Token"]
        API --> DO["Dossier-Skript<br/>Python, LibreOffice"]
        API --> TP["API-Port mit Token<br/>optional"]
    end
    W(["Webseiten der Firmen"]) --> A
    TP --> M["stellwerk-mcp<br/>eigenes Repo"]
    M --> C["Claude"]
```

- Der Scheduler startet die Suche zu festen Uhrzeiten, dazu gibt es im Dashboard den Knopf «Jetzt suchen». Jede Quelle hat einen eigenen Adapter. Fällt eine aus, laufen die anderen weiter.
- Der Vorfilter sortiert nur klar Unpassendes aus und nennt den Grund. Er benutzt kein Sprachmodell. Er kennt drei Ergebnisse: «ok», «vorbehalt» (nicht ausgeschlossen, aber mit einem Haken, der als Text dabeisteht) und «aus». Die Reihenfolge: Seiten, die keine Stelle sind (Jobseite, Menüpunkt, Initiativbewerbung, Kurs, Fachartikel, Produktseite, Übersicht einer Abteilung; Grund «Keine ausgeschriebene Stelle»), abgelaufen, K.-o.-Wort im Titel und Region führen zu «aus». Fehlt der Ort, liest er ihn aus dem Titel («Mexico City (MX)») und sortiert klares Ausland aus. Danach das Thema: ein Stichwort aus dem Suchprofil in Titel oder Inserat passt. Fehlt es, der Titel nennt aber klar IT (Liste `it_titel` in `config.yaml`, mit Vorgabe), ist die Stelle «vorbehalt» mit dem Grund «IT, aber kein Stichwort»; sonst «aus». Projektleitung gilt nur mit IT im Titel oder bei einer Firma, deren Name einen IT-Begriff enthält, als IT; Lehrpersonen und Dozierende nie. Zuletzt das Pensum: liegt es unter deinem Minimum und das Thema passt (oder ist IT), ist die Stelle «vorbehalt» mit dem Grund «Pensum 60 %, du suchst ab 80 %», nicht «aus». Den Match in Prozent trägt Claude über den MCP-Server ein; ohne Match steht «noch nicht bewertet». Das lokale Modell bewertet Stellen mit passendem Titel zuerst, danach «ok» vor «Vorbehalt»; «aus» nie. Fehlt der Inserat-Text (zum Beispiel bei Stellen aus Job-Mails), muss der Titel ein Stichwort oder einen IT-Begriff nennen, sonst ist die Stelle «aus» mit dem Grund «Titel passt nicht zum Suchprofil»; ein allgemeines Wort wie «Entwickler» neben einem fachfremden Beruf genügt nicht. Kommt der Text dazu, zählt das ganze Inserat. Der Vorfilter prüft alle Stellen im Status «gefunden» neu, sobald sich Stichwörter, Pensum oder Regionen ändern, ein Inserat-Text nachgetragen wird, das Programm startet und nach jedem Suchdurchgang (nur ein Vergleich im Speicher, keine Netzanfragen). Bereits bearbeitete Stellen und vorhandene Matches bleiben unberührt.

- Der Scheduler startet die Suche zu festen Uhrzeiten, dazu gibt es im Dashboard den Knopf «Jetzt suchen». Jede Quelle hat einen eigenen Adapter. Fällt eine aus, laufen die anderen weiter. Job-Alert-Mails liest Stellwerk selbst aus deinem Postfach (IMAP, nur lesend, ohne Sprachmodell, optional; Einrichtung in `docs/installation.md`), ohne die Links in den Mails abzurufen.
- Der Vorfilter sortiert nur klar Unpassendes aus und nennt den Grund. Er benutzt kein Sprachmodell. Den Match in Prozent trägt Claude über den MCP-Server ein; ohne Match steht «noch nicht bewertet».
- Das Dossier-Skript (`dossier/dossier.py`) macht aus Text und Word-Vorlage Anschreiben und Lebenslauf als Word und PDF.
- Bewerbungen verschickt Stellwerk auf Wunsch selbst per Mail (`STELLWERK_VERSAND`, Standard aus). Raus geht nur, was du im Dashboard geprüft und freigegeben hast, sofort oder zu einem geplanten Zeitpunkt, und höchstens einmal. Hat die Firma ein Online-Formular, füllt es ein eigener Dienst mit Chromium aus und hält vor dem Absenden an (`STELLWERK_BROWSER_URL`, Standard aus, siehe [browser/](browser/README.md)). Siehe [Entscheid 006](docs/entscheide/006-versand-nach-freigabe.md).
- Nachweis der Arbeitsbemühungen fürs RAV auf Wunsch (Schalter in den Einstellungen, Standard aus): Stellwerk zählt die wirklich verschickten Bewerbungen im Monat und zeigt alle Felder zum Kopieren in den Job-Room. Übertragen tut der Mensch. Siehe [Installation](docs/installation.md#nachweis-der-arbeitsbemühungen-optional) und [Entscheid 007](docs/entscheide/007-nachweis-ohne-automatik.md).
- Der MCP-Server ([stellwerk-mcp](https://github.com/Sorry4Nothing/stellwerk-mcp)) ist ein eigenes Repo. Er spricht nur mit der API, nie mit der Datenbank, und kann nichts löschen und nichts versenden. Über ihn holt Claude Stellen, trägt Match und Dossier-Text ein und liest Job-Mails, die Stellwerk selbst nicht liest.

Nie nach aussen gehen: das Dashboard, die Datenbank, die Dossiers sowie Profil und Stammdaten. Stellwerk veröffentlicht keinen Port im Internet. Nach aussen geht höchstens der Port des MCP-Servers, mit eigener Anmeldung.

## Start mit einem Befehl

Ohne Docker, mit den Beispieldateien (erfundene Firmen und Orte). Voraussetzung: Go 1.27 oder neuer, Node 24 für das Dashboard.

```sh
npm --prefix web ci && npm --prefix web run build
mkdir -p data
STELLWERK_CONFIG=config.example.yaml STELLWERK_FIRMEN=firmen.example.yaml go run ./cmd/stellwerk
```

Danach antwortet `http://localhost:8080/health` mit `{"status":"ok"}` und `http://localhost:8080/` zeigt das Dashboard. Die Datenbank entsteht unter `data/stellwerk.db`. Die Firmen aus `firmen.example.yaml` gibt es nicht wirklich; Suchläufe finden dort nichts.

Mit Docker:

```sh
grep -v -E '^STELLWERK_(DB|DATEN|BACKUP|CONFIG|FIRMEN|PROFIL|STAMMDATEN)=' .env.example > .env
mkdir -p data && cp config.example.yaml data/config.yaml && cp firmen.example.yaml data/firmen.yaml
docker compose up -d --build
```

Der Docker-Weg wird in der CI gebaut (`docker build`), aber nicht lokal gestartet. Schritt für Schritt für den Server: [docs/installation.md](docs/installation.md).

## Konfiguration

Geheimnisse und Pfade stehen in Umgebungsvariablen, Vorlage in [.env.example](.env.example). Die Datei `.env` kommt nie ins Git.

| Variable | Bedeutung | Standard |
|---|---|---|
| `STELLWERK_ADDR` | Dashboard-Port: Oberfläche und API ohne Token | `:8080` |
| `STELLWERK_API_ADRESSE` | API-Port mit Token für den MCP-Server, leer = aus | leer |
| `STELLWERK_TOKEN` | Token des API-Ports, mindestens 16 Zeichen, nur nötig mit `STELLWERK_API_ADRESSE` | leer |
| `STELLWERK_DB` | Pfad der SQLite-Datei | `data/stellwerk.db` |
| `STELLWERK_DATEN` | Ordner für erzeugte Dossiers (Word, PDF) und die eigenen Angaben | `data/dossiers` |
| `STELLWERK_BACKUP` | Ordner für die täglichen Sicherungen, die letzten 14 bleiben | `data/backup` |
| `STELLWERK_ABLAGE` | Eingebundener Ordner (z. B. NAS): Kopien der Dossiers und Sicherungen, dazu die Beilagen. Siehe [Installation](docs/installation.md) | leer = aus |
| `STELLWERK_CONFIG` | Pfad zu `config.yaml`, Vorlage: [config.example.yaml](config.example.yaml) | leer |
| `STELLWERK_FIRMEN` | Pfad zur Firmenliste, Vorlage: [firmen.example.yaml](firmen.example.yaml) | leer |
| `STELLWERK_PROFIL` | Suchprofil (Markdown, persönlich): der Vorfilter liest daraus «K.o.», und der MCP-Server bekommt es über die API | leer |
| `STELLWERK_STAMMDATEN` | Stammdaten (Markdown, persönlich), wie das Profil | leer |
| `STELLWERK_VORLAGE` | Word-Vorlage für das Dossier | `vorlage.docx` eine Ebene über `STELLWERK_DATEN` |
| `STELLWERK_VERSAND` | Bewerbungen per Mail: `aus`, `test` (nur an die eigene Adresse) oder `ein`. Siehe [Installation](docs/installation.md#bewerbungen-verschicken-optional) | `aus` |
| `STELLWERK_SMTP_HOST` | Mail-Server zum Verschicken, mit Port | `smtp.gmail.com:465` |
| `STELLWERK_BROWSER_URL` | Browser-Dienst für Online-Formulare und PDF, zum Beispiel `http://browser:8090`; leer = aus. Siehe [Installation](docs/installation.md#online-formulare-optional) | leer |
| `BROWSER_TOKEN` | Gemeinsames Geheimnis mit dem Browser-Dienst, mindestens 16 Zeichen | leer |
| `STELLWERK_TZ` | Zeitzone der Suchzeiten, der Sicherung und des geplanten Versands | `Europe/Zurich` |
| `STELLWERK_PORT` | Nur für `compose.yaml`: Port auf dem Host | `8080` |

`config.yaml` enthält nichts Geheimes: Suchbegriffe und Orte (`suche`), die Suchzeiten (`lauf.zeiten`, Standard 06:00, 10:00, 14:00 und 18:00) und die Regeln des Vorfilters (`vorfilter`). Die Regeln des Vorfilters gelten in dieser Reihenfolge, die erste Quelle mit einer Angabe gewinnt: Einstellungen im Dashboard, dann das Suchprofil, dann `config.yaml`. Aus dem Profil liest er nur Eindeutiges (Wörter im Abschnitt «K.o.», «Pensum unter N %»; sonst nichts, Stichwörter kommen nie aus dem Profil); die Datei wird bei Änderung neu gelesen, ohne Neustart. Die Firmenliste ist eine YAML-Datei mit Name, Ort und Karriereseite je Firma. Beide Dateien werden beim Start gelesen.

**Firmen im Umkreis.** Stellwerk sucht selbst nach Arbeitgebern: Sobald Heimadresse und Umkreis in den Einstellungen stehen, holt es vor dem Suchlauf die Firmen mit Webseite aus OpenStreetMap (Overpass; Büros, Handwerk, Industrie, Gesundheit, Schulen, Gemeinden). Es schickt dafür nur den auf einen Kilometer gerundeten Mittelpunkt und den Umkreis aus den Einstellungen. Danach prüft es die Firmen laufend, Firma für Firma, unabhängig von den Suchzeiten; Firmen aus der IT kommen zuerst. Es liest die Startseite, folgt einem Link auf Karriere, Jobs oder Stellen (auch auf bekannte Bewerbungsportale wie Personio, join.com, Umantis oder Refline) und sucht dort Stellen als JSON-LD `JobPosting`, in der HTML-Seite oder in einem PDF. Es liest nur, was klar als Stelle erkennbar ist, und rät nichts. Nur wenn es Stellen findet, wird die Firma als Quelle angelegt; die Stellen laufen durch den Vorfilter wie alle anderen. Dabei gelten dieselben Regeln wie überall (`robots.txt`, eine Anfrage pro 5 Sekunden und Host, Stopp bei 403, 429 oder Captcha). Firmen ohne Treffer prüft es nach 14 Tagen erneut, solche mit Verbot oder Sperre nach 30 Tagen, die Firmenliste ebenso. Der Fortschritt steht im Dashboard unter «Quellen». Dort stehen auch die Job-Mails (Zustand, letzter Lauf, Fehlerart, nie Adressen oder Inhalte) und der Stand der Bewertung (eingerichtet, läuft, wartende Stellen, letzter Lauf); unter «Stellen» zeigt eine Zeile, wie viele Stellen der Vorfilter aussortiert hat und warum (`GET /api/v1/jobs/vorfilter`). Gleiche Stellen aus mehreren Quellen fasst Stellwerk zu einer zusammen, auch wenn bei gleicher Firma und gleichem Ort der Titel der einen Stelle der Anfang des Titels der anderen ist («Junior Software Engineer» und «Junior Software Engineer 80-100% - Schwerpunkt …»), sofern Stufe und Pensum nicht widersprechen (laufend bei neuen Funden; bei bestehenden Stellen nur auf Befehl, siehe «Doppelte Stellen prüfen» in der [Installation](docs/installation.md)). Google Maps liest Stellwerk nicht aus, das verbieten dessen Nutzungsbedingungen.

**Firmen ohne passende Stellen seltener lesen.** Lieferte eine Firma als Quelle bei mindestens 3 Läufen ohne Fehler über mindestens 14 Tage nur Stellen, die der Vorfilter aussortiert hat (keine mit «ok» oder «vorbehalt», keine von dir bearbeitete, abgelaufene zählen nicht; eine Firma ganz ohne Stellen gehört dazu), liest der allgemeine Durchgang sie nur noch alle 7 Tage; der Lauf entfällt dann ganz, ohne Anfrage. Ganz abgeschaltet wird sie nie: nach 7 Tagen kommt sie wieder dran, und sobald sie eine passende oder bearbeitete Stelle hat, gilt wieder der normale Takt. Portale, Job-Mails und Adzuna sind nicht betroffen, ebenso wenig Quellen im Zustand «Fehler» oder «Angehalten». «Jetzt suchen» für eine einzelne Quelle liest sie immer. Das Dashboard zeigt unter «Quellen» «Wöchentlich: keine passenden Stellen» und das Datum des nächsten Laufs (`takt` und `naechster_lauf` in `GET /api/v1/sources`).

**Fehlender Inserat-Text.** Stellen aus Job-Mails haben meist nur Titel, Firma, Ort und Link, keinen Text; ohne Text kann das lokale Modell sie nicht bewerten. Nach jedem Suchdurchgang über alle Quellen sucht Stellwerk den Text bei der Karriereseite der Firma, aber nur, wenn es diese Seite schon kennt: bei Firmen aus der Firmenliste mit gefundener Karriereseite und bei Firmen-Quellen (gleiche Firma nach Abgleich ohne Rechtsform wie «AG» oder «GmbH»). Es liest die Seite mit denselben Lesern und denselben Regeln wie überall (nur über den Client mit `robots.txt`, eine Anfrage pro 5 Sekunden und Host, Stopp bei 403, 429 oder Captcha; eine angehaltene Quelle bleibt unberührt) und übernimmt den Text nur, wenn dort genau eine Stelle mit gleicher Firma, ähnlichem Titel (wie beim Zusammenfassen gleicher Stellen) und passendem Ort steht. Im Zweifel bleibt die Stelle, wie sie ist. Die Adresse der Firmenseite kommt als weiterer Fundort dazu. Firmen ausserhalb der Liste werden nicht gesucht: keine Websuche, keine geratenen Adressen. Pro Stelle gibt es höchstens einen solchen Versuch pro Woche, pro Durchgang höchstens 20 Stellen, passende Titel zuerst; Aussortiertes nur, wenn der Titel der einzige Grund war. Kennt Stellwerk die Seite der Stelle schon, weil eine Firmen-Quelle sie nennt, liest es zuerst genau diese Seite: ein Abruf, höchstens einmal pro Tag, höchstens 60 Seiten je Durchgang, Aussortiertes zuletzt. Der Titel auf der Seite muss zur Stelle passen. Links aus Mails und gesperrte Portale ruft es nie ab. Beim Lesen einer Firmen-Quelle gehen die höchstens 30 Detailseiten je Lauf zuerst an Stellen ohne Text; schon gespeicherte liest Stellwerk nur mit den übrigen Abrufen nochmals. Der Vorfilter prüft die Stelle am Ende desselben Durchgangs neu, danach kommt die Bewertung an die Reihe.

**Herkunft des Inserat-Textes.** Zu jedem Text merkt sich Stellwerk, woher er stammt (Feld `text_rang`): Rang 3 ist der Originaltext der Firmenseite (vom Crawler gelesen, auch beim Nachtragen aus der Karriereseite), Rang 2 Text aus einem Portal, einer Job-Mail oder Adzuna, Rang 1 eine Zusammenfassung oder ein von aussen eingetragener Text (API, MCP, Import, von Hand; den Rang kann der Client nicht vorgeben). Ein Text mit höherem Rang ersetzt einen mit tieferem, nie umgekehrt. Bei gleichem Rang gilt der neuere. Ein leerer Text ersetzt nie einen vorhandenen, ebenso wenig ein klar unvollständiger: einer, der nach dem Abschneiden von Leerraum auf «…» oder «...» endet, oder bei gleichem Rang weniger als 40 % so lang ist wie der vorhandene. Hat die Stelle noch keinen Text, nimmt sie jeden nicht leeren und merkt sich dessen Rang. Das gilt beim Speichern gefundener Stellen und beim Ändern über `PATCH /jobs/{id}`. Bestehende Stellen bekommen beim Aktualisieren einmalig einen Rang aus ihren Fundorten: gehören alle zu Quellen der Art «firma», gilt 3; alle zu Portal, Mail oder Adzuna, gilt 2; gemischt, ohne Fundort oder mit gelöschter Quelle gilt der tiefste Rang 1. Das geschieht vor dem Zusammenfassen doppelter Stellen. Beim Zusammenfassen bleiben Text und Bewertung (Match, «passt», «fehlt», Modell, Datum, Fingerabdruck) als Ganzes die der Stelle mit dem höheren Text-Rang, auch wenn deren Match tiefer ist; hat sie noch keinen Match, bleibt der alte vorläufig und die Stelle wird neu bewertet. Ausnahme: Ist nur eine der beiden Bewertungen von aussen gesetzt, gilt diese. Der «Match bei Bewerbung» ändert sich nie.

**Job-Mails lesen.** Aus einer Job-Alert-Mail liest Stellwerk pro Stelle Titel, Firma, Ort und Link, wenn die Mail den bekannten Aufbau hat (Titel-Link, darunter ein Absatz «Firma, Ort»; sonst der Textteil mit «- Titel, Firma, Ort»). Das Pensum kommt aus dem Titel («80%-100%», «(80–100 %)», «- 100%»). Das Steuerzeichen U+0096 (falsch dekodierter Windows-Gedankenstrich) gilt als «–», auch bei bestehenden Stellen. Was nicht eindeutig ist, bleibt leer. Persönliche und pro Mail wechselnde Parameter der Links (`hash`, `profile-id`, `uid`, `mid`, `reference-date`, `utm_*`, bei jobs.ch auch `pid`) entfernt Stellwerk vor dem Speichern, bei jeder Quelle; so entstehen keine Dubletten, und keine Kennung landet in der Datenbank. Zwei Adressen von jobs.ch mit derselben Inserat-Nummer (`/detail/<Nummer>`) sind dieselbe Stelle, auch wenn Titel oder Ort abweichen; Stellwerk vergleicht dafür nur die gespeicherten Adressen und ruft jobs.ch nie ab. Beim Firmennamen spielt das Trennzeichen keine Rolle, und ein Kürzel am Ende trennt nicht, wenn der Name davor mehrere Teile hat: «Stadt X – Amt Y» und «Stadt X, Amt Y (ABC)» sind gleich. Getrennt bleiben «Stadt X – Amt Y» und «Stadt X – Amt Z», verschiedene Kürzel sowie «Stadt X» und «Stadt X (ABC)». Ein Standort nach der Rechtsform («Muster AG (Bern)») trennt nur dann nicht, wenn beide Stellen denselben Ort haben. Alle Regeln: [docs/installation.md](docs/installation.md), «Doppelte Stellen prüfen». «Zurich», «Zürich», «Zuerich» und «Stadt Zürich» gelten als derselbe Ort. Eine Stelle, die schon von Hand oder über den MCP eingetragen ist, wird kein zweiter Eintrag, sondern ein weiterer Fundort.

**Neu bewerten.** Stellwerk merkt sich zu jedem Match des lokalen Modells einen Fingerabdruck aus Suchprofil, Fähigkeiten (nur die Kenntnisse deines Profils), Prompt, Inserat-Text und Ergebnis der Pensum-Prüfung. Ändert sich einer davon, bewertet das lokale Modell die Stelle beim nächsten Durchlauf neu (nur im Status «gefunden» oder «dossier_bereit», höchstens 20 pro Durchlauf, neue Stellen zuerst, «ok» vor «vorbehalt»). Der alte Match bleibt, bis die neue Bewertung gültig vorliegt; der Verlauf der Stelle zeigt «Match 65 → 78» mit dem Grund. Ältere Bewertungen des Modells ohne Fingerabdruck fasst Stellwerk nur an, wenn du `STELLWERK_LLM_ALTE_NEU=ja` setzt. Bewertungen von aussen (API, MCP, Import) überschreibt das Modell nie, auch nicht bei besserem Text oder beim Zusammenfassen doppelter Stellen, ausser du befiehlst es mit `STELLWERK_LLM_ALTE_NEU=alle`. Einzelheiten: [docs/installation.md](docs/installation.md), «Lokales Modell».

**Pensum und Abschluss.** Ob das Pensum passt, prüft der Code, nicht das Modell: es passt, sobald das obere Ende der Spanne dein Mindestpensum erreicht («60–100 %» passt bei mindestens 100 %). Das Modell bekommt das Ergebnis fertig; nennt es das Pensum trotzdem als Mangel, wird die Antwort verworfen. Ist das Pensum unbekannt, gibt es keinen Abzug und keine Behauptung dazu. Stellen mit verworfener Antwort kommen später wieder dran, hinter allen anderen. Verlangt ein Inserat einen Abschluss «oder gleichwertige Erfahrung», zählt der fehlende Abschluss nicht als fehlende Muss-Anforderung.

**Stellenliste.** Suchen, Filtern und Sortieren macht der Server über alle Stellen, die Liste lädt beim Scrollen nach. «Bewertet» zeigt den höchsten Match zuerst, «Noch nicht bewertet» nennt den Grund: «wartet auf Bewertung» oder «Inserat-Text fehlt».

**Initiativ möglich.** Jobseiten ohne ausgeschriebene Stelle legt Stellwerk nicht als Stelle an; die Firma prüft es weiter. Lädt die Karriereseite zu Initiativbewerbungen ein und ist es eine IT-Firma oder nennt sie Entwickler-Bereiche, steht sie im Reiter «Initiativ möglich» (`GET /api/v1/initiativ`) mit Ort, Link und Kontakt. Diese Einträge sind keine Stellen: kein Match, nicht mitgezählt.

**Anschreiben.** Mit deinen Angaben (`lebenslauf.json`, `brief.json`, `foto.png`) erzeugt Stellwerk Anschreiben und Lebenslauf als PDF aus einer eigenen Vorlage. Das Gerüst des Briefs ist dein fester Text, das lokale Modell schreibt nur Einstieg und Firmensatz und wählt ein Beispiel. Zu jeder Aussage über die Firma braucht es die Textstelle im Inserat, der Server prüft sie wörtlich. Du oder Sie richtet sich nach dem Inserat, im Zweifel Sie, in der Bewerbungsmail genauso. Unter «Zur Freigabe» siehst du das PDF, änderst Texte und gibst frei; ohne Freigabe geht nichts raus. Verlangt das Inserat Zeugnisse oder Diplome, zeigt die Ansicht die Textstelle und schlägt Beilagen vor, dazu kommt nur, was du ankreuzt. Der MCP-Server kann Einstieg und Firmensatz vorschlagen (`PUT /api/v1/jobs/{id}/anschreiben/teile`), freigeben kann er nicht. Einrichten: [Installation](docs/installation.md#anschreiben-und-lebenslauf-optional).

**Vorbehalt im Dashboard.** Stellen, bei denen der Vorfilter nicht sicher ist («IT, aber kein Stichwort», «Pensum zu tief»), bleiben in der Liste und auf der Karte und tragen ein Warnzeichen mit dem Grund als Text, in der Detailansicht ebenso. Sie stehen bei gleichem Match hinter den Stellen ohne Vorbehalt. Unter «Weitere Filter» zeigt «Vorbehalt» sie (Standard), nur sie oder gar nicht; die Vorfilter-Zeile zählt sie mit ihren Gründen. Nur «aussortiert» ist standardmässig verborgen.

**Karte und Datenschutz.** Das Dashboard zeigt die Karte mit den Vektordaten von swisstopo (MapLibre, eigener dunkler Stil, «© swisstopo», kostenlose Geodaten mit Quellenangabe). Der Browser holt Kacheln und Schriften direkt von `vectortiles.geo.admin.ch`; swisstopo sieht dadurch den ungefähren Kartenausschnitt und deine Internetadresse, nie deine Heimadresse: Zuhause, Umkreis und Treffer zeichnet der Browser selbst darüber. Die Karte lässt sich ziehen und zoomen (Maus, Mausrad, Trackpad, zwei Finger, Knöpfe, Tastatur); swisstopo sieht deshalb auch die Ausschnitte, die du selbst ansteuerst, nicht nur den Ausschnitt um dein Zuhause. Die Sicherheitsrichtlinie (CSP) erlaubt dafür genau diesen einen Host und Worker nur vom eigenen Server. Ohne Verbindung zu swisstopo oder ohne WebGL bleibt ein Raster mit kurzem Hinweis, alles andere funktioniert weiter. Die Adresse für Zuhause und die Orte der Stellen löst der Server über OpenStreetMap Nominatim auf (siehe oben), nicht der Browser.

## Ordner

| Ordner | Inhalt |
|---|---|
| `cmd/stellwerk/` | Einstieg: Server, `import`, `healthcheck` |
| `internal/api/` | Routen unter `/api/v1`, Vertrag in `openapi.yaml` |
| `internal/crawler/` | Adapter-Schnittstelle, höflicher HTTP-Client, `robots.txt`; Adapter für Firmenseiten unter `firmen/` |
| `internal/runner/` | Scheduler und Suchläufe |
| `internal/jobseite/` | Unterscheidet Stellen von Jobseiten, Menüpunkten und Initiativbewerbungen |
| `internal/vorfilter/` | Grobe Regeln, die Unpassendes aussortieren |
| `internal/store/`, `internal/db/` | SQLite: Stellen, Quellen, Läufe, Verlauf, Dossiers |
| `internal/dossier/`, `dossier/` | Versionen und Dateien der Dossiers, Python-Skript für die Word-Vorlage |
| `internal/angaben/`, `internal/anschreiben/`, `internal/entwurf/` | Eigene Angaben, Text und Prüfung des Anschreibens, Ablauf bis zur Freigabe |
| `internal/vorlage/` | Eigene Vorlage für Anschreiben und Lebenslauf |
| `internal/backup/` | Tägliche Sicherung der Datenbank |
| `internal/importer/` | Einlesen einer Stellenliste (Markdown-Tabelle) |
| `internal/web/`, `web/` | Dashboard (React, TypeScript, Vite), eingebettet per `go:embed` |
| `docs/` | Installation und Entscheide |

## Entwicklung

Go 1.27 oder neuer. Das Dashboard braucht Node 24, das Dossier Python 3 mit den Paketen aus `dossier/requirements.txt` (für PDF zusätzlich LibreOffice und die Schrift Carlito).

```sh
go test ./...
gofmt -l .
go vet ./...
mkdir -p data
go run ./cmd/stellwerk
```

Danach antwortet `http://localhost:8080/health`. Einstellungen stehen in `.env.example` und `config.example.yaml`. Den Ordner `data/` legt das Programm nicht selbst an. Das Dashboard muss vorher gebaut werden, siehe unten.

Stellenliste einlesen (Markdown-Tabelle, persönlich, nicht im Repo): `go run ./cmd/stellwerk import pfad/zur/liste.md`. Ein zweiter Lauf erzeugt keine Doppelten. Die optionale Spalte «Beworben am» (TT.MM.JJJJ) setzt das Bewerbungsdatum; fehlt sie, gilt bei «beworben» der Importzeitpunkt.

Dossier-Tests: `pip install -r dossier/requirements.txt pytest && pytest dossier`.

### Zwei Ports

- **Dashboard-Port** (`STELLWERK_ADDR`, Standard `:8080`): Oberfläche und `/api/v1` **ohne Token**. Es gibt keine Anmeldung in der App. Der Port gehört nur ins Heimnetz oder ins Tailscale, nie ins Internet.
- **API-Port** (`STELLWERK_API_ADRESSE`, leer = aus): dieselbe API **mit** `Authorization: Bearer <Token>`, für den MCP-Server. Das Token (`STELLWERK_TOKEN`, mindestens 16 Zeichen) ist nur nötig, wenn dieser Port gesetzt ist. Nicht nach aussen veröffentlichen.

```sh
STELLWERK_API_ADRESSE=127.0.0.1:8081 STELLWERK_TOKEN=$(openssl rand -hex 32) go run ./cmd/stellwerk
```

### Dashboard entwickeln

Die Oberfläche liegt in `web/` (Vite, React, TypeScript). Sie ist nur für den Computer gedacht (ab 1024 px Breite) und hat keine Anmeldung. Der Build landet in `internal/web/dist` und wird per `go:embed` ins Programm eingebettet.

Mit eingebettetem Dashboard starten (Voraussetzung: Node 24):

```sh
npm --prefix web ci && npm --prefix web run build && go run ./cmd/stellwerk
```

Zum Entwickeln mit Neuladen: den Go-Server auf Port 8080 laufen lassen und in einem zweiten Terminal `npm --prefix web run dev` starten. Der Entwicklungsserver leitet `/api` an `localhost:8080` weiter. Prüfen: `npm --prefix web run lint`, `typecheck`, `test`.

### Betrieb mit Docker

```sh
grep -v -E '^STELLWERK_(DB|DATEN|BACKUP|CONFIG|FIRMEN|PROFIL|STAMMDATEN)=' .env.example > .env
mkdir -p data && cp config.example.yaml data/config.yaml && cp firmen.example.yaml data/firmen.yaml
docker compose up -d --build
```

Das `grep` lässt die Pfad-Zeilen aus `.env`: Pfade im Container setzen das Image und `compose.yaml`. Weitere Werte (Port, Token) stehen in [docs/installation.md](docs/installation.md). Das Image enthält das Dashboard, das Go-Programm, Python und LibreOffice. Die Datenbank liegt auf dem Volume `./data`, täglich um 03:30 entsteht dort unter `backup/` eine Sicherung (die letzten 14 bleiben). `/health` prüft die Datenbank und eignet sich für Uptime Kuma.

## Regeln für den Crawler

Der Crawler liest nur öffentliche Seiten und verhält sich dabei höflich. Das steckt im gemeinsamen HTTP-Client (`internal/crawler/client.go`), jeder Adapter benutzt ihn.

- Die `robots.txt` des Hosts wird gelesen (24 Stunden zwischengespeichert) und eingehalten. Ist sie nicht erreichbar oder antwortet sie mit einem Serverfehler, wird nichts geladen.
- Höchstens eine Anfrage alle 5 Sekunden und Host.
- Ehrlicher User-Agent: `Stellwerk/1.0 (+https://github.com/Sorry4Nothing/stellwerk)`.
- Bei HTTP 403, HTTP 429 oder einer Captcha-Seite hält die Quelle an. Sie bleibt still, bis sie im Dashboard fortgesetzt wird, der Grund steht dort.
- Sperren werden nie umgangen. Weiterleitungen auf einen anderen Host werden nicht verfolgt, Adressen im eigenen Netz nicht abgerufen.
- Portale, deren Nutzungsbedingungen Crawler verbieten, werden nicht gelesen: [Entscheid 004](docs/entscheide/004-kein-portal-crawling.md).

## Sicherheit

- Das Dashboard hat keinen Login, weil es nur im Heimnetz oder über Tailscale erreichbar sein soll. Das Netz ist die Zugangskontrolle: [Entscheid 005](docs/entscheide/005-kein-login-zwei-ports.md).
- Für den MCP-Server gibt es einen zweiten Port, der nur mit Token antwortet. Er startet nur, wenn `STELLWERK_API_ADRESSE` gesetzt und das Token mindestens 16 Zeichen lang ist.
- Geheimnisse stehen nur in `.env` auf dem Server. Im Repo liegt `.env.example` ohne Werte. Persönliche Dateien (Profil, Stammdaten, Vorlage, Firmenliste, Dossiers, Datenbank) gehören nie ins Git; die CI prüft jeden Push mit einem Secret-Scan.
- Der Container läuft ohne Root-Rechte, mit schreibgeschütztem Dateisystem und ohne Linux-Capabilities.

## Entscheide

Kurze Notizen, warum es so gebaut ist:

- [001 Warum Go](docs/entscheide/001-warum-go.md)
- [002 SQLite](docs/entscheide/002-sqlite.md)
- [003 Getrennter MCP-Server](docs/entscheide/003-getrennter-mcp.md)
- [004 Kein Crawling von Jobportalen](docs/entscheide/004-kein-portal-crawling.md)
- [005 Kein Login, zwei Ports](docs/entscheide/005-kein-login-zwei-ports.md)
- [006 Versand nur nach Freigabe](docs/entscheide/006-versand-nach-freigabe.md)
- [007 Nachweis der Arbeitsbemühungen ohne Automatik](docs/entscheide/007-nachweis-ohne-automatik.md)

## Lizenz

MIT, siehe [LICENSE](LICENSE).
