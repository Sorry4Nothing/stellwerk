# Dossier erzeugen

`dossier.py` macht aus einer JSON-Datei und einer Word-Vorlage zwei Dokumente
(Anschreiben, Lebenslauf) und auf Wunsch PDF. Der Go-Server ruft es über
`internal/dossier` auf; von Hand geht es so:

```
pip install -r requirements.txt
python dossier.py --daten stelle.json --vorlage vorlage.docx --ziel ausgabe [--pdf]
```

Bei einem Fehler steht eine Zeile `Fehler: <Grund>` auf stderr und der Exit-Code ist 1.
Der Grund ist ein knapper Satz ohne Pfade: der Server zeigt ihn dem Nutzer.
Im Ausgabeordner liegt zuletzt `ergebnis.json` mit den Dateinamen.

## JSON

Erfundenes Beispiel. Pflicht sind `person.name`, `untertitel`, `brief` und `cv`.

```json
{
  "person": {"name": "Erika Muster"},
  "dateien": {"anschreiben": "01_Anschreiben_Muster", "lebenslauf": "02_Lebenslauf_Muster", "gesamt": "Bewerbung_Muster"},
  "untertitel": "Bewerbung als Beispielfachfrau",
  "brief": {
    "empfaenger": ["Beispiel AG", "Frau Anna Beispiel", "Hauptstrasse 1", "0000 Beispielstadt"],
    "ort_datum": "Musterdorf, 1. Januar 2030",
    "betreff": "Bewerbung als Beispielfachfrau",
    "anrede": "Guten Tag Frau Beispiel",
    "absaetze": ["Erster Absatz.", "Zweiter Absatz."],
    "gruss": "Freundliche Grüsse"
  },
  "cv": [
    {"titel": "Berufserfahrung", "eintraege": [
      ["01/2020 – heute", "Beispielfachfrau", "Muster GmbH, Musterdorf", "Beschreibung (optional)"]
    ]},
    {"titel": "Kenntnisse", "zeilen": [["Sprachen", "Deutsch, Englisch"]]}
  ],
  "farbe_ersetzen": {"AA0000": "112233"}
}
```

- `dateien`: Namen ohne Endung, alle optional (Standard: `Anschreiben`, `Lebenslauf`, `Bewerbung`).
  Erlaubt sind Buchstaben, Ziffern, Leerzeichen, `_`, `-`, `.`; nie ein Pfad.
- `eintraege`: `[Zeit, Titel, Firma, Beschreibung]`, die Beschreibung ist optional, die Firma darf `""` sein.
- `zeilen`: `[Stichwort, Text]` (z. B. für Sprachen).
- `farbe_ersetzen`: optional, tauscht Farbwerte (Hex) der Vorlage aus.

## Vorlage

Die Vorlage bringt den Kopf (Titel mit Name, Foto, Kontaktzeilen) und die
Formatierung mit. `dossier.py` findet seine Muster nach Stil und Aufbau, nicht
nach Position:

1. Absatz im Stil `Title`: der Absatz direkt darunter ist der Untertitel (wird durch `untertitel` ersetzt).
2. Alles vor der ersten Überschrift im Stil `Heading 1` bleibt unverändert (Kopf).
3. Ab der ersten Überschrift wird alles ersetzt. Als Muster dienen:
   - die erste `Heading 1`: Abschnittsüberschrift
   - die erste Zeile danach, die mit einem Tabulator beginnt und mindestens 3 Textteile hat (Zeit, Titel, `, Firma`): Eintrag; der Absatz direkt darunter: Beschreibung (im Anschreiben auch der Brieftext)
   - die erste Zeile nach der **letzten** `Heading 1`, die mit einem Tabulator beginnt und mindestens 2 Textteile hat (Stichwort, Text): Zeile unter «Kenntnisse»
4. Enthält die Fusszeile das Wort `Lebenslauf`, steht im Anschreiben dafür `Anschreiben`.

Fehlt ein Muster, bricht `dossier.py` mit einer Meldung ab. Persönliche Vorlagen
gehören nicht ins Repo (`*.docx` ist ignoriert).

## PDF

Mit `--pdf` wandelt LibreOffice (`soffice`, oder Pfad in `SOFFICE`) beide Dokumente um und
fügt sie zu `<gesamt>.pdf` zusammen. Anschreiben und Lebenslauf müssen je **eine Seite** lang
sein, sonst bricht das Skript mit Exit-Code 1 ab.

Die Vorlage nutzt Calibri. Für gleiche Seitenumbrüche überall die metrikgleiche Schrift
Carlito installieren (`fonts-crosextra-carlito`); Fontconfig ersetzt Calibri dann selbst.
Auf Debian/Ubuntu: `apt-get install libreoffice-writer fonts-crosextra-carlito`.

## Tests

```
pip install -r requirements.txt pytest
pytest dossier
```

Die Tests bauen eine erfundene Vorlage zur Laufzeit. Die PDF-Tests werden ohne LibreOffice übersprungen.
