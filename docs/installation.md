# Installation auf dem Homelab

Stellwerk läuft als ein Docker-Container. Alle Befehle unten sind für `bash` auf dem Server. Platzhalter in spitzen Klammern ersetzt du durch deine Werte: `<ordner>` (Installationsordner), `<server>` (Name oder Adresse des Servers im Heimnetz), `<port>` (Port auf dem Server).

Stand der Prüfung: Das Image wird in der CI gebaut. Die Befehle sind gegen `compose.yaml`, `Dockerfile` und den Code geprüft, aber nicht auf einem Server ausgeführt worden.

Voraussetzungen: Docker mit dem Compose-Plugin, `git`, `curl`, `openssl`.

## 1. Code holen

```bash
sudo mkdir -p <ordner> && sudo chown "$USER" <ordner>
git clone https://github.com/Sorry4Nothing/stellwerk.git <ordner>
cd <ordner>
```

Der Standard-Branch ist `develop`. Für den Betrieb gilt `main`, sobald dort ein Stand liegt: `git switch main`.

## 2. Port prüfen

Der Dashboard-Port ist standardmässig 8080. Ist er belegt, wähle in Schritt 3 einen anderen.

```bash
ss -ltn | grep -E ':<port>\b' || echo "Port frei"
```

## 3. Einstellungen und Ordner

```bash
cp .env.example .env
chmod 600 .env
sed -i "s/^STELLWERK_PORT=.*/STELLWERK_PORT=<port>/" .env
mkdir -p data daten
sudo chown 10001 data
cp config.example.yaml data/config.yaml
cp firmen.example.yaml data/firmen.yaml
```

- Die Pfade (Datenbank, Dossiers, Sicherung, `config.yaml`, Firmenliste, Profil) setzen das Image und `compose.yaml`. Trage sie in `.env` nicht ein, `go run` ohne Container ausgenommen.
- `data/` gehört dem Benutzer 10001, unter dem der Container läuft. Dort liegen die Datenbank, die Dossiers und die Sicherungen.
- `daten/` wird nur lesend eingebunden. Hier liegen die persönlichen Dateien `_Profil.md` und `_Stammdaten.md`. Sie müssen für alle lesbar sein (`chmod a+r`). Fehlen sie, antworten die API-Routen `/api/v1/profile` und `/api/v1/stammdaten` mit «Nicht eingerichtet».
- Die Word-Vorlage für das Dossier gehört nach `data/vorlage.docx`.
- `data/config.yaml` (Suchbegriffe, Orte, Suchzeiten, Vorfilter) und `data/firmen.yaml` (Firmen mit Karriereseiten) beginnen als Beispiele mit erfundenen Werten. Passe sie mit einem Editor an. Beide werden beim Start gelesen: nach jeder Änderung `docker compose restart`.
- Persönliche Dateien gehören nie ins Git. `.env`, `data/` und `daten/` sind dort ausgeschlossen.

### API-Port für den MCP-Server (optional)

Nur nötig, wenn der MCP-Server angebunden wird. Der Port antwortet nur mit Token und wird nicht unter `ports` veröffentlicht: er ist nur im Docker-Netz erreichbar, in dem auch der MCP-Server läuft.

```bash
sed -i "s/^STELLWERK_API_ADRESSE=.*/STELLWERK_API_ADRESSE=:8081/" .env
sed -i "s/^STELLWERK_TOKEN=.*/STELLWERK_TOKEN=$(openssl rand -hex 32)/" .env
```

Das Token (mindestens 16 Zeichen) kopierst du in die Konfiguration des MCP-Servers, siehe dessen README. Ohne gültiges Token startet Stellwerk nicht, sobald `STELLWERK_API_ADRESSE` gesetzt ist.

Soll Claude den MCP-Server aus dem Internet erreichen, richte danach den Zugang ein: Anmeldung mit Pocket ID und Cloudflare Tunnel, siehe [zugang.md](zugang.md).

## 4. Starten

```bash
docker compose up -d --build
docker compose ps
docker compose logs --tail 20 stellwerk
```

Beim Start steht im Log «Server startet» und «nächster geplanter Lauf».

## 5. Healthcheck prüfen

```bash
curl -fsS http://localhost:<port>/health
docker compose exec stellwerk /app/stellwerk healthcheck && echo "gesund"
```

Die erste Antwort ist `{"status":"ok"}`. Bei einem Fehler der Datenbank antwortet `/health` mit HTTP 503. Docker prüft denselben Punkt alle 30 Sekunden; `docker compose ps` zeigt den Zustand (`healthy`).

Das Dashboard liegt unter `http://<server>:<port>/`. Der Port gehört nur ins Heimnetz oder Tailscale, nie ins Internet: das Dashboard hat keine Anmeldung.

## 6. Sicherung

Das Programm sichert die Datenbank selbst: täglich um 03:30 (Zeitzone `STELLWERK_TZ`) entsteht `data/backup/stellwerk-<JJJJMMTT>.db`, die letzten 14 bleiben. Prüfen:

```bash
ls -l data/backup
```

Diese Sicherungen liegen auf demselben Server. Kopiere `data/backup/` regelmässig auf ein anderes Gerät, mit deinem üblichen Werkzeug.

Zurückspielen (Beispiel, die Datei des gewünschten Tages einsetzen):

```bash
docker compose down
cp data/backup/stellwerk-<JJJJMMTT>.db data/stellwerk.db
rm -f data/stellwerk.db-wal data/stellwerk.db-shm
sudo chown 10001 data/stellwerk.db
docker compose up -d
```

## 7. Überwachung mit Uptime Kuma

Neuer Monitor in Uptime Kuma, von Hand eingetragen:

| Feld | Wert |
|---|---|
| Typ | HTTP(s) |
| URL | `http://<server>:<port>/health` |
| Methode | GET |
| Akzeptierte Statuscodes | 200-299 |
| Intervall | 60 Sekunden |
| Wiederholungen | 2 |

Optional als Typ «HTTP(s) - Keyword» mit dem Stichwort `"status":"ok"`. Der Monitor darf nur aus dem Heimnetz abfragen.

## Quellen mit Schlüssel (optional)

Adzuna braucht einen Schlüssel aus der Umgebung. Trage ihn nur in `.env` ein, nie in Git:

| Quelle | Variablen | Ohne Schlüssel |
|---|---|---|
| Adzuna (Schweiz) | `ADZUNA_APP_ID`, `ADZUNA_APP_KEY` | keine Quelle, keine Anfrage |

**Adzuna:** Den Schlüssel gibt es kostenlos bei `developer.adzuna.com`. Stellwerk nutzt die API nur für die eigene Stellensuche (laut Bedingungen «Personal job search» erlaubt) und zeigt die Treffer nicht öffentlich. Wer die Treffer öffentlich oder hinter einer Anmeldung zeigt, braucht eine kommerzielle Lizenz und muss jede Anzeige mit «Adzuna» beschriften, verlinkt auf die Adzuna-Seite. Gespeichert wird nur, was die API liefert (ein Ausschnitt der Beschreibung), als Link dient die Adresse von Adzuna. Die Grenzen deines Kontos stehen bei Adzuna und können sich ändern. Stellwerk bleibt darunter: 3 Sekunden Abstand, höchstens 15 Anfragen pro Lauf (je Suchbegriff und Ort bis zu 3 Seiten). Bei 401, 403 und 429 hält die Quelle an und wird nicht erneut versucht.

Nach dem Eintragen: `docker compose up -d`. Die Quelle erscheint unter «Quellen». Entfernst du den Schlüssel wieder, bleibt die Quelle stehen und zeigt «Kein Schlüssel eingerichtet».

## 8. Weitere Einträge

Heimdall und RackPeek: den Dienst dort von Hand eintragen, mit der Adresse `http://<server>:<port>/`.

## Aktualisieren und anhalten

**Vor dem Update die Datenbank sichern** (Abschnitt 6), denn die Migration löscht doppelte Stellen: Stellen, die sich nur in Umlauten unterscheiden («Zürich» und «Zuerich»), werden zu einer zusammengefasst. Fundorte, Verlauf, Notizen und Dossiers der gelöschten gehen auf die behaltene über.

```bash
git pull
docker compose up -d --build
```

```bash
docker compose down
```

Die Daten in `data/` bleiben dabei erhalten.
