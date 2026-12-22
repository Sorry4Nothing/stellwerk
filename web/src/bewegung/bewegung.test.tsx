import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DAUER, KURVE, KURVE_AUS, Zaehler, abbrechen, animiere, bezier, fahre, fertig, istReduziert, kurve } from '.';

const css = readFileSync(resolve(process.cwd(), 'src/styles/tokens.css'), 'utf8');
const token = (name: string) => new RegExp(`--${name}:\\s*([^;]+);`).exec(css)?.[1]?.trim();

function reduziert(an: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: an && q.includes('reduce'),
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

afterEach(() => vi.unstubAllGlobals());

describe('Tokens', () => {
  it('stehen in CSS und TypeScript gleich', () => {
    const glatt = (s: string | undefined) => s?.replace(/\s+/g, '');
    expect(glatt(token('kurve'))).toBe(glatt(KURVE));
    expect(glatt(token('kurve-aus'))).toBe(glatt(KURVE_AUS));
    for (const [name, ms] of Object.entries(DAUER)) {
      expect(token(`dauer-${name}`), `--dauer-${name}`).toBe(`${ms / 1000}s`);
    }
  });
});

describe('animiere', () => {
  it('spielt ab und nutzt die gemeinsame Kurve', () => {
    reduziert(false);
    const el = document.createElement('div');
    const animation = { cancel: vi.fn() } as unknown as Animation;
    el.animate = vi.fn(() => animation);
    expect(animiere(el, [{ opacity: 0 }, { opacity: 1 }], 400)).toBe(animation);
    expect(el.animate).toHaveBeenCalledWith(expect.any(Array), expect.objectContaining({ duration: 400, easing: KURVE }));
  });

  it('tut bei «Bewegung reduzieren» nichts: Endzustand steht sofort da', async () => {
    reduziert(true);
    const el = document.createElement('div');
    el.animate = vi.fn();
    expect(istReduziert()).toBe(true);
    expect(animiere(el, [{ opacity: 0 }, { opacity: 1 }], 400)).toBeNull();
    expect(el.animate).not.toHaveBeenCalled();
    await expect(fertig(null)).resolves.toBeUndefined();
  });

  it('lässt sich unterbrechen', async () => {
    reduziert(false);
    const el = document.createElement('div');
    const a = { cancel: vi.fn(), finished: Promise.reject(new DOMException('abgebrochen', 'AbortError')) } as unknown as Animation;
    el.animate = vi.fn(() => a);
    const lauf = animiere(el, [{ opacity: 0 }, { opacity: 1 }], 400);
    abbrechen(lauf);
    expect(a.cancel).toHaveBeenCalled();
    await expect(fertig(lauf)).resolves.toBeUndefined(); // Abbruch zählt als fertig
  });

  it('läuft ohne Web-Animations-API (jsdom) ins Leere', () => {
    reduziert(false);
    expect(animiere(document.createElement('div'), [{ opacity: 0 }, { opacity: 1 }], 400)).toBeNull();
  });
});

describe('Zaehler', () => {
  let zeit = 0;
  let naechste = 0;
  const bilder = new Map<number, FrameRequestCallback>();
  beforeEach(() => {
    zeit = 0;
    bilder.clear();
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => {
      bilder.set(++naechste, f);
      return naechste;
    });
    vi.stubGlobal('cancelAnimationFrame', (id: number) => bilder.delete(id));
  });
  /** Lässt die Uhr um `ms` weiterlaufen und zeichnet ein Bild. */
  const tick = (ms: number) => {
    zeit += ms;
    const fs = [...bilder.values()];
    bilder.clear();
    act(() => fs.forEach((f) => f(zeit)));
  };

  it('zählt hoch; Screenreader hören nur den Endwert', () => {
    reduziert(false);
    const { container } = render(<Zaehler wert={40} ab0 dauer={1000} />);
    tick(1);
    tick(500);
    const sichtbar = container.querySelector('[aria-hidden="true"]');
    expect(Number(sichtbar?.textContent)).toBeGreaterThan(0);
    expect(Number(sichtbar?.textContent)).toBeLessThan(40);
    expect(container.querySelector('.nur-screenreader')?.textContent).toBe('40');
    tick(600);
    expect(container.textContent).toBe('40');
    expect(container.querySelector('[aria-hidden]')).toBeNull();
  });

  it('zeigt bei «Bewegung reduzieren» sofort den Endwert', () => {
    reduziert(true);
    const { container, rerender } = render(<Zaehler wert={40} ab0 />);
    expect(container.textContent).toBe('40');
    rerender(<Zaehler wert={55} />);
    expect(container.textContent).toBe('55');
    expect(bilder.size).toBe(0);
  });

  it('springt ohne Animation, wenn animiert=false (stilles Nachladen)', () => {
    reduziert(false);
    const { container, rerender } = render(<Zaehler wert={5} animiert={false} />);
    rerender(<Zaehler wert={9} animiert={false} />);
    expect(container.textContent).toBe('9');
    expect(bilder.size).toBe(0);
  });

  it('startet bei neuem Ziel vom aktuellen Wert aus', () => {
    reduziert(false);
    const { container, rerender } = render(<Zaehler wert={10} dauer={1000} />);
    rerender(<Zaehler wert={100} dauer={1000} />);
    tick(1);
    tick(400);
    const mitte = Number(container.querySelector('[aria-hidden="true"]')?.textContent);
    expect(mitte).toBeGreaterThan(10);
    rerender(<Zaehler wert={20} dauer={1000} />);
    tick(1);
    tick(1100);
    expect(screen.queryByText('100')).toBeNull();
    expect(container.textContent).toBe('20');
  });
});

describe('Kurve und Fahrt', () => {
  it('rechnet die Kurve der App wie CSS', () => {
    expect(kurve(0)).toBe(0);
    expect(kurve(1)).toBe(1);
    expect(kurve(0.5)).toBeCloseTo(0.9, 1); // schnell los, weich aus
    expect(bezier(0, 0, 1, 1)(0.3)).toBeCloseTo(0.3, 3); // linear
  });

  it('springt bei «Bewegung reduzieren» sofort ans Ende', async () => {
    reduziert(true);
    const bilder: number[] = [];
    const f = fahre(1000, (e) => bilder.push(e));
    expect(bilder).toEqual([1]);
    await expect(f.fertig).resolves.toBe(true);
  });

  it('lässt sich abbrechen und meldet das', async () => {
    reduziert(false);
    vi.stubGlobal('requestAnimationFrame', () => 7);
    const cancel = vi.fn();
    vi.stubGlobal('cancelAnimationFrame', cancel);
    const f = fahre(1000, () => undefined);
    f.abbrechen();
    expect(cancel).toHaveBeenCalledWith(7);
    await expect(f.fertig).resolves.toBe(false);
  });
});
