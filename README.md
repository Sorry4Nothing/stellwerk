# Stellwerk

Sammelt passende IT-Stellen aus Jobportalen und von Firmenseiten der Region, bewertet sie und führt Bewerbungen vom Fund bis zur Antwort.

Status: im Aufbau.

## Entwicklung

Voraussetzung: Go 1.27 oder neuer.

```
go test ./...
STELLWERK_TOKEN=entwicklung go run ./cmd/stellwerk
```

Danach antwortet `http://localhost:8080/health`. Einstellungen stehen in `.env.example` und `config.example.yaml`.

## Dashboard entwickeln

Die Oberfläche liegt in `web/` (Vite, React, TypeScript). Der Build landet in `internal/web/dist` und wird per `go:embed` ins Programm eingebettet.

Mit eingebettetem Dashboard starten (Voraussetzung: Node 24):

```
npm --prefix web ci && npm --prefix web run build && go run ./cmd/stellwerk
```

Zum Entwickeln mit Neuladen: den Go-Server auf Port 8080 laufen lassen und in einem zweiten Terminal `npm --prefix web run dev` starten. Der Entwicklungsserver leitet `/api` an `localhost:8080` weiter. Beim ersten Öffnen fragt die Anmeldeseite nach dem Zugangstoken (`STELLWERK_TOKEN`); es bleibt nur im Browser-Tab. Prüfen: `npm --prefix web run lint`, `typecheck`, `test`.
