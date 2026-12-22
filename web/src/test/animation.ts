// Web Animations gibt es in jsdom nicht: dieser Ersatz hält jede Bewegung fest und lässt sie von Hand beenden.
import { vi } from 'vitest';

export interface Lauf {
  el: Element;
  keyframes: Keyframe[];
  optionen: KeyframeAnimationOptions;
  cancel: ReturnType<typeof vi.fn>;
  beenden: () => void;
}

export function animationErsetzen() {
  const laeufe: Lauf[] = [];
  (Element.prototype as unknown as { animate: unknown }).animate = vi.fn(function (this: Element, keyframes: Keyframe[], optionen: KeyframeAnimationOptions) {
    let fertig!: () => void;
    const finished = new Promise<void>((r) => (fertig = r));
    const cancel = vi.fn();
    laeufe.push({ el: this, keyframes, optionen, cancel, beenden: fertig });
    return { cancel, finished, playState: 'running' };
  });
  return {
    laeufe,
    aufgerufen: () => (Element.prototype.animate as unknown as ReturnType<typeof vi.fn>).mock.calls.length,
    entfernen: () => delete (Element.prototype as unknown as { animate?: unknown }).animate,
  };
}

/** «Bewegung reduzieren» an oder aus. */
export function reduziertSetzen(an: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: an && q.includes('reduce'),
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}
