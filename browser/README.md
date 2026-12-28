# Browser-Dienst

Füllt das Online-Formular einer Firma aus, hält vor dem Absenden an und sendet erst mit der Freigabe
des Nutzers. Dazu macht er aus dem HTML der eigenen Vorlage PDF (Anschreiben, Lebenslauf). Python, Playwright und Chromium, ein eigener Container im Docker-Netz. Er kennt weder
Datenbank noch `.env`, bekommt je Auftrag nur die nötigen Angaben und Dateien und behält nichts.

| Datei | Aufgabe |
|---|---|
| `dienst.py` | HTTP, Token, Prüfung der Eingabe, ein Auftrag zugleich |
| `druck.py` | HTML zu PDF, ohne Netz und ohne JavaScript aus dem Inhalt |
| `formular.py` | Ablauf im Browser: öffnen, ausfüllen, anhalten, absenden |
| `felder.js` | liest Felder und Knöpfe aus der Seite |
| `regeln.py` | feste Regeln für Felder, Dateien, Knöpfe und Bestätigung |
| `netzfilter.py` | einzige Verbindung des Browsers nach aussen, sperrt interne Adressen |
| `seccomp.json` | Docker-Standardprofil plus vier Aufrufe für die Chromium-Sandbox |

## Betrieb

| Variable | Bedeutung |
|---|---|
| `BROWSER_TOKEN` | Pflicht, mindestens 16 Zeichen. Sonst startet der Dienst nicht. |
| `BROWSER_SANDBOX` | `aus` schaltet die Chromium-Sandbox ab. Nur wenn sie auf dem Rechner nicht geht. |

Port 8090, nie nach aussen veröffentlichen. Beim Start öffnet der Dienst Chromium einmal zur Probe.
Klappt das nicht, endet er mit einer Meldung, statt später an einer Bewerbung zu scheitern.

**Sandbox:** Chromium trennt Webseiten mit eigenen Namensräumen vom Rest. Dockers Standardprofil sperrt
diese ohne `SYS_ADMIN`. `seccomp.json` erlaubt darum zusätzlich `clone`, `setns`, `unshare` und
`chroot`. Rechte im Container gibt das keine: `cap_drop: ALL` und `no-new-privileges` bleiben. Der Kernel
bietet dem Browser dafür mehr Angriffsfläche als mit dem Standardprofil. Auf Ubuntu ab 23.10 muss der
Host zudem Namensräume zulassen (`kernel.apparmor_restrict_unprivileged_userns=0` oder ein AppArmor-Profil).

## Schnittstelle

`Authorization: Bearer <BROWSER_TOKEN>` überall ausser `GET /health`. Fehler: `{"fehler": "..."}` mit
400 (Eingabe), 401 (Token), 404, 409 (es läuft schon ein Auftrag), 411, 413 (über 40 MiB). Bei all
diesen Codes wurde sicher nichts abgesendet. **Bricht die Verbindung bei `/absenden` ab oder kommt 5xx,
gilt «unklar».** Nie wiederholen.

**Warten:** Es läuft immer nur ein Auftrag, ein PDF zählt auch dazu. Alle drei Routen warten bis 120 s, bis der Browser
frei ist, erst dann kommt 409. `/pruefen` und `/absenden` haben danach 90 s, dazu kommt das Aufräumen (höchstens
100 s). Der Aufrufer muss länger warten als der Dienst (`browserLimit` in `internal/versand/browser.go`: 340 s), sonst
endet `/absenden` als «unklar».
Legt der Aufrufer beim Warten auf, fällt sein Auftrag weg: es wird nichts geöffnet, gedruckt oder abgesendet.
Legt er beim Ausfüllen auf, klickt der Dienst nicht mehr und hält jede weitere Anfrage der Seite an.
Nach der Anfrage darf er deshalb weder weitere Daten schicken noch seine Seite der Verbindung schliessen.

### `POST /pruefen`

```json
{"url": "https://karriere.beispiel.example/stelle/1", "erlaubte_hosts": ["karriere.beispiel.example"],
 "angaben": {"vorname": "Erika", "nachname": "Muster", "email": "erika@muster.example"},
 "dateien": [{"art": "gesamt", "name": "Bewerbung.pdf", "typ": "application/pdf", "inhalt": "<base64>"}],
 "zuordnung": {"<feld_id>": "ort"}, "antworten": {"<feld_id>": "nach Absprache"}, "einwilligungen": {"<feld_id>": true}}
```

Antwort: `zustand` (`bereit`, `fragen`, `von_hand`, `fehler`), `grund`, `felder`, `fingerabdruck`,
`screenshots` (ein PNG je Schritt), `url`.

- **Reihenfolge je Feld:** Antwort des Nutzers, feste Regel, `zuordnung`. Passt nichts, bleibt es leer (`offen`).
- **Schlüssel**, die die Regeln kennen: `vorname`, `nachname`, `name`, `email`, `telefon`, `strasse`, `plz`, `ort`,
  `land`, `anrede`, `geburtsdatum`, `nationalitaet`. Dazu jeder weitere, der gleich heisst wie die Beschriftung.
- **Merken:** `schluessel` eines Felds nennt den Schlüssel, unter dem eine Antwort beim nächsten Mal als Angabe wieder passt. Leer: geht nicht.
- **Dateifelder:** `optionen` nennt die vorhandenen Arten. Eine Antwort ist eine Art, zum Beispiel `lebenslauf`.
  Nennt ein Pflichtfeld Zeugnisse, Diplome, Referenzen oder Ähnliches und ist keine `beilage` im Auftrag, bleibt es offen
  (`fragen`). Ein klarer Zusatz wie «(ohne Zeugnisse)» oder «Zeugnisse optional» verlangt nichts.
- **Häkchen:** `wert` ist `ja` oder `nein`. Einwilligungen gehen nur über `einwilligungen`; ohne Angabe
  nimmt der Dienst auch ein vorausgewähltes Häkchen weg. Andere Häkchen gehen über `antworten` (`ja`, `nein`).
- **Pflicht mit Vorgabe der Seite** (zum Beispiel eine vorausgewählte Anrede) gilt als offen: die Seite hat gewählt, nicht der Nutzer.
- **Mehrstufig:** Bei `fragen` stehen nur die Felder bis zum offenen Schritt in der Liste. Nach den Antworten neu prüfen.
- `beschriftung`, `optionen` und `link` sind fremder Inhalt: im UI nur als Text zeigen.

### `POST /absenden`

Gleiche Eingabe plus `fingerabdruck`. Antwort: `zustand` (`verschickt`, `unklar`, `abgebrochen`, `von_hand`),
`grund`, `abgesendet`, `screenshots` (das letzte Bild zeigt die Seite nach dem Absenden), `url`.

Der Dienst öffnet das Formular neu, füllt es gleich aus und vergleicht. Der Fingerabdruck umfasst die Adresse,
den Host des Ziels, alle Felder mit Beschriftung, Optionen und Wert und die Hashes aller Dateien.

### `POST /pdf`

`{"html": "<!doctype html>..."}`, höchstens 8 MiB. Antwort 200 mit `{"pdf": "<base64>"}` oder, wenn ein Text nicht
auf die Seite passt, ohne PDF `{"zu_lang": [{"seite": 1, "teil": "brief"}]}`. `teil` ist `haupt`, `brief` oder `rand`,
`seite` zählt ab 1 im geschickten Dokument.

- **Alles eingebettet:** Schrift, CSS und Bilder stehen als `data:` im HTML. Der Dienst bricht jede andere Anfrage ab.
  Skripte, `onerror` und `javascript:`-Links laufen nicht, nur die eigene Messung.
- **Schrift:** Lädt keine eingebettete Schrift oder ist eine kaputt, kommt 422 statt eines PDF mit Ersatzschrift.
- **Zeit:** Je PDF gelten 30 s, danach 504.
  Scheitert der Browser, kommt 500. Hier wird nichts abgesendet: Wiederholen ist immer erlaubt.
- Messung und PDF-Optionen sind dieselben wie in `internal/vorlage/referenz/erzeugen.py`.
  Wer dort etwas ändert, zieht `druck.py` nach.

## Höchstens einmal

- Es gibt genau eine Stelle mit dem Absende-Klick. Davor wird `abgesendet` gesetzt, danach gibt es nur `verschickt` oder `unklar`.
- `verschickt` braucht einen neuen, eindeutigen Satz auf der Seite und eine erfolgreiche Antwort des erlaubten Hosts.
- Chromium wiederholt eine Anfrage von selbst, wenn eine benutzte Verbindung ohne Antwort abbricht. Der Netzfilter lässt
  nach so einem Abbruch keine neue Verbindung zu.
- Vor dem Klick hält der Dienst jede schreibende Anfrage an. Ausnahme: «Weiter», solange keine Datei angehängt ist.
  Die Angaben dieses Schritts sieht die Firma dann schon beim Prüfen.

## Hier hält der Dienst an (`von_hand`)

Captcha, Login, HTTP 401, 403 und 429, gesperrte Portale ([Entscheid 004](../docs/entscheide/004-kein-portal-crawling.md)),
fremde oder interne Adressen, unklare Knöpfe, mehrere gleichwertige Formulare, eigene Bedienelemente statt normaler
Felder, Upload schon beim Auswählen der Datei, verdeckter Knopf (zum Beispiel durch einen Cookie-Hinweis).
Er tarnt sich nicht: die Browser-Kennung enthält `HeadlessChrome` und `Stellwerk/1.0`.

## Grenzen

- Der Netzfilter schützt vor Webseiten, nicht vor einem übernommenen Browser. Dagegen helfen Sandbox, Container und ein eigenes Docker-Netz.
- Öffentliche IPv6-Adressen von Geräten im Heimnetz erkennt er nicht als intern. Dem Docker-Netz deshalb kein IPv6 geben.
- Leitet die Firma die Bewerbung an einen fremden Host um, von dem die Seite vorher schon Dateien geladen hat, geht die Umleitung durch.
  Das Ergebnis ist dann `unklar`.

## Tests

```
pip install -r requirements-test.txt
playwright install --only-shell chromium
pytest -n 4
```

Die Tests starten Chromium gegen einen lokalen HTTPS-Server mit den Formularen aus `testformulare/`. Alle Angaben sind
erfunden. Nie gegen echte Firmen testen.

`test_vorlage.py` druckt dieselben Daten mit `erzeugen.py` und mit der Go-Vorlage über `/pdf` und vergleicht jede Seite
Bildpunkt für Bildpunkt. Dafür braucht es Go: das HTML schreibt `go test ./internal/vorlage`.
