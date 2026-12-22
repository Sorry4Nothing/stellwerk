# 005: Kein Login, zwei Ports

Status: entschieden, Dezember 2026.

## Kontext

Das Dashboard hat einen Benutzer und läuft zu Hause. Der MCP-Server muss dieselben Daten über die API lesen und schreiben, und er wird von aussen angesprochen. Beides soll nicht dieselbe Tür benutzen.

## Entscheid

- **Dashboard-Port** (`STELLWERK_ADDR`, Standard `:8080`): Oberfläche und API ohne Anmeldung. Der Port ist nur im Heimnetz und über Tailscale erreichbar und wird nie ins Internet veröffentlicht.
- **API-Port** (`STELLWERK_API_ADRESSE`, Standard leer = aus): dieselbe API, aber nur mit `Authorization: Bearer <Token>`. Er ist nur für den MCP-Server gedacht. Das Token (`STELLWERK_TOKEN`) hat mindestens 16 Zeichen; sonst startet das Programm nicht. Beide Ports müssen verschieden sein.

## Gründe

- Eine Anmeldung in der App würde Passwörter, Sitzungen und Wiederherstellung verlangen, für einen einzigen Benutzer im eigenen Netz.
- Das Netz ist die Zugangskontrolle. Wer das Heimnetz oder Tailscale erreicht, darf das Dashboard benutzen.
- Ein eigener Port mit Token trennt den Zugriff von aussen vom Dashboard. Der MCP-Server braucht keinen Zugang zum Dashboard-Port.

## Folgen

- Wer den Dashboard-Port erreicht, kann alles in der App tun. Der Port darf nie veröffentlicht werden, auch nicht «nur kurz».
- Der API-Port gehört in `compose.yaml` nicht unter `ports`, sondern ins Docker-Netz, in dem der MCP-Server läuft.
- Das Token steht nur in `.env` auf dem Server und in der Konfiguration des MCP-Servers.

Related: [003 Getrennter MCP-Server](003-getrennter-mcp.md), [README, Sicherheit](../../README.md#sicherheit)
