# 007: Nachweis der Arbeitsbemühungen ohne Automatik

Status: entschieden, Dezember 2026.

## Kontext

Wer beim RAV angemeldet ist, erfasst jede Bewerbung im Job-Room (job-room.ch). Die Angaben liegen in Stellwerk schon vor. Naheliegend wäre, sie dort selbst einzutragen.

## Entscheid

- **Stellwerk trägt nichts ein und ruft den Job-Room nicht ab.** Es zeigt die Felder in der Reihenfolge der Maske zum Kopieren. Der Mensch meldet sich an, trägt ein und hakt ab.
- **Gezählt wird nur, was belegt verschickt ist:** ein Versand mit Stand «Verschickt» in der Betriebsart `ein`, oder eine von Hand nachgetragene Bewerbung mit Datum und Form. Test und «Unklar» zählen nie. Eine Stelle, die nur auf «Beworben» steht, erscheint als Lücke.
- **Höchstens einmal.** Je Stelle gibt es eine Zeile in `nachweis`. Was als übertragen abgehakt ist, lässt sich in Datum und Form erst ändern, wenn es wieder auf offen steht. Was von Hand eingetragen ist, lässt sich in Stellwerk weder prüfen noch freigeben noch verschicken, auch wenn die Stelle wieder auf «Gefunden» steht. Zuerst muss der Eintrag im Nachweis zurückgenommen werden. Beim Zusammenführen doppelter Stellen zieht der Nachweis mit um. Haben beide eine von Hand eingetragene, geplante, laufende, verschickte oder unklare Bewerbung, bricht das Zusammenführen ab.
- **Fehlendes heisst «Fehlt».** Stellwerk rät weder Adresse noch Pensum noch Zuweisung. Bei einer von Hand verschickten Bewerbung gilt die gefundene Adresse der Stelle nicht als benutzte. Der Ort stammt aus dem Inserat und ist der Arbeitsort; ohne vierstellige PLZ gilt er als unvollständig.
- **Ändern geht nur im Dashboard.** Auf dem API-Port antworten diese Routen mit 403, Lesen ist erlaubt.

## Gründe

- Die Nutzungsbedingungen des Job-Rooms sind ohne Konto nicht auffindbar. Ohne belegte Erlaubnis gibt es keine Automatik.
- Die Anmeldung läuft über AGOV am Handy. Eine Automatik bräuchte eine fremde Sitzung.
- Falsche Angaben im Nachweis sind strafbar. Darum bestätigt der Mensch jede Bewerbung selbst.

## Folgen

- «Übertragen» heisst: der Mensch hat es abgehakt. Stellwerk prüft es nicht nach.
- Die Feldnamen stammen aus öffentlichen Anleitungen von Kantonen, Stand 2022. Ändert der Job-Room seine Maske, passt die Reihenfolge nicht mehr.
- Als Frist gilt der 5. des Folgemonats. Die rechtliche Verschiebung auf den nächsten Werktag zeigt Stellwerk nicht, weil der Job-Room am 5. übermittelt.

Related: [004 Kein Crawling von Jobportalen](004-kein-portal-crawling.md), [005 Kein Login, zwei Ports](005-kein-login-zwei-ports.md), [006 Versand nur nach Freigabe](006-versand-nach-freigabe.md)
