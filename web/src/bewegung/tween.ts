import { istReduziert } from './reduziert';
import { KURVE } from './tokens';

/** Die Kurve `cubic-bezier(x1, y1, x2, y2)` als Funktion von 0..1 nach 0..1, wie CSS sie rechnet. */
export function bezier(x1: number, y1: number, x2: number, y2: number): (t: number) => number {
  const koord = (a: number, b: number, s: number) => 3 * a * s * (1 - s) ** 2 + 3 * b * s * s * (1 - s) + s ** 3;
  const steigung = (a: number, b: number, s: number) => 3 * a * (1 - s) ** 2 + 6 * (b - a) * s * (1 - s) + 3 * (1 - b) * s * s;
  return (x) => {
    if (x <= 0) return 0;
    if (x >= 1) return 1;
    let s = x;
    for (let i = 0; i < 8; i++) {
      const fehler = koord(x1, x2, s) - x;
      const d = steigung(x1, x2, s);
      if (Math.abs(fehler) < 1e-6 || Math.abs(d) < 1e-6) break;
      s -= fehler / d;
    }
    s = Math.min(1, Math.max(0, s));
    return koord(y1, y2, s);
  };
}

const [x1, y1, x2, y2] = (/cubic-bezier\(([^)]+)\)/.exec(KURVE)?.[1] ?? '0.2,0.8,0.2,1').split(',').map(Number) as [number, number, number, number];
/** Die Kurve der App als Funktion, für Bewegungen, die das Web-Animations-API nicht kann (Kamera der Karte). */
export const kurve = bezier(x1, y1, x2, y2);

export interface Fahrt {
  /** true, wenn die Fahrt zu Ende lief; false, wenn sie abgebrochen wurde. */
  fertig: Promise<boolean>;
  abbrechen: () => void;
}

/**
 * Lässt `bild(e)` von e = 0 bis 1 laufen (e ist schon mit der Kurve geglättet) und hält keine Eingabe auf.
 * «Bewegung reduzieren»: sofort `bild(1)`, ohne Zwischenbilder.
 */
export function fahre(dauerMs: number, bild: (e: number) => void, glatt: (t: number) => number = kurve): Fahrt {
  if (istReduziert() || typeof requestAnimationFrame !== 'function') {
    bild(1);
    return { fertig: Promise.resolve(true), abbrechen: () => undefined };
  }
  let id = 0;
  let aus: (ok: boolean) => void = () => undefined;
  const fertig = new Promise<boolean>((r) => (aus = r));
  let start = 0;
  const takt = (jetzt: number) => {
    start ||= jetzt;
    const t = Math.min(1, (jetzt - start) / dauerMs);
    bild(glatt(t));
    if (t < 1) id = requestAnimationFrame(takt);
    else aus(true);
  };
  id = requestAnimationFrame(takt);
  return {
    fertig,
    abbrechen: () => {
      cancelAnimationFrame(id);
      aus(false);
    },
  };
}
