# Ein Image: Go-Programm, eingebettetes Dashboard, Python und LibreOffice für das Dossier.

# 1. Dashboard bauen. Vite schreibt nach internal/web/dist.
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Go-Programm bauen, ohne CGO (SQLite-Treiber ist reines Go).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/stellwerk ./cmd/stellwerk

# 3. Laufzeit. Carlito ersetzt Calibri im PDF.
FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates python3 python3-docx python3-pypdf python3-pil libreoffice-writer fonts-crosextra-carlito \
 && rm -rf /var/lib/apt/lists/*
RUN useradd --system --uid 10001 --home-dir /nonexistent --shell /usr/sbin/nologin stellwerk \
 && mkdir /data && chown stellwerk /data
WORKDIR /app
COPY --from=build /out/stellwerk /app/stellwerk
COPY dossier/dossier.py dossier/textauszug.py dossier/zusammen.py /app/dossier/

ENV STELLWERK_ADDR=:8080 \
    STELLWERK_DB=/data/stellwerk.db \
    STELLWERK_DATEN=/data/dossiers \
    STELLWERK_BACKUP=/data/backup \
    STELLWERK_VORLAGE=/data/vorlage.docx \
    HOME=/tmp
USER stellwerk
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/app/stellwerk", "healthcheck"]
ENTRYPOINT ["/app/stellwerk"]
