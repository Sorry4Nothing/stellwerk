# Zugang von aussen: Anmeldung und Tunnel

Claude muss den MCP-Server aus dem Internet erreichen. Dazu läuft neben Stellwerk ein Aussteller für Anmeldungen (Pocket ID) und ein Cloudflare Tunnel. `compose.zugang.yaml` ergänzt `compose.yaml` um beides und um den MCP-Server (Repo [stellwerk-mcp](https://github.com/Sorry4Nothing/stellwerk-mcp)). Hintergrund zur Anmeldung: dessen `docs/entscheide/002-oauth.md`.

Stand der Prüfung: Die Dateien sind gegen die Dokumentation von Pocket ID, Cloudflare und den MCP-Server geschrieben, aber nicht auf einem Server mit echter Domain ausgeführt. Die Prüfbefehle unten zeigen, ob es wirklich so läuft.

Platzhalter: `id.example.org` (Pocket ID), `mcp.example.org` (MCP-Server). Echte Adressen und Tokens stehen nur in `zugang.env`, nie im Git.

## Was nach aussen geht

| Adresse | Ziel im Docker-Netz | Schutz |
|---|---|---|
| `id.example.org` | `http://pocket-id:1411` | Anmeldung mit Passkey |
| `mcp.example.org` | `http://stellwerk-mcp:8081` | Token (OAuth), ein Konto |

Das Dashboard (Port 8080) und die Stellwerk-API (Port 8081, nur im Docker-Netz, mit Token) bekommen keinen Eintrag im Tunnel. Es gibt keine Portweiterleitung am Router.

## Voraussetzungen

- Eine Domain, deren DNS bei Cloudflare liegt, und ein Cloudflare-Konto mit Zero Trust.
- Stellwerk läuft nach `docs/installation.md`.

## Einrichtung, in dieser Reihenfolge

**1. Werte setzen.** Die Werte für den Zugang stehen in einer eigenen Datei `zugang.env`, nicht in `.env`: Stellwerk liest `.env`, und die Geheimnisse von Pocket ID und dem Tunnel gehören nicht in dessen Container. Die Adressen sind frei wählbar, der Schlüssel ist zufällig.

Lege die Datei `zugang.env` neben `compose.yaml` an (sie ist im Git ausgeschlossen) und trage diese Werte ein:

```bash
# Adresse von Pocket ID, https, ohne Schrägstrich am Ende
OAUTH_ISSUER=https://id.example.org
# Adresse des MCP-Endpunkts mit Pfad, so wie sie in Claude eingegeben wird
MCP_PUBLIC_URL=https://mcp.example.org/mcp
# Benutzer-ID (Claim "sub") des einen erlaubten Kontos, folgt in Schritt 4
OAUTH_ALLOWED_SUB=
# Optional: Scope, den das Token tragen muss
OAUTH_SCOPE=
# Schlüssel von Pocket ID, zufällig: openssl rand -base64 32. Nach dem ersten Start nie ändern.
POCKET_ID_KEY=
# Token des Cloudflare Tunnel, folgt in Schritt 2
TUNNEL_TOKEN=
```

```bash
chmod 600 zugang.env
sed -i "s|^POCKET_ID_KEY=.*|POCKET_ID_KEY=$(openssl rand -base64 32)|" zugang.env
mkdir -p data/pocket-id && sudo chown 1000:1000 data/pocket-id
# einmal pro Sitzung, damit die Befehle unten kurz bleiben
export COMPOSE_FILE=compose.yaml:compose.zugang.yaml COMPOSE_ENV_FILES=.env,zugang.env
```

Das `STELLWERK_TOKEN` aus der Installation muss in `.env` stehen (`docs/installation.md`, API-Port). `OAUTH_ALLOWED_SUB` und `TUNNEL_TOKEN` folgen in Schritt 2 und 4.

**2. Tunnel anlegen.** In Cloudflare unter Zero Trust, Netzwerke, Tunnel einen Tunnel vom Typ `cloudflared` anlegen und den Token kopieren. Der Token ist ein Geheimnis: nur in `zugang.env` als `TUNNEL_TOKEN`. Unter «Öffentliche Hostnamen» zunächst nur diesen Eintrag anlegen:

- `id.example.org` → `HTTP`, `pocket-id:1411`

**3. Pocket ID und Tunnel starten.** Den MCP-Server noch nicht: er startet ohne `OAUTH_ALLOWED_SUB` nicht.

```bash
docker compose up -d stellwerk pocket-id cloudflared
docker compose ps
```

**4. Pocket ID einrichten, sofort nach dem Öffnen.** Wer die Einrichtungsseite von Pocket ID als Erster öffnet, wird Administrator. Öffne `https://id.example.org/setup` darum gleich nach Schritt 3 selbst, lege dein Konto an und registriere den Passkey. Den Passkey kannst du nur über die öffentliche Adresse anlegen, nicht über `localhost`: er gehört zur Domain.

Danach in der Verwaltung von Pocket ID:

1. Dein Benutzerkonto öffnen und die Benutzer-ID kopieren. Sie ist der Wert für `OAUTH_ALLOWED_SUB` in `zugang.env`.
2. Die Funktion «APIs» einschalten und eine API anlegen. Die Resource-URI ist **genau** `MCP_PUBLIC_URL` (also `https://mcp.example.org/mcp`). Sie lässt sich später nicht ändern.
3. Einen Client anlegen: Redirect-URI `https://claude.ai/api/mcp/auth_callback`, Zugriff auf die API «im Auftrag von Personen». Die Client-ID kopieren.

Pocket ID kann keine automatische Registrierung von Clients (DCR). Darum legst du den Client vorab an und trägst seine Client-ID später in Claude ein.

**5. MCP-Server starten.**

```bash
sed -i "s|^OAUTH_ALLOWED_SUB=.*|OAUTH_ALLOWED_SUB=<deine Benutzer-ID>|" zugang.env
docker compose up -d --build stellwerk-mcp
docker compose logs --tail 20 stellwerk-mcp
```

**6. MCP-Adresse im Tunnel freigeben.** In Cloudflare den zweiten öffentlichen Hostnamen anlegen: `mcp.example.org` → `HTTP`, `stellwerk-mcp:8081`.

**7. Von ausserhalb des Heimnetzes prüfen** (zum Beispiel über das Mobilnetz). Erst wenn alle vier Prüfungen stimmen, verbinde Claude.

```bash
# Ohne Token muss 401 kommen, mit Hinweis auf die Metadaten
curl -i -X POST https://mcp.example.org/mcp -H 'Content-Type: application/json' -d '{}'
# Die Metadaten sind offen und nennen den Aussteller
curl -s https://mcp.example.org/.well-known/oauth-protected-resource
# Der Aussteller ist von aussen erreichbar
curl -s https://id.example.org/.well-known/openid-configuration
# Die Stellwerk-API ist von aussen NICHT erreichbar (muss scheitern oder 404 geben)
curl -m 5 -i https://mcp.example.org/api/v1/jobs
```

**8. Claude verbinden.** In Claude: Einstellungen, Connectoren, eigenen Connector hinzufügen, Adresse `https://mcp.example.org/mcp`, unter den erweiterten Einstellungen die Client-ID aus Pocket ID eintragen. Beim Verbinden öffnet sich die Anmeldeseite von Pocket ID, dort bestätigst du mit dem Passkey. Danach holt sich Claude die Tokens selbst.

## Hinweise

- **Cloudflare darf Claude nicht aussperren.** Der Aussteller und der MCP-Server müssen von Anthropics Adressen erreichbar sein. Aktiviere für diese beiden Adressen keine Bot-Abwehr und keine Regeln, die fremde Anfragen blocken.
- **Ausfall von Pocket ID:** Der MCP-Server antwortet dann mit 401. Es gibt keinen offenen Notzugang. Tunnel stehen lassen, Pocket ID neu starten.
- **`POCKET_ID_KEY` nie ändern** und sichern: ohne ihn sind die Daten von Pocket ID nicht lesbar. `data/pocket-id` gehört in die Sicherung.
- **Updates:** `docker compose pull pocket-id cloudflared`, dann `up -d`. Der MCP-Server wird mit `up -d --build stellwerk-mcp` neu gebaut.
- **Ohne eigene Domain:** Tailscale Funnel statt Cloudflare, siehe `docs/zugang.md` im Repo stellwerk-mcp. Dann entfällt `cloudflared`.
