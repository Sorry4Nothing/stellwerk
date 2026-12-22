# 004: Kein Crawling von Jobportalen

Status: entschieden, Dezember 2026.

## Kontext

Geplant waren Adapter für die Portale jobs.ch und jobscout24.ch. Beide gehören zum selben Betreiber und haben dieselben Nutzungsbedingungen. Geprüft wurde im Dezember 2026 mit je einer Such- und einer Detailseite, mit ehrlichem User-Agent und 6 Sekunden Abstand. Technisch ging das: HTTP 200, kein Captcha, serverseitig gerenderte Seiten, `robots.txt` erlaubt die Seiten. Die Nutzungsbedingungen verbieten aber ausdrücklich Crawler, Scraper, Data-Mining-Tools und Automatisierung, ausser offiziellen Werkzeugen.

## Entscheid

Es gibt keinen Adapter für diese Portale. Stellen von dort kommen über Job-Mails: Claude liest sie über Gmail und legt die Stellen per MCP in Stellwerk ab. Der Server hat kein Mail-Passwort. Automatisch gelesen werden nur Quellen, die es erlauben, zum Beispiel Karriereseiten von Firmen mit `robots.txt`-Erlaubnis.

## Gründe

- «Technisch möglich» ist nicht «erlaubt». Die Bedingungen gelten, auch wenn die `robots.txt` offen ist.
- Job-Mails sind für den Empfänger bestimmt. Sie zu lesen ist kein Crawling.

## Folgen

- Im Code gibt es nie eine Umgehung von Sperren: kein Wechsel des User-Agents, keine Proxys, keine Wartezeiten, die eine Begrenzung austricksen. Bei HTTP 403, HTTP 429 oder Captcha hält die Quelle an.
- Der Typ «Portal» existiert im Datenmodell, aber ohne Adapter. Eine Quelle dieses Typs wird übersprungen.
- Die Bedingungen einer Quelle sind vor jedem neuen Adapter zu prüfen. Ändern sie sich, gilt dieser Entscheid neu.

Related: [README, Regeln für den Crawler](../../README.md#regeln-für-den-crawler)
