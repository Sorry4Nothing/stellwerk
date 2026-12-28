# 006: Versand nur nach Freigabe

Status: entschieden, Dezember 2026. Der Versand per Mail ist umgesetzt, der Browser-Dienst für Online-Formulare folgt.

## Kontext

Bisher endete Stellwerk beim Dossier, verschickt wurde von Hand. Der Server soll das übernehmen. Eine Bewerbung lässt sich nicht zurückholen: eine falsche, doppelte oder ungewollte schadet mehr als eine verspätete.

## Entscheid

- **Der Mensch gibt frei, im Dashboard.** Auf dem API-Port antworten diese Routen mit 403.
- **Freigegeben ist genau das Gesehene.** Beim Prüfen friert Stellwerk die PDF ein und bildet eine Prüfsumme über Empfänger, Betreff, Text und Datei. Die Freigabe nennt diese Prüfsumme. Vor dem Senden wird nochmals verglichen, auch mit dem Dossier und den Beilagen, aus denen die PDF entstand. Weicht etwas ab, verfällt die Freigabe.
- **Höchstens einmal.** Je Stelle gibt es eine Zeile in `versand`. Vor dem Senden wechselt sie in einem Schritt von «geplant» auf «läuft» und trägt die `Message-ID`. Aus «läuft» wird nie von selbst nochmals gesendet. Fehlt die Antwort des Mail-Servers oder startet Stellwerk mitten im Versand neu, entscheidet ein Blick in den Ordner «Gesendet»; ohne Treffer entscheidet der Mensch.
- **Drei Betriebsarten:** `aus` (Vorgabe), `test` (nur an die eigene Adresse, ohne Folgen für die Stelle) und `ein`. Eine Freigabe gilt nur in der Betriebsart, in der sie erteilt wurde.
- **Online-Formulare füllt ein eigener Dienst aus** (Chromium in einem eigenen Container). Er hat keinen Zugriff auf Datenbank und `.env`, bekommt je Auftrag nur die nötigen Angaben und hält vor dem Absenden an. Captchas und Anmeldungen umgeht er nicht. Bis er da ist, steht bei solchen Stellen «Von Hand nötig».
- **Portale, die Automatik verbieten, bleiben gesperrt** ([004](004-kein-portal-crawling.md)).

## Gründe

- Zwischen «Server hat angenommen» und «Datenbank weiss es» liegt immer eine Lücke. Genau einmal lässt sich nicht garantieren, höchstens einmal schon.
- Die PDF entsteht bei jedem Bau mit anderen Bytes. Darum wird die geprüfte Datei verschickt und keine neu gebaute.
- Ein Browser führt fremden Code aus. Er gehört nicht in denselben Container wie Datenbank und Mail-Passwort.

## Folgen

- Stellwerk braucht für den Versand das App-Passwort des Postfachs, das es für die Job-Mails schon hat.
- «Verschickt» heisst: der Mail-Server hat angenommen. Ob die Firma sie bekam, zeigt nur das Postfach.
- Es läuft nur eine Instanz von Stellwerk auf derselben Datenbank.

Related: [003 Getrennter MCP-Server](003-getrennter-mcp.md), [004 Kein Crawling von Jobportalen](004-kein-portal-crawling.md), [005 Kein Login, zwei Ports](005-kein-login-zwei-ports.md)
