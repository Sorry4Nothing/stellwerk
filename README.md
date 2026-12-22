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
