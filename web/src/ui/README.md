# Gemeinsame Bausteine (`web/src/ui/`)

Alle Seiten importieren aus `../../ui` (Barrel `index.ts`, lädt auch `ui.css`). Die Bausteine, Tokens (`styles/tokens.css`), die Shell (`shell/`) und der Router (`App.tsx`) gehören dem Gerüst. Seiten ändern nur ihren eigenen Ordner unter `pages/` und legen dort ihr eigenes CSS ab (Klassen mit Seitenpräfix, nur Tokens als Farben und Masse).

| Baustein | Zweck |
|---|---|
| `Button`, `ButtonLink` | `variante`: `sekundaer` (Standard), `primaer`, `gefaehrlich`. Beschriftung als Verb («Eintragen»). `ButtonLink` ist ein Router-Link im Button-Look. |
| `Toggle` | Schalter, `checked`, `onChange`, `label` (zugänglicher Name). |
| `Dialog`, `DialogAktionen` | Modal mit Fokusfalle, Escape, Klick auf Hintergrund; Fokus kehrt zurück. `offen`, `onSchliessen`, `titel`. |
| `ToastProvider`, `useToast()` | `zeige({ text, aktion: { label: 'Rückgängig', onClick } })`. Ein Toast zugleich, 8 s. Der Provider sitzt schon in `main.tsx`. |
| `Skeleton` | Ladeplatzhalter, `art`: `zeile`, `karte`, `titel`; `anzahl`. |
| `LeerZustand` | `titel`, `text`, `aktion` (nächster Schritt). |
| `FehlerZustand` | `titel` («Quellen nicht geladen»), `fehler` (aus `useApi`), `onNochmals`. Zeigt «Der Server hat nicht geantwortet. Es ist nichts verloren.» oder den Text der API. |
| `Fehlerseite` | Ganze Seite mit Gleis (404, 500), `code`, `titel`, `text`, `gleis`, `aktionen`. |
| `StatusChip`, `STATUS_NAMEN`, `STATUS_ALLE` | Die 8 Status mit deutschen Namen. |
| `MatchAnzeige` | «91 %»; bei `null` «noch nicht bewertet», nie eine erfundene Zahl. |
| `Feld`, `TextFeld`, `TextBereich` | Label, Hinweis, Fehlertext, mit `aria-describedby` und `aria-invalid` verknüpft. |
| `Segment` | Wenige Werte zur Auswahl (echte Radiobuttons). |
| `datumCH`, `zeitCH`, `datumZeitCH`, `parseDatumCH`, `prozent` | Schweizer Format, `22.12.2026`. |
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
- Keine Inline-Styles und keine externen Dateien (CSP: `style-src 'self'`).
