# 002: SQLite

Status: entschieden, Dezember 2026.

## Kontext

Stellwerk speichert Stellen, Quellen, Läufe, Verlauf und Dossiers. Es gibt einen Benutzer und einen schreibenden Prozess. Der Dienst soll auf einem Heimserver ohne Betreuung laufen.

## Entscheid

Die Daten liegen in einer SQLite-Datei auf einem Docker-Volume (`./data`). Der Treiber ist `modernc.org/sqlite` (reines Go, ohne CGO). Das Schema wird beim Start über eingebettete Migrationen angelegt oder nachgeführt.

## Gründe

- Kein zweiter Dienst, der laufen, gesichert und aktualisiert werden muss.
- Das Programm öffnet eine einzige Verbindung; SQLite schreibt ohnehin nur einmal gleichzeitig.
- Sicherung ist eine Datei. Das Programm schreibt täglich um 03:30 mit `VACUUM INTO` eine konsistente Kopie nach `backup/` und behält die letzten 14.

## Folgen

- Es darf nur ein Stellwerk-Prozess auf die Datei schreiben. Mehrere Instanzen sind nicht vorgesehen.
- Der Ordner `data/` muss für den Container beschreibbar sein und existieren, bevor das Programm startet.
- Kämen mehrere Nutzer dazu, müsste die Datenbank neu bewertet werden. Dafür gibt es keinen Plan.

Related: [001 Warum Go](001-warum-go.md), [Installation](../installation.md)
