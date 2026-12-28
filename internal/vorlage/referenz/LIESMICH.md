# Vorlage

Test: `python erzeugen.py beispiel/lebenslauf.json beispiel/brief_fertig.json beispiel/foto.png ausgabe`

| Datei in `beispiel/` | Bedeutung |
|---|---|
| `lebenslauf.json`, `brief.json`, `foto.png` | Genau das Format, das der Nutzer hochlädt. Alle Daten sind erfunden. |
| `brief_fertig.json` | Fertig zusammengesetzter Brief für eine Stelle. Stellwerk baut ihn aus `brief.json`, der Stelle und den Sätzen des Modells. |

Listen dürfen unterschiedlich lang sein. Leere Felder sind `""`.
Der Abschnitt `Sprachen` wird in der einspaltigen Fassung über seinen Titel gefunden.
