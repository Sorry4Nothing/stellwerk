# 001: Warum Go

Status: entschieden, Dezember 2026.

## Kontext

Stellwerk läuft als Dienst auf einem kleinen Heimserver: Crawler, Datenbank, API und Dashboard sollen in einem Container Platz haben und lange ohne Pflege laufen. Für den Betreiber ist Go eine neue Sprache; der Code soll deshalb einfach und lesbar bleiben.

## Entscheid

Der Server ist in Go geschrieben, möglichst mit der Standardbibliothek (`net/http`, `log/slog`, `testing`). Das Dashboard bleibt React mit TypeScript und wird ins Go-Programm eingebettet. Python gibt es nur für das Dossier-Skript.

## Gründe

- Eine einzige Programmdatei ohne Laufzeitumgebung, einfach im Container zu betreiben.
- Die Standardbibliothek deckt HTTP-Server, HTTP-Client, Zeitplanung und Tests ab, es braucht wenige Abhängigkeiten.
- Scheduler, Backup und die beiden Server laufen als Goroutinen im selben Programm.
- Go passt zu Crawler und Containern.
- Der SQLite-Treiber `modernc.org/sqlite` ist reines Go, der Build kommt ohne CGO aus.

## Folgen

- Der MCP-Server ist davon getrennt und nicht an Go gebunden, siehe [003](003-getrennter-mcp.md).
- Das Dossier bleibt in Python (`python-docx`, `pypdf`), PDF entsteht mit LibreOffice. Das Image enthält deshalb auch Python und LibreOffice.
- Das Dashboard braucht beim Bauen Node. Zur Laufzeit nicht: das Ergebnis liegt im Go-Programm.

Related: [002 SQLite](002-sqlite.md), [README](../../README.md)
