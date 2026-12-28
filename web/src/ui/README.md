# Gemeinsame Bausteine (`web/src/ui/`)

Alle Seiten importieren aus `../../ui` (Barrel `index.ts`, lädt auch `ui.css`). Die Bausteine, Tokens (`styles/tokens.css`), die Shell (`shell/`) und der Router (`App.tsx`) gehören dem Gerüst. Seiten ändern nur ihren eigenen Ordner unter `pages/` und legen dort ihr eigenes CSS ab (Klassen mit Seitenpräfix, nur Tokens als Farben und Masse).

| Baustein | Zweck |
|---|---|
| `Button`, `ButtonLink` | `variante`: `sekundaer` (Standard), `primaer`, `gefaehrlich`. Beschriftung als Verb («Eintragen»). `ButtonLink` ist ein Router-Link im Button-Look. |
| `Toggle` | Schalter, `checked`, `onChange`, `label` (zugänglicher Name). |
| `Dialog`, `DialogAktionen` | Modal mit Fokusfalle, Escape, Klick auf Hintergrund; Fokus kehrt zurück. `offen`, `onSchliessen`, `titel`. |
| `UngespeichertWarnung` | `aktiv`, `text`. Dialog beim Verlassen der Seite mit ungespeicherten Eingaben, auch bei «Zurück» und beim Schliessen des Tabs. Braucht einen Daten-Router: in Tests `createMemoryRouter` mit `RouterProvider` (Hilfe `zeigeRouter` in `test/router.tsx`). |
| `ToastProvider`, `useToast()` | `zeige({ text, aktion: { label: 'Rückgängig', onClick } })`. Ein Toast zugleich, 8 s. Der Provider sitzt schon in `main.tsx`. |
| `Skeleton` | Ladeplatzhalter, `art`: `zeile`, `karte`, `titel`; `anzahl`. |
| `LeerZustand` | `titel`, `text`, `aktion` (nächster Schritt). |
| `FehlerZustand` | `titel` («Quellen nicht geladen»), `fehler` (aus `useApi`), `onNochmals`. Karte mit «Nochmals versuchen». Bei 403, 503, 504, 507 und ohne Netz sagt sie, was hilft; sonst der Text der API oder «Der Server hat nicht geantwortet. Es ist nichts verloren.». Mit `ganzeSeite` (Fehler betrifft die ganze Seite) erscheint dafür die Fehlerseite mit Gleis. |
| `Fehlerseite` | Ganze Seite mit Gleis (404, Fenster zu schmal), `code`, `titel`, `text`, `gleis`, `aktionen`, `rolle`, `fokus`, `eingebettet` (h2 statt h1). |
| `FehlerAnsicht`, `fehlerArt(fehler)`, `fehlerMeldung(fehler)` | Fehlerseiten 403, 500, 503, 504, 507, «kein Netz», «Start» aus dem Design (`FEHLERARTEN`). `fehlerArt` ordnet `ApiFehler` zu: 403, 503, 502/504 (als 504), 507, 5xx (als 500); status 0 nur ohne Netz (`navigator.onLine`). 404 und andere 4xx kennt jede Seite selbst. `fehlerMeldung` ist der eine Satz für Toasts und Formulare. «Kein Netz» lädt beim Ereignis `online` neu, 503 und Start sobald `/health` ok ist. `StartPruefung` (Shell) zeigt beim Öffnen die Seite, wenn `/health` nicht ok ist. |
| `StatusChip`, `STATUS_NAMEN`, `STATUS_ALLE` | Die 8 Status mit deutschen Namen. |
| `MatchAnzeige` | «91 %»; bei `null` «noch nicht bewertet», nie eine erfundene Zahl. |
| `Feld`, `TextFeld`, `TextBereich` | Label, Hinweis, Fehlertext, mit `aria-describedby` und `aria-invalid` verknüpft. `labelVersteckt` blendet das Label nur für Bildschirmleser aus. Eigene `aria-describedby` werden mit dem Fehler zusammengeführt. |
| `SuchFeld` | `label`, `value`, `onChange(text)` (Text, nicht Ereignis). Lupe, Löschen-Knopf, Escape leert. `type="search"` mit abgeschaltetem Browser-Kreuz. |
| `Auswahl` | Eigene Liste statt `select`: `label`, `wert`, `optionen` (`{ wert, label }`), `onChange(wert)`, dazu `name` (verstecktes Feld fürs Formular), `hinweis`, `fehler`, `disabled`, `platzhalter`. Combobox/Listbox nach WAI-ARIA, Fokus bleibt auf dem Knopf. Tasten: Pfeile, Pos1/Ende, Bild auf/ab, Enter, Leertaste, Escape, Tab übernimmt, Tippen springt. Öffnet nach oben, wenn unten kein Platz ist. In Tests: `nutzer.click(getByRole('combobox', { name }))`, dann `click(getByRole('option', { name }))` (Hilfe `waehle` in `test/auswahl.ts`). |
| `Regler` | Schieberegler: `label` (Name), `wert`, `min`, `max`, `schritt`, `onChange(zahl)`, dazu `anzeige` («18 km», sichtbar links) und `wertText` (für Bildschirmleser). Echtes `input type="range"`, Tastatur (Pfeile, Pos1/Ende, Bild auf/ab) kommt vom Browser. Akzent-Füllung über die CSS-Variable `--anteil`, die der Baustein per CSSOM setzt (`style.setProperty` ist unter `style-src 'self'` erlaubt, das style-Attribut nicht). In Tests: `fireEvent.change(getByRole('slider', { name }), { target: { value: '20' } })`. |
| `UhrzeitFeld`, `istUhrzeit`, `uhrzeitMaske` | Feld für HH:MM ohne `type="time"`: `label`, `value` (auch unvollständig), `onChange(text)`. Die Maske setzt den Doppelpunkt, der Fehler erscheint bei fünf Zeichen oder beim Verlassen. Vor dem Speichern mit `istUhrzeit(value)` prüfen (00:00 bis 23:59). Sonst wie `TextFeld`. |
| `DatumFeld` | Feld für TT.MM.JJJJ ohne `type="date"`: `label`, `value` (auch unvollständig), `onChange(text)`. Der Fehler erscheint beim Verlassen. Mit `chZuIso(value)` lesen (`null` = ungültig, leer bleibt leer), `isoZuCH` für den Rückweg. |
| `VersandAnzeige`, `versandText`, `VERSAND_NAMEN` | Stand des Mail-Versands als Zeichen und Text, mit Zeit bei «Geplant» und «Verschickt». Jeder Stand hat eine eigene Form. |
| `schweizerZeit`, `schweizerZeitText` | Datum und Uhrzeit immer in Schweizer Zeit, für alles, was der Server zu einer Uhrzeit auslöst. |
| `Haken` | Kontrollkästchen mit Beschriftung, `checked`, `onChange(boolean)`, `className`. Echtes `input type="checkbox"`, gezeichnet nach dem Design. |
| `Segment` | Wenige Werte zur Auswahl (echte Radiobuttons). `legendeVersteckt` für Bildschirmleser-Legende, `hinweis` und `fehler` wie bei `Feld`. |
| `datumCH`, `zeitCH`, `datumZeitCH`, `parseDatumCH`, `prozent`, `zahl` | Schweizer Format, `22.12.2026`, `2’109`. |
| `useSeitentitel('Stellen')` | Setzt den Tab-Titel. Jede Seite ruft es einmal auf. |
| Klassen `seitenkopf`, `karte` | Kopfzeile mit Titel und Aktionen; Fläche mit Radius. |

## Daten laden

```tsx
const stand = useApi((signal) => quellenListe({ signal }));
// stand.zustand: 'laden' | 'fertig' | 'fehler'; stand.daten; stand.fehler; stand.neuLaden()
```

Ändert sich etwas (`[id]`), gibt man es als zweites Argument mit: `useApi((s) => jobLesen(id, { signal: s }), [id])`. Schreibende Aufrufe (`jobAendern`, `quelleAendern` ...) sind normale `async`-Funktionen aus `../../api`; danach `stand.neuLaden()`.

## Regeln

- Nie `dangerouslySetInnerHTML`: Inserat-Texte sind fremder Inhalt (ESLint verbietet es).
- Keine Farben fest im CSS, nur `var(--...)`. Es gibt nur das dunkle Design; Kontraste prüft `styles/tokens.test.ts` (Text 4,5:1, Bedienelemente 3:1).
- Bedienelemente mindestens 44 px hoch (`var(--ziel)`), Fokus nie wegnehmen.
- Keine Inline-Styles und keine externen Dateien (CSP: `style-src 'self'`). Das gilt auch für React `style={{ ... }}`: React schreibt das als `style`-Attribut, das die CSP blockiert. Zustände gehören in Klassen oder `data-`-Attribute.
- Keine nativen Bedienelemente ausserhalb von `ui/`: ESLint verbietet `select`, `option`, `textarea` und `input` (ausser `type="file"` und `type="hidden"`). Browser-Standard sieht nicht nach Design aus. Fehlt ein Baustein (Datum, Zahl), zuerst hier einen bauen.
