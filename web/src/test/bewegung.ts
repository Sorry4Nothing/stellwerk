// Hilfen für Tests mit Bewegung: jsdom kennt weder Element.animate noch «Bewegung reduzieren».
import { vi } from 'vitest';

/** Stellt «Bewegung reduzieren» ein oder aus. */
export function reduziert(an: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: an && q.includes('reduce'),
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

/**
 * Ersetzt Element.animate durch einen Spion. Jeder Aufruf liefert eine Animation, die sofort als beendet gilt
 * und sich abbrechen lässt (`abgebrochen`). `entfernen()` stellt jsdom wieder her.
 */
export function animateSpion() {
  const spion = vi.fn<(k: Keyframe[], o?: KeyframeAnimationOptions) => Animation>(() => ({ cancel: vi.fn(), finished: Promise.resolve() }) as unknown as Animation);
  Object.defineProperty(Element.prototype, 'animate', { configurable: true, writable: true, value: spion });
  return {
    spion,
    /** Wie oft `cancel` auf irgendeiner Animation lief. */
    abgebrochen: () => spion.mock.results.filter((r) => (r.value as { cancel: ReturnType<typeof vi.fn> }).cancel.mock.calls.length > 0).length,
    entfernen: () => {
      // @ts-expect-error jsdom kennt animate nicht, wir räumen unseren Spion weg
      delete Element.prototype.animate;
    },
  };
}
