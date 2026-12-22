# Stellwerk

Sammelt passende IT-Stellen aus Jobportalen und von Firmenseiten der Region, bewertet sie und führt Bewerbungen vom Fund bis zur Antwort.

Status: im Aufbau.

## Entwicklung

Voraussetzung: Go 1.27 oder neuer.

```
go test ./...
go run ./cmd/stellwerk
```

Danach antwortet `http://localhost:8080/health`. Einstellungen stehen in `.env.example` und `config.example.yaml`.

### Zwei Ports

- **Dashboard-Port** (`STELLWERK_ADDR`, Standard `:8080`): Oberfläche und `/api/v1` **ohne Token**. Es gibt keine Anmeldung in der App. Der Port gehört nur ins Heimnetz oder ins Tailscale, nie ins Internet.
- **API-Port** (`STELLWERK_API_ADRESSE`, leer = aus): dieselbe API **mit** `Authorization: Bearer <Token>`, für den MCP-Server. Das Token (`STELLWERK_TOKEN`, mindestens 16 Zeichen) ist nur nötig, wenn dieser Port gesetzt ist. Nicht nach aussen veröffentlichen.

```
STELLWERK_API_ADRESSE=127.0.0.1:8081 STELLWERK_TOKEN=$(openssl rand -hex 32) go run ./cmd/stellwerk
```

## Dashboard entwickeln

Die Oberfläche liegt in `web/` (Vite, React, TypeScript). Sie ist nur für den Computer gedacht (ab 1024 px Breite) und hat keine Anmeldung. Der Build landet in `internal/web/dist` und wird per `go:embed` ins Programm eingebettet.

Mit eingebettetem Dashboard starten (Voraussetzung: Node 24):

```
npm --prefix web ci && npm --prefix web run build && go run ./cmd/stellwerk
```

Zum Entwickeln mit Neuladen: den Go-Server auf Port 8080 laufen lassen und in einem zweiten Terminal `npm --prefix web run dev` starten. Der Entwicklungsserver leitet `/api` an `localhost:8080` weiter. Prüfen: `npm --prefix web run lint`, `typecheck`, `test`.

Stellenliste einlesen (Markdown-Tabelle, persönlich, nicht im Repo): `go run ./cmd/stellwerk import pfad/zur/liste.md`. Ein zweiter Lauf erzeugt keine Doppelten.

## Betrieb mit Docker

```
cp .env.example .env     # Werte eintragen, vor allem STELLWERK_TOKEN
mkdir -p data && cp config.example.yaml data/config.yaml
docker compose up -d --build
```

Das Image enthält das Dashboard, das Go-Programm, Python und LibreOffice. Die Datenbank liegt auf dem Volume `./data`, täglich um 03:30 entsteht dort unter `backup/` eine Sicherung (die letzten 14 bleiben). `/health` prüft die Datenbank und eignet sich für Uptime Kuma.
