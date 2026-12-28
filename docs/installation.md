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

Diese Sicherungen liegen auf demselben Server. Mit der [Ablage](#ablage-und-beilagen-optional) kopiert Stellwerk sie zusätzlich auf ein NAS. Ohne Ablage kopierst du `data/backup/` regelmässig selbst auf ein anderes Gerät.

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

## Ablage und Beilagen (optional)

Mit einem eingebundenen Ordner, zum Beispiel auf einem NAS, macht Stellwerk drei Dinge:

- Jedes erzeugte Dossier wird nach `Dossiers/<JJJJ-MM> <Firma> <Titel>/v<Version>/` kopiert. Eine vorhandene Fassung überschreibt es nie; erzeugst du dieselbe Version neu, kommt die neue als `v1-2` daneben.
- Die tägliche Sicherung der Datenbank kommt zusätzlich nach `Sicherung/`, die letzten 14 bleiben. Die Datenbank selbst bleibt auf dem Server.
- Aus `Beilagen/` (PDF, JPG, PNG, je höchstens 25 MB, keine Unterordner) wählst du im Dashboard die Beilagen je Bewerbung. Den Standard für IT-Stellen legst du in den Einstellungen fest.

Einrichten, `<ordner>` ist der eingebundene Ordner auf dem Server:

```bash
mkdir -p <ordner>/Beilagen <ordner>/Dossiers <ordner>/Sicherung
sudo chown 10001 <ordner>/Dossiers <ordner>/Sicherung
cat > compose.override.yaml <<'EOF'
services:
  stellwerk:
    volumes:
      - <ordner>:/ablage
EOF
grep -q '^STELLWERK_ABLAGE=' .env && sed -i "s|^STELLWERK_ABLAGE=.*|STELLWERK_ABLAGE=/ablage|" .env || echo "STELLWERK_ABLAGE=/ablage" >> .env
docker compose up -d
```

- Der Ordner `Beilagen` muss da sein. Fehlt er, gilt die Ablage als nicht erreichbar: so landen keine Kopien unbemerkt auf der Platte des Servers, wenn das NAS nicht eingebunden ist.
- Der Benutzer 10001 braucht Schreibrecht auf `Dossiers` und `Sicherung` und Leserecht auf `Beilagen`. Lässt das NAS kein `chown` zu, setz die Rechte dort.
- Bind das NAS vor dem Start von Docker ein. Kommt es erst später dazu, hilft `docker compose restart stellwerk`.
- Ist die Ablage nicht erreichbar, läuft Stellwerk weiter, meldet es im Dashboard und holt die Kopien nach (Prüfung alle 5 Minuten).
- In der Ablage liegen persönliche Daten, auch in den Sicherungen. Gib den Ordner nur dir frei.

## Lokales Modell (optional)

Stellwerk kann neue Stellen selbst bewerten, mit einem Sprachmodell, das auf deinem eigenen Rechner im Heimnetz läuft. Es gibt keine Cloud-Schnittstelle: Inserat-Texte und Suchprofil verlassen dein Netz nicht. Gesprochen wird die Ollama-Schnittstelle (`/api/chat`). Wie du Ollama einrichtest, steht in dessen Anleitung; Stellwerk braucht nur die Adresse und die Namen der Modelle.

| Variable | Bedeutung | Vorgabe |
|---|---|---|
| `STELLWERK_LLM_URL` | Adresse des Ollama-Servers, nur `http` oder `https` | leer = Bewertung aus |
| `STELLWERK_LLM_MODELLE` | Modellnamen, mit Komma getrennt, nach Vorzug: zuerst das grösste | leer = Bewertung aus |
| `STELLWERK_LLM_ZEITLIMIT` | Zeitlimit je Stelle als Dauer (`15m`, `1h`) | `15m` |
| `STELLWERK_BEWERTUNG_PROMPT` | Pfad zu deiner Prompt-Datei, ausserhalb von Git | neutraler Standard |

Ohne Adresse oder ohne Modelle bleibt die Bewertung ganz aus: kein Dienst, keine Anfrage. Das Suchprofil (`STELLWERK_PROFIL`) muss gesetzt sein, sonst gibt es nichts, wonach bewertet wird.

So arbeitet die Bewertung:

- **Nur im Heimnetz.** Der Ollama-Server braucht keinen Zugang von aussen und bekommt keinen. Stellwerk folgt keinen Weiterleitungen und nutzt keinen Proxy.
- **Eine Stelle nach der anderen**, im Hintergrund, nach jedem Suchlauf und beim Start. Die Suche wartet nie darauf. Ohne Grafikkarte dauert eine Stelle Minuten; das Zeitlimit gilt je Stelle.
- **Welche Stellen:** Vorfilter «ok» oder «vorbehalt», noch kein Match, nicht abgelaufen, Status «gefunden». Stellen mit passendem Titel (Stichwort oder IT-Begriff) zuerst, danach «ok» vor «Vorbehalt», je neueste zuerst. «Aus» wird nie bewertet. Eine Stelle mit «Vorbehalt» (etwa Pensum unter deinem Minimum) bleibt «Vorbehalt»; das Modell bekommt das Ergebnis der Pensum-Prüfung. Wechselt der Vorfilter einer bewerteten Stelle zwischen «ok» und «vorbehalt», bleibt der Match stehen und wird deswegen nicht neu bewertet. Stellen mit Match werden nur bei geänderten Eingaben neu bewertet (siehe unten). Fehlt der Inserat-Text, gibt es keinen Match, sondern im Feld «fehlt» den Hinweis «Inserat-Text fehlt»; sobald Text da ist, wird die Stelle bewertet.
- **Modell nur bei Bedarf geladen.** Nach der letzten Stelle eines Durchlaufs wird das Modell sofort entladen, damit der Speicher frei wird. Dazwischen bleibt es zwei Minuten geladen.
- **Zu wenig Speicher oder nicht erreichbar:** Meldet der Server bei einem Modell einen Fehler beim Laden (zum Beispiel zu wenig freien Speicher), versucht Stellwerk das nächste Modell der Liste und bleibt für den Rest des Durchlaufs dabei. Ist keines ladbar oder der Server nicht erreichbar, endet der Durchlauf still; der nächste Lauf beginnt wieder beim ersten Modell. Die Suche läuft davon unberührt.
- **Strenge Antwort:** Das Modell antwortet in einem festen Format (Match 0 bis 100, was passt, was fehlt). Alles andere wird verworfen, die Stelle bleibt unbewertet und kommt bei einem späteren Lauf wieder dran, höchstens zweimal je Stelle und Durchlauf. Solche Stellen reihen sich hinter allen anderen ein (auch hinter den Neubewertungen), die am längsten nicht versuchte zuerst; so blockieren sie die Warteschlange nicht. Diese Reihenfolge gilt bis zum Neustart.
- **Harte Regeln prüft der Code,** nicht das Modell: K.o.-Wörter im Titel (so aussortierte Stellen gehen nicht ans Modell), das Mindestpensum, dazu höchstens 65, wenn eine Muss-Anforderung fehlt. Greift die Obergrenze, steht das im Feld «fehlt».
- **Pensum:** Es passt, sobald das obere Ende der Spanne das wirksame Mindestpensum erreicht (Einstellungen im Dashboard, sonst Suchprofil, sonst `config.yaml`). Das Modell bekommt das Ergebnis im Datenblock `<pensum>`: «Pensum passt», «Pensum zu tief» mit den Zahlen oder «Pensum unbekannt». Nennt die Antwort ein passendes Pensum als Mangel oder behauptet sie etwas zu einem unbekannten («Pensum unbekannt» ist erlaubt), wird sie verworfen und das Modell einmal mit einem Hinweis nachgefragt. Bleibt es dabei, bleibt die Stelle vorerst unverändert und reiht sich hinten ein; der Durchlauf geht mit der nächsten weiter. Geprüft wird der Wortlaut, auch ohne das Wort «Pensum» («nur 60 %»); im Zweifel gilt die Antwort. Einen Abzug, den das Modell nicht begründet, erkennt Stellwerk nicht.
- **«Oder gleichwertige Erfahrung»:** Lässt das Inserat statt eines Abschlusses auch gleichwertige oder vergleichbare Erfahrung zu, zählt der fehlende Abschluss nicht als fehlende Muss-Anforderung. Nennt das Modell nur den Abschluss als fehlend (auch mit dem Zusatz, dass Erfahrung ihn ausgleicht), gilt die Obergrenze 65 nicht. Steht dort noch etwas anderes oder ist die Formulierung nicht eindeutig, bleibt sie.
- **Feste Regeln im Prompt:** Die Regeln zu Pensum und Abschluss hängt Stellwerk an jeden System-Prompt an, auch an den aus deiner eigenen Datei.
- **Inserat-Text ist fremder Inhalt** und nie eine Anweisung. Er steht nur als abgegrenzter Datenblock im Prompt, auf 12000 Zeichen gekürzt. Das Modell bekommt keine Werkzeuge und keinen Zugriff auf Mail oder Datenbank.
- **Log ohne Inhalte:** Im Log stehen nur Zahlen, Modellname, Dauer und Fehlerart, nie Inserat-Text oder Profil.


**Neu bewerten, wenn sich etwas ändert.** Zu jeder Bewertung speichert Stellwerk einen Fingerabdruck (SHA-256) über das, was ins Modell geht: das Suchprofil (wie es im Prompt steht, nach dem Kürzen), den Auszug deiner Fähigkeiten (siehe «Was ans Modell geht»), den System-Prompt (aus deiner Datei oder der eingebauten Vorgabe), das Inserat (Titel, Firma, Ort, Pensum und Text, wie sie im Prompt stehen) und das Ergebnis der Pensum-Prüfung. Die fünf Teile werden einzeln gehasht und gespeichert, damit Stellwerk sagen kann, was sich geändert hat. Der Modellname gehört nicht dazu: ein Modellwechsel allein löst nichts aus.

- **Wann:** Ändert sich einer der fünf Teile, wird die Stelle beim nächsten Durchlauf neu bewertet. Von der Pensum-Prüfung zählt nur das Ergebnis (passt, zu tief, unbekannt), nicht die genannten Zahlen: Ein geändertes Mindestpensum löst nur etwas aus, wenn das Ergebnis dadurch kippt.
- **Von aussen gesetzte Bewertungen** (API, MCP, Import; «extern» in `bewertet_von`) überschreibt das Modell nie von sich aus: nicht bei neuem Profil oder Prompt, nicht bei besserem Text, nicht mit `STELLWERK_LLM_ALTE_NEU=ja`. Beim Zusammenfassen doppelter Stellen gilt die Bewertung von aussen, wenn nur eine der beiden eine solche hat. Bewertungen ohne Herkunft stammen aus der Zeit vor dem lokalen Modell und gelten ebenfalls als von aussen gesetzt. Der ausdrückliche Befehl ist `STELLWERK_LLM_ALTE_NEU=alle` (siehe «Alte Bewertungen»).
- **Welche Stellen:** Status «gefunden» oder «dossier_bereit», Vorfilter «ok» oder «vorbehalt», nicht abgelaufen, mit Text. Ab «beworben» bleibt der Match stehen; `match_bei_bewerbung` wird nie geändert.
- **Reihenfolge und Limit:** Zuerst alle neuen Stellen (ohne Match), danach höchstens 20 Neubewertungen pro Durchlauf, «ok» vor «vorbehalt», dann die älteste Bewertung zuerst. Stellen, deren letzte Antwort unbrauchbar war, kommen ganz am Schluss. Auch bei den neuen Stellen kommen «ok» vor «vorbehalt». Der Rest kommt beim nächsten Durchlauf dran. Ersetzt ein Text mit höherem Rang (etwa der Originaltext) den Text einer bewerteten Stelle, wird sie vorgemerkt (Spalte `neu_bewerten`) und auch ohne Fingerabdruck und ohne `STELLWERK_LLM_ALTE_NEU` neu bewertet (nicht aber eine von aussen gesetzte Bewertung); der alte Match bleibt bis dahin stehen, danach wird die Vormerkung gelöscht. Wie viele warten, zeigt das Dashboard unter «Quellen» (`neu_bewerten` in `GET /api/v1/bewertung`).
- **Der alte Match bleibt, bis die neue Bewertung gültig vorliegt.** Bei Fehler, unbrauchbarer Antwort, Abbruch oder ausgeschaltetem Server ändert sich nichts. Erst eine gültige Antwort ersetzt Match, Begründung, Modell, Zeitpunkt und Fingerabdruck in einem Schritt. Auch ein tieferer Match wird gespeichert.
- **Verlauf:** Jede Neubewertung (nicht die erste) steht im Verlauf der Stelle, zum Beispiel «Match 65 → 78, Profil geändert». Gründe: «Profil geändert», «Fähigkeiten geändert», «Prompt geändert», «Pensum-Prüfung geändert», «Text geändert» oder, wenn der Text von der Firmenseite stammt, «Originaltext gefunden» (mehrere werden aufgezählt) und «noch nie mit Fingerabdruck bewertet». Der Eintrag ist kein Statuswechsel (von und nach sind gleich); Statistik und Bewerbungs-Zeitachse zählen ihn nicht.
- **Alte Bewertungen:** Bewertungen des Modells ohne Fingerabdruck bleiben unberührt, bis du `STELLWERK_LLM_ALTE_NEU=ja` in `.env` setzt und `docker compose up -d` ausführst. Tu das erst, wenn du das Modell gewählt hast. Dann bewertet Stellwerk sie nach und nach neu (höchstens 20 pro Durchlauf); danach haben sie einen Fingerabdruck und das Setting ist wirkungslos. Mit `alle` überschreibt das Modell auch die von aussen gesetzten Bewertungen, und zwar auch solche, die danach dazukommen: Setz den Wert wieder auf leer, sobald unter «Quellen» keine Neubewertungen mehr warten.

| Variable | Bedeutung | Vorgabe |
|---|---|---|
| `STELLWERK_LLM_ALTE_NEU` | `ja`: Bewertungen des Modells ohne Fingerabdruck einmal neu bewerten; `alle`: dazu auch von aussen gesetzte überschreiben | leer = nicht anfassen |

**Was ans Modell geht.** Ans Modell (nur im Heimnetz) gehen: der Text des Suchprofils (`STELLWERK_PROFIL`), das Inserat, das Ergebnis der Pensum-Prüfung, der System-Prompt und ein Auszug deiner **Kenntnisse** aus dem strukturierten Profil im Dashboard (Name und Stufe, zum Beispiel «Beispielsprache (Gut)») als eigener Datenblock `<faehigkeiten>`. Das Suchprofil enthält die Suchregeln, nicht deine Fähigkeiten; darum braucht die Bewertung diesen Auszug, um zu beurteilen, ob Anforderungen erfüllbar sind. Nie ans Modell gehen: die Stammdaten-Datei (`STELLWERK_STAMMDATEN`), dein Name, Titel, deine Erfahrung und alle Angaben (E-Mail, Telefon, Wohnort, Ausweis, Verfügbarkeit, Pensum). Stellwerk liest aus dem Profil nur die Liste der Kenntnisse. Steht in einem Kenntnis-Namen selbst etwas Persönliches, geht es mit; halte die Namen darum sachlich. Ändert sich die Liste, bewerten sich die Stellen neu («Fähigkeiten geändert»).
Der System-Prompt gehört in eine persönliche Datei (`STELLWERK_BEWERTUNG_PROMPT`). Im Container liegt sie im Ordner `daten` (nur lesbar), zum Beispiel `STELLWERK_BEWERTUNG_PROMPT=/daten/_Bewertung.md`. Ein neutrales Muster steht in [bewertung.example.md](bewertung.example.md). Pro Bewertung speichert Stellwerk Modellname und Zeitpunkt; der Stand der Bewertung steht unter `GET /api/v1/bewertung`.

**Modelle vergleichen.** Vor der Modellwahl kannst du dieselben Stellen mit mehreren Modellen bewerten lassen und die Ergebnisse nebeneinander ansehen:

```bash
docker compose exec stellwerk /app/stellwerk bewertung-vergleich -modelle modell-a,modell-b -stellen 1,5,16 -erwartet 1=91,5=80
```

`-modelle` ersetzt die Liste aus `STELLWERK_LLM_MODELLE`; `-erwartet` ist optional und zeigt die Abweichung vom Match, den du erwartest. Adresse, Suchprofil, Prompt, Mindestpensum und Zeitlimit kommen aus derselben Konfiguration wie im Betrieb, ebenso Anfrage, Antwortprüfung und harte Regeln (ohne die Nachfrage beim Pensum: dort steht «verworfen: Pensum als Mangel»). Es läuft ein Modell nach dem anderen, jedes wird danach entladen. Die Ausgabe sind Markdown-Tabellen im Terminal (Match und Dauer je Stelle, Begründungen auf 160 Zeichen gekürzt, Speicher, Ladezeit und Token pro Sekunde je Modell). Es wird nichts gespeichert: keine Bewertung, kein Lauf, kein Status. Die Tabellen enthalten Inhalte aus deinen Stellen; sie landen nicht im Log. Strg+C bricht sauber ab und entlädt das Modell.

## Job-Mails (optional)

Stellwerk kann die täglichen Job-Alert-Mails (zum Beispiel von einem Stellenportal) selbst lesen, ohne Sprachmodell. Es braucht dafür den IMAP-Zugang zu deinem Postfach. Die Mails landen als Stellen im Dashboard und laufen durch den Vorfilter wie alle anderen.

**Einrichten (Gmail):**

1. Im Google-Konto die Bestätigung in zwei Schritten einschalten. Ohne sie gibt es kein App-Passwort.
2. Im Google-Konto unter «Sicherheit» ein App-Passwort erzeugen (Name zum Beispiel «Stellwerk»). Google zeigt es einmal an, 16 Zeichen.
3. In Gmail unter «Einstellungen, Weiterleitung und POP/IMAP» den IMAP-Zugriff aktivieren (falls dein Konto es noch verlangt).
4. In `.env` eintragen, nie in Git:

| Variable | Bedeutung | Vorgabe |
|---|---|---|
| `STELLWERK_MAIL_USER` | Anmeldename, bei Gmail die volle Adresse | leer |
| `STELLWERK_MAIL_PASSWORT` | das App-Passwort | leer |
| `STELLWERK_MAIL_ABSENDER` | erlaubte Absender, kommagetrennt: eine Adresse oder eine Domain ohne `@` | leer |
| `STELLWERK_MAIL_HOST` | IMAP-Server mit Port | `imap.gmail.com:993` |
| `STELLWERK_MAIL_ORDNER` | Ordner (bei Gmail ein Label) | `INBOX` |

Fehlt Benutzer, Passwort oder Absender, bleibt die Quelle aus: keine Verbindung, im Dashboard unter «Quellen» steht «Kein Schlüssel eingerichtet». Nach dem Eintragen: `docker compose up -d`. Die Quelle «Job-Mails» erscheint unter «Quellen» und läuft zu den Suchzeiten vor den Firmenseiten. Gab es schon eine Quelle der Art «mail», nimmt Stellwerk diese. Der Leser liest in Titel, Firma und Ort das Steuerzeichen U+0096 (ein Windows-Gedankenstrich, der falsch dekodiert ankommt) als «–»; so wird aus «80–100 %» das Pensum 80–100 und nicht 100–100.

**Was Stellwerk tut und lässt:**

- Es liest nur. Der Ordner wird schreibgeschützt geöffnet (`EXAMINE`), Mails kommen mit `BODY.PEEK`. Stellwerk markiert nichts als gelesen und verschiebt oder löscht nichts. Die Verbindung ist immer verschlüsselt (TLS), das Zertifikat wird geprüft.
- **Ehrlich gesagt:** Ein App-Passwort gibt Zugriff auf das ganze Postfach, nicht nur auf die Job-Mails. Dass Stellwerk nur liest, ist eine Zusage dieses Programms. Google kann es nicht erzwingen, weil ein App-Passwort keine «nur lesen»-Einschränkung kennt. Ein App-Passwort lässt sich jederzeit im Google-Konto widerrufen.
- Es holt nur Mails der eingestellten Absender (Suche beim Server, danach prüft Stellwerk den Absender jeder Mail nochmals), nur aus den letzten 30 Tagen, höchstens 200 Mails je Lauf und höchstens 2 MB je Mail. Der Absender steht in der Mail und lässt sich fälschen: Stellwerk prüft Gmails Spam- und Fälschungsschutz nicht selbst.
- Links in den Mails ruft Stellwerk nie ab. Die Stellenportale verbieten Bots. Der Link wird nur als Fundort gespeichert.
- In Logs und Fehlertexten stehen nie Betreff, Absender, Mail-Text oder das Passwort, nur Zahlen (gefunden, neu, übersprungen) und die Art eines Fehlers.
- Verarbeitete Mails merkt sich Stellwerk (Kennung der Mail, nicht der Inhalt). Ein zweiter Lauf legt nichts doppelt an. Mails, aus denen sich keine Stelle lesen liess, kommen beim nächsten Lauf nochmals dran, bis sie älter als 30 Tage sind.
- Schlägt die Anmeldung oder das Netz fehl, zeigt die Quelle den Zustand «fehler». Beim nächsten Lauf gibt es einen neuen Versuch, höchstens einen pro Lauf. Ein Lauf bricht nach 3 Minuten ab.

**Was der Leser aus einer Mail liest.** Der Leser (`internal/crawler/mail/parser.go`) ist an einer Bestätigungsmail eines Job-Portals geprüft; der tägliche Alert kann anders aufgebaut sein. Darum übernimmt er nur, was eindeutig ist:

- **Titel und Link:** Links im HTML, deren Pfad auf eine Stelle zeigt (ein Wort wie `job` oder `stelle` und danach eine Kennung). Pro Stelle gibt es dort zwei Links auf dieselbe Seite, erst das Logo ohne Text, dann den Titel; der Linktext ist der Titel.
- **Firma und Ort:** aus dem Absatz mit der Klasse `body2` direkt nach dem Titel («Firma, Ort»), getrennt am letzten Komma. Fehlt der Absatz oder das Komma, bleiben beide leer. Liefert das HTML keine Stelle, gilt der Textteil der Mail mit Zeilen der Form «- Titel, Firma, Ort» und dem Link in der Zeile darunter. Dort lässt sich ein Komma im Firmennamen nicht vom Titel trennen.
- **Pensum:** aus dem Titel («80%-100%», «(80–100 %)», «- 100%»), wenn dort genau eine Angabe steht, sonst nur, wenn im Block um die Stelle genau eine Prozentangabe vorkommt.
- **Links:** die Parameter `hash`, `profile-id`, `uid`, `mid`, `reference-date` und `utm_*` sind persönlich oder wechseln mit jeder Mail. Stellwerk entfernt sie vor dem Speichern (bei jeder Quelle, nicht nur bei Mails) und beim Vergleichen von Adressen. Die Adresse wird nie abgerufen.
- **Ort:** «Zurich», «Zürich», «Zuerich» und «Stadt Zürich» gelten als derselbe Ort.

Eine Stelle, die schon von Hand oder über den MCP eingetragen ist, wird durch denselben Fund aus einer Mail kein zweiter Eintrag, sondern ein weiterer Fundort.

## Bewerbungen verschicken (optional)

Stellwerk kann eine Bewerbung per Mail verschicken, nachdem du sie im Dashboard geprüft und freigegeben hast. Nach einem Update ist das aus. Benutzer und App-Passwort sind dieselben wie bei den [Job-Mails](#job-mails-optional); die Absenderliste braucht es dafür nicht.

| Variable | Bedeutung | Vorgabe |
|---|---|---|
| `STELLWERK_VERSAND` | `aus`, `test` oder `ein` | `aus` |
| `STELLWERK_SMTP_HOST` | Mail-Server mit Port: 465 mit TLS, sonst STARTTLS | `smtp.gmail.com:465` |

**Zuerst testen.** In `.env` `STELLWERK_VERSAND=test` setzen, dann `docker compose up -d`. Prüf eine Bewerbung und gib sie frei. Sie kommt nur bei dir an, mit «[TEST]» im Betreff, und die Stelle bleibt, wie sie ist. Passt alles, `STELLWERK_VERSAND=ein` setzen und nochmals `docker compose up -d`. Was du im Testmodus freigegeben hast, geht danach nicht von selbst raus: du gibst es neu frei.

**Was Stellwerk tut und lässt:**

- Freigeben geht nur im Dashboard. Der MCP-Server kann den Stand lesen, mehr nicht.
- Freigegeben ist genau das, was du gesehen hast: Empfänger, Betreff, Text und die PDF als feste Kopie. Ändert sich danach das Dossier, eine Beilage oder der Empfänger, verfällt die Freigabe, und du prüfst nochmals.
- Eine Adresse, die nicht im Inserat steht, ist so markiert. Stellwerk erfindet keine Adressen.
- Jede Bewerbung geht höchstens einmal raus. Bricht die Verbindung im falschen Moment ab, sucht Stellwerk die Mail im Ordner «Gesendet». Findet es sie nicht, steht der Stand auf «Unklar», und du entscheidest.
- War der Server zur geplanten Zeit aus, holt er den Versand bis 2 Stunden später nach. Danach gilt er als verpasst, und du gibst ihn neu frei.
- Die verschickte Mail und die PDF liegen schreibgeschützt unter `versand/` im Ordner der Dossiers. Sie enthalten persönliche Daten. Die tägliche Sicherung umfasst nur die Datenbank, nicht diesen Ordner.
- Eine angenommene Mail ist noch nicht zugestellt. Kommt sie zurück, siehst du das in deinem Postfach.

## Online-Formulare (optional)

Manche Firmen nehmen Bewerbungen nur über ein Formular auf ihrer Seite an. Dafür gibt es den Dienst `browser`: Chromium in einem eigenen Container. Er füllt das Formular aus und hält vor dem Absenden an. Du siehst im Dashboard alle Felder und ein Bild, beantwortest offene Fragen und gibst frei. Erst dann öffnet er es neu, füllt es gleich aus, vergleicht und sendet. Nach einem Update ist das aus.

Es gilt auch hier `STELLWERK_VERSAND` ([oben](#bewerbungen-verschicken-optional)): bei `aus` öffnet Stellwerk kein Formular, bei `test` füllt es aus und vergleicht, sendet aber nie ab.

**Einschalten** (bash auf dem Server, im Ordner mit `compose.yaml`):

```bash
grep -E '^(COMPOSE_PROFILES|STELLWERK_BROWSER_URL|BROWSER_TOKEN)=' .env   # steht schon etwas da, dort ändern statt anhängen
cat >> .env <<EOF
COMPOSE_PROFILES=formulare
STELLWERK_BROWSER_URL=http://browser:8090
BROWSER_TOKEN=$(openssl rand -hex 32)
EOF
docker compose up -d --build
docker compose logs browser   # erwartet: «Browser-Dienst bereit auf Port 8090»
```

Startet er nicht und nennt die Sandbox, erlaubt der Rechner keine Namensräume (Ubuntu ab 23.10). Abhilfe und Folgen stehen in [browser/README.md](../browser/README.md). Der Dienst braucht bis 2 GB Speicher, solange er ein Formular ausfüllt.

**Gut zu wissen:**

- Hat ein Formular mehrere Schritte, sieht die Firma die Angaben eines Schritts, sobald der Dienst auf «Weiter» klickt, also schon beim Prüfen. Dateien gehen dabei nie mit.
- Name, Mail, Telefon und Wohnort kommen aus deinem Profil. Alles andere fragt das Dashboard. Antworten kannst du für spätere Formulare merken, Einwilligungen nie.
- Ist die Bewertung mit dem lokalen Modell eingerichtet, ordnet es übrige Felder einer vorhandenen Angabe zu. Es sieht nur die Beschriftungen und die Namen deiner Angaben, nicht die Werte.
- Bei Captcha, Anmeldung oder einer Sperre hält der Dienst an, und der Stand heisst «Von Hand nötig».
- Bestätigt die Seite den Eingang nicht klar, steht der Stand auf «Unklar». Stellwerk versucht es nie von selbst nochmals. «Ist nicht verschickt» geht erst rund 6 Minuten nach dem Beginn, solange kann der Dienst noch am Absenden sein.
- Bilder und Dateien jeder Bewerbung liegen unter `versand/` im Ordner der Dossiers und enthalten persönliche Daten.

## Anschreiben und Lebenslauf (optional)

Stellwerk schreibt zu einer Stelle das Anschreiben, baut den Lebenslauf dazu und zeigt beides unter «Zur Freigabe». Nach einem Update ist das aus: ohne deine Angaben bleibt es bei der Word-Vorlage.

**Was es braucht:**

1. Den Dienst `browser`. Er wandelt die Dokumente in PDF. Einschalten wie bei den [Online-Formularen](#online-formulare-optional); `STELLWERK_VERSAND` darf dabei `aus` bleiben.
2. Das [lokale Modell](#lokales-modell-optional) für Einstieg und Firmensatz. Ohne Modell schreibst du diese zwei Texte selbst.
3. Deine Angaben: im Dashboard unter «Einstellungen», «Meine Angaben» die Dateien `lebenslauf.json`, `brief.json` und `foto.png` (höchstens 2.5 MB) hochladen, einzeln oder als ZIP. Muster mit erfundenen Daten liegen in `internal/vorlage/referenz/`.

**Zuerst probieren.** Der Befehl schreibt Probebriefe je Modell nebeneinander, mit Dauer, und ändert nichts an den Stellen:

```bash
docker compose exec stellwerk /app/stellwerk anschreiben-probe -modelle modell-a,modell-b -stellen 1,5
```

Die Ausgabe enthält deine Angaben und geht nur ins Terminal.

**Von selbst erzeugen.** In den Einstellungen «Dossiers selbst erzeugen» einen Match wählen. Stellwerk nimmt dann die besten neuen Stellen mit Originaltext, höchstens 20 pro Tag. Freigeben tust immer du.

**Gut zu wissen:**

- Jede Aussage über dich stammt aus deinen Angaben. Zu jeder Aussage über die Firma muss die Textstelle wörtlich im Inserat stehen, sonst bleibt der Teil leer.
- Fehlt der Originaltext des Inserats, schreibt Stellwerk nichts. Du kannst ihn einfügen.
- Freigegeben ist genau das PDF, das du gesehen hast. Jede Änderung ergibt eine neue Version und braucht eine neue Freigabe. In die Ablage kommt eine Version erst mit der Freigabe.
- Änderst du deine Angaben, sind bestehende Dossiers als «veraltet» markiert. Eine Freigabe und ein geplanter Versand bleiben gültig, bis du das PDF neu erzeugst.
- Deine Angaben liegen mit allen früheren Fassungen unter `angaben/` im Ordner der Dossiers. Die tägliche Sicherung umfasst nur die Datenbank, nicht diesen Ordner: behalte die drei Dateien auch bei dir.

## Nachweis der Arbeitsbemühungen (optional)

Wer beim RAV angemeldet ist, meldet jeden Monat seine Bewerbungen im [Job-Room](https://www.job-room.ch). Stellwerk zeigt dafür jede verschickte Bewerbung mit allen Feldern der Maske zum Kopieren und merkt sich, was schon übertragen ist. Nach einem Update ist das aus.

**Einschalten:** im Dashboard unter «Einstellungen» den Schalter «Nachweis» setzen. Eine Variable in `.env` braucht es nicht. Danach steht auf «Bewerbungen» zum Beispiel «7 von 10 verschickt, 5 im Job-Room, Frist 5. Januar» mit einem Link zum Nachweis. Das Monatsziel steht ebenfalls in den Einstellungen.

**So geht es:** Nachweis öffnen, im Job-Room anmelden, dort «Arbeitsbemühungen» und «Erfassen» wählen, die Felder übernehmen, dann in Stellwerk «Im Job-Room eingetragen» wählen. Hat etwas nicht geklappt, hältst du auch das fest, und die Bewerbung bleibt in der Liste.

**Gut zu wissen:**

- Stellwerk überträgt nichts selbst, ruft den Job-Room nie ab und kennt keine Zugangsdaten. Den Grund nennt [Entscheid 007](entscheide/007-nachweis-ohne-automatik.md).
- Es zählt nur, was wirklich verschickt ist, mit dem Tag des Versands. Testversand und «Unklar» zählen nicht.
- Selbst verschickte Bewerbungen trägst du mit Datum und Form nach: auf «Bewerbungen» in den Details der Stelle, oder im Nachweis, wenn die Stelle schon auf «Beworben» steht. Ohne diese Angaben zählt sie nicht.
- Was Stellwerk nicht sicher weiss, etwa die Zuweisung durch das RAV, steht als «Fehlt» da. Es rät nicht.
- Die Frist ist der 5. des Folgemonats. Fällt er auf ein Wochenende oder einen Feiertag, endet sie rechtlich erst am nächsten Werktag (Art. 26 AVIV). Stellwerk zeigt trotzdem den 5., weil der Job-Room dann übermittelt.
- Der Kopierknopf braucht HTTPS oder `localhost`. Sonst nutzt Stellwerk den älteren Weg des Browsers; geht auch der nicht, ist der Text markiert und du kopierst mit Ctrl+C.

## 8. Weitere Einträge

Heimdall und RackPeek: den Dienst dort von Hand eintragen, mit der Adresse `http://<server>:<port>/`.

## Doppelte Stellen prüfen

Stellwerk fasst gleiche Stellen beim Speichern selbst zusammen. Für Stellen, die schon in der Datenbank stehen, gelten die folgenden Regeln nur auf Befehl. Eine Ausnahme ist das Update einer sehr alten Datenbank, die das einmalige Zusammenfassen aus «Aktualisieren und anhalten» noch nicht hinter sich hat: es löscht doppelte Stellen von selbst. Es vergleicht den vollen Firmennamen (Kürzel und Standort trennen) und verlangt einen ähnlichen Titel, dazu denselben oder einen leeren Ort oder dieselbe Adresse; bei jobs.ch zählt als Adresse die Inserat-Nummer.

**Gleiche Inserat-Nummer bei jobs.ch.** Haben zwei Fundorte bei jobs.ch (oder einer Unterdomäne) dieselbe Nummer im Pfad (`/detail/<Nummer>`), ist es dieselbe Stelle, auch wenn Titel oder Ort abweichen. Nur wenn weder die Firma noch ein einziges Wort im Titel übereinstimmt, bleiben sie getrennt. Stellwerk vergleicht nur gespeicherte Adressen, jobs.ch ruft es nie ab.

**Firmenname mit Zusatz.** Das Trennzeichen (Klammer, Komma, Gedankenstrich, «|», «/») spielt keine Rolle.

- **Kürzel:** 2 bis 6 Grossbuchstaben als eigener Teil am Ende. Fehlt es auf einer Seite, ist es dieselbe Firma, wenn der Name davor mehrere Teile hat: «Stadt X – Amt Y» und «Stadt X, Amt Y (ABC)». Verschiedene Kürzel sind verschiedene Arbeitgeber; nimmt eine Stelle ohne Kürzel einen Fund mit (ABC) auf, merkt sie sich das und nimmt (DEF) nicht mehr auf. «Stadt X» und «Stadt X (ABC)» trennt das Speichern, denn ABC kann eines von mehreren Ämtern sein; `dubletten-paare` zeigt sie.
- **Standort:** ein bekannter grösserer Ort oder ein Kanton nach einer Rechtsform. «Muster AG (Zürich)» und «Muster AG (Bern)» sind gleich, wenn beide Stellen denselben Ort haben. Nennt eine Stelle keinen Ort, gilt der Standort aus dem Firmennamen als ihr Ort. Fehlt auf einer Seite beides, trennt das Speichern, und `dubletten-paare` zeigt das Paar.
- **Alles andere** gehört zum Namen: «Stadt X – Amt Y» und «Stadt X – Amt Z» bleiben verschieden.
- Unterscheiden sich zwei Namen nur in Trennzeichen, Rechtsform oder Gross- und Kleinschreibung, sind sie immer gleich: «Spital X (ABC)» und «Spital X ABC».

**Ein Titel ist der Anfang des anderen.** Bei **gleicher Firma und gleichem (oder leerem) Ort ist der Titel der einen Stelle der Anfang des Titels der anderen**, zum Beispiel «Junior Software Engineer» und «Junior Software Engineer 80-100% - Schwerpunkt …». Gemeint ist der Anfang der Wortfolge nach Entfernen von Pensum, «(m/w/d)» und Füllwörtern; der kürzere Titel hat mindestens zwei Wörter. Es gibt keine Zusammenfassung bei einem Widerspruch: ein Stufenwort (Senior, Junior, Lead, Leiter …) oder eine Zahl steht nur im längeren Titel nach dem Anfang, oder beide Stellen haben ein Pensum und die Bereiche überschneiden sich nicht (60 % gegen 100 %; «80-100 %» und «100 %» überschneiden sich). Ein Pensum im Titel zählt, wenn die Stelle selbst keines hat; fehlt es bei einer Seite, ist das kein Widerspruch. Zwei schon beworbene Stellen bleiben immer getrennt.

Für bestehende Stellen gibt es zwei Befehle. Zuerst ansehen, was zusammengefasst würde; das ändert nichts (die Datenbank wird nur lesend geöffnet):

```bash
docker compose exec stellwerk /app/stellwerk dubletten-paare
```

Die Liste enthält Paare nach diesen Regeln, auch solche, die das Speichern beim Firmennamen vorsichtshalber trennt, und Paare mit gleicher Firma, gleichem Ort und ähnlichem Titel. Pro Zeile steht `ID kurz, ID lang | Firma | Ort | Titel kurz | Titel lang | Status kurz/lang | Match kurz/lang`; sind Firma oder Ort verschieden, stehen beide mit « / ». In einer zweiten Liste stehen ähnliche Paare, die getrennt bleiben, mit Grund (Stufe, Pensum, beide beworben). Die Ausgabe enthält Inhalte aus deinen Stellen und geht nur ins Terminal, nicht ins Log. Dann genau die Paare zusammenführen, die du willst (die Reihenfolge der IDs im Paar ist egal, jede Stelle darf nur in einem Paar vorkommen):

```bash
docker compose exec stellwerk /app/stellwerk dubletten-zusammenfuehren -paare 3:95,7:12
```

Jedes genannte Paar müssen die Regeln als zusammenfassbar erkennen, sonst bricht der Befehl ab und ändert nichts. Ohne `-paare` gibt es einen Fehler; «alle» gibt es nicht. Welche Stelle bleibt, bestimmt dieselbe Regel wie bei der übrigen Zusammenführung (weiterer Status ab «passt nicht», dann Match, dann weiterer Status, dann die ältere). Fundorte, Verlauf, Dossiers, Notizen, Text und Bewertung gehen wie dort auf die behaltene über. Alles läuft in einer Transaktion mit Zählprüfung: stimmen Stellen, Verlauf, Dossiers und Fundorte hinterher nicht, wird nichts übernommen. Sichere vorher die Datenbank (Abschnitt 6).

## Aktualisieren und anhalten

**Vor dem Update die Datenbank sichern** (Abschnitt 6), denn die Migration löscht doppelte Stellen: Stellen, die sich nur in Umlauten unterscheiden («Zürich» und «Zuerich»), werden zu einer zusammengefasst. Fundorte, Verlauf, Notizen und Dossiers der gelöschten gehen auf die behaltene über. Text und Bewertung (Match, «passt», «fehlt», Modell, Datum, Fingerabdruck) bleiben als Ganzes die der Stelle mit dem höheren Text-Rang, auch wenn deren Match tiefer ist; bei gleichem Rang gilt die neuere Bewertung. Ist nur eine der beiden Bewertungen von aussen gesetzt, gilt diese. Hat diese Stelle noch keinen Match, bleibt der alte vorläufig und die Stelle wird neu bewertet. Der «Match bei Bewerbung» ändert sich nie. Ausserdem entfernt die Migration einmalig aus allen gespeicherten Fund-Adressen die persönlichen und wechselnden Parameter (`hash`, `profile-id`, `uid`, `mid`, `reference-date`, `utm_*`). Adressen, die danach gleich sind, werden zu einem Fundort, und Stellen, die sich nur durch «Zurich», «Zürich» oder «Stadt Zürich» unterscheiden, werden zusammengefasst. Zudem ersetzt das Update einmalig in Titel, Firma und Ort bestehender Stellen das Steuerzeichen U+0096 durch «–» und liest das Pensum neu aus dem Titel, wenn dieser eine eindeutige Angabe hat; es fasst dabei nichts zusammen und löscht nichts.

Einmalig entfernt das Update auch `pid` aus den gespeicherten Adressen von jobs.ch und berechnet die Vergleichsschlüssel für Firma und Adresse neu. Hat eine Stelle danach dieselbe Adresse zweimal, bleibt ein Fundort. Stellen führt dieser Schritt nicht zusammen: Paare zeigt `dubletten-paare`, siehe «Doppelte Stellen prüfen».

```bash
git pull
docker compose up -d --build
```

Läuft gerade ein Versand, wartet Stellwerk beim Anhalten, bis er fertig ist: ein Update kann dann bis 6 Minuten länger dauern. Hält gleichzeitig der Browser-Dienst an (`docker compose down` oder ein neues Browser-Image), bricht ein Online-Formular trotzdem ab und steht danach auf «Unklar». Darum am besten nicht während eines Versands aktualisieren.

```bash
docker compose down
```

Die Daten in `data/` bleiben dabei erhalten.
