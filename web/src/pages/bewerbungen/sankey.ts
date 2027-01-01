// Reine Rechenlogik des Sankey-Diagramms (ohne React).
import type { Bewerbung } from '../../api';

export type Stufe =
  | 'alle'
  | 'beworben'
  | 'gespraech'
  | 'zusage'
  | 'laeuft'
  | 'absage_gespraech'
  | 'antwort'
  | 'wartet'
  | 'absage'
  | 'dossier'
  | 'vorgemerkt';

interface StufenAngabe {
  stufe: Stufe;
  name: string;
  /** Aus welcher Stufe der Strom kommt. Jede Stufe hat genau eine: Strom und Stufe zeigen dieselben Stellen. */
  eltern: Stufe | null;
}

/** Reihenfolge von oben nach unten. Was weitergeht, steht oben: so fliessen Ströme nur abwärts und kreuzen keine Beschriftung. */
export const STUFEN: readonly StufenAngabe[] = [
  { stufe: 'alle', name: 'Alle Stellen', eltern: null },
  { stufe: 'beworben', name: 'Beworben', eltern: 'alle' },
  { stufe: 'gespraech', name: 'Gespräch', eltern: 'beworben' },
  { stufe: 'zusage', name: 'Zusage', eltern: 'gespraech' },
  { stufe: 'laeuft', name: 'Läuft noch', eltern: 'gespraech' },
  { stufe: 'absage_gespraech', name: 'Absage nach Gespräch', eltern: 'gespraech' },
  { stufe: 'antwort', name: 'Antwort erhalten', eltern: 'beworben' },
  { stufe: 'wartet', name: 'Wartet auf Antwort', eltern: 'beworben' },
  { stufe: 'absage', name: 'Absage', eltern: 'beworben' },
  { stufe: 'dossier', name: 'Dossier bereit', eltern: 'alle' },
  { stufe: 'vorgemerkt', name: 'Vorgemerkt', eltern: 'alle' },
];

const angabe = (s: Stufe) => STUFEN.find((x) => x.stufe === s)!;
export const stufenName = (s: Stufe) => angabe(s).name;

/** Wo eine Stelle gerade steht: das Ende ihres Stroms. Eine Zusage zählt wie in der Statistik immer als Gespräch. */
export function endstufe(b: Bewerbung): Stufe {
  switch (b.status) {
    case 'gefunden':
      return 'vorgemerkt';
    case 'dossier_bereit':
      return 'dossier';
    case 'beworben':
      return 'wartet';
    case 'gespraech':
      return 'laeuft';
    case 'antwort':
    case 'zusage':
      return b.status;
    default:
      return b.gespraech_gehabt ? 'absage_gespraech' : 'absage';
  }
}

/** Liegt `s` in `stufe` oder in einem Strom, der aus ihr kommt? */
export function gehoertZu(s: Stufe, stufe: Stufe): boolean {
  for (let x: Stufe | null = s; x !== null; x = angabe(x).eltern) if (x === stufe) return true;
  return false;
}

export const inStufe = (liste: readonly Bewerbung[], stufe: Stufe) => liste.filter((b) => gehoertZu(endstufe(b), stufe));

/** Masse in Pixel. Die Beschriftung steht über dem Balken und ist ein Knopf. */
export const KOPF = 28;
export const BALKEN = 12;
const LUFT = 12;
const LETZTE_SPALTE = 200; // Platz für «Absage nach Gespräch»

export interface Knoten extends StufenAngabe {
  anzahl: number;
  x: number;
  /** Oberkante des Balkens */
  y: number;
  hoehe: number;
  /** Platz für die Beschriftung */
  breite: number;
}

export interface Strom {
  nach: Stufe;
  d: string;
}

/** Jede Stufe bekommt ein eigenes Band, in dem auch alles liegt, was aus ihr fliesst. Leere Stufen fehlen. */
export function anordnen(liste: readonly Bewerbung[], breite: number): { knoten: Knoten[]; stroeme: Strom[]; hoehe: number } {
  // Pixel je Stelle: wenige Stellen werden nicht klobig, eine einzelne bleibt auch bei vielen sichtbar.
  const jeStelle = Math.max(2, Math.min(20, 200 / liste.length));
  const schritt = (breite - LETZTE_SPALTE) / 3;
  const knoten: Knoten[] = [];
  const stroeme: Strom[] = [];

  function setze(s: StufenAngabe, anzahl: number, spalte: number, oben: number): number {
    const x = spalte * schritt;
    const y = oben + KOPF;
    const hoehe = anzahl * jeStelle;
    knoten.push({ ...s, anzahl, x, y, hoehe, breite: spalte === 3 ? LETZTE_SPALTE : schritt - LUFT });
    let unten = oben;
    let quelle = y;
    for (const kind of STUFEN.filter((k) => k.eltern === s.stufe)) {
      const n = inStufe(liste, kind.stufe).length;
      if (n === 0) continue;
      const dicke = n * jeStelle;
      const [x0, x1, ziel] = [x + BALKEN, x + schritt, unten + KOPF];
      const m = (x0 + x1) / 2;
      stroeme.push({
        nach: kind.stufe,
        d: `M${x0},${quelle}C${m},${quelle} ${m},${ziel} ${x1},${ziel}V${ziel + dicke}C${m},${ziel + dicke} ${m},${quelle + dicke} ${x0},${quelle + dicke}Z`,
      });
      quelle += dicke;
      unten += setze(kind, n, spalte + 1, unten);
    }
    return Math.max(KOPF + hoehe + LUFT, unten - oben);
  }

  const hoehe = setze(STUFEN[0]!, liste.length, 0, 0);
  return { knoten, stroeme, hoehe };
}
