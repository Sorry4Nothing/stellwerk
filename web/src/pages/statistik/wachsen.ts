import { abbrechen, animiere } from '../../bewegung';

/** Balken wachsen 0,8 s, der erste nach 0,2 s, jeder weitere 110 ms später; die Zahlen zählen im selben Takt. */
export const WACHSEN = 800;
export const START = 200;
export const SCHRITT = 110;

/**
 * Lässt ein Element aus `von` (z. B. `scaleX(0)`) in seinen Stil wachsen. Gibt die Aufräumfunktion zurück,
 * die die Bewegung abbricht. Bei «Bewegung reduzieren» und ohne Web Animations passiert nichts.
 */
export function wachsen(el: Element | null | undefined, von: string, verzoegerung: number) {
  if (!el) return undefined;
  const lauf = animiere(el, [{ transform: von }, { transform: 'none' }], WACHSEN, { delay: verzoegerung, fill: 'backwards' });
  return () => abbrechen(lauf);
}
