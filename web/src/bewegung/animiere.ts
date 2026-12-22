import { KURVE } from './tokens';
import { istReduziert } from './reduziert';

/**
 * Spielt eine Bewegung ab (Web Animations). Nur transform und opacity verwenden, wo es geht.
 *
 * - «Bewegung reduzieren» oder kein Web-Animations-API (Tests): es passiert nichts, der Endzustand
 *   steht schon im Stil des Elements. Rückgabe ist dann `null`.
 * - Die Bewegung hält keine Eingabe auf. Wer sie unterbrechen will, ruft `abbrechen`.
 * - Standard ist Kurve `KURVE` und `fill: 'none'`: nach dem Ende gilt wieder der Stil des Elements.
 */
export function animiere(el: Element, keyframes: Keyframe[], dauerMs: number, optionen: KeyframeAnimationOptions = {}): Animation | null {
  if (istReduziert() || typeof el.animate !== 'function') return null;
  return el.animate(keyframes, { duration: dauerMs, easing: KURVE, fill: 'none', ...optionen });
}

/** Bricht eine laufende Bewegung ab; das Element springt in seinen Stil zurück. Ohne Bewegung (`null`) nichts zu tun. */
export function abbrechen(a: Animation | null | undefined) {
  a?.cancel();
}

/** Läuft, bis die Bewegung fertig ist. Abbruch zählt als fertig. Ohne Bewegung sofort. */
export function fertig(a: Animation | null): Promise<void> {
  return a ? a.finished.then(() => undefined, () => undefined) : Promise.resolve();
}
