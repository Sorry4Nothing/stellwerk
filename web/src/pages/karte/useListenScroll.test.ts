import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ganzSichtbar, scrollLage, useListenScroll } from './useListenScroll';

describe('scrollLage', () => {
  it('bringt den Eintrag auf die gewünschte Höhe', () => {
    expect(scrollLage(500, 8, 100, 1000)).toEqual({ top: 592, oben: 0, unten: 0 });
    expect(scrollLage(-200, 8, 700, 1000)).toEqual({ top: 492, oben: 0, unten: 0 });
  });

  it('sagt, wie viel Platz fehlt, wenn die Liste oben oder unten zu Ende ist', () => {
    // Darüber klappt ein Eintrag von 150 px zu und die Liste steht schon fast am Anfang.
    expect(scrollLage(250, 400, 30, 1000)).toEqual({ top: 0, oben: 120, unten: 0 });
    expect(scrollLage(500, 8, 900, 1000)).toEqual({ top: 1392, oben: 0, unten: 392 });
  });
});

describe('ganzSichtbar', () => {
  const panel = { top: 0, bottom: 800 };
  it('verlangt Kopf und Ende im Panel', () => {
    expect(ganzSichtbar({ top: 0, bottom: 800.4 }, panel)).toBe(true);
    expect(ganzSichtbar({ top: 700, bottom: 900 }, panel)).toBe(false);
    expect(ganzSichtbar({ top: -20, bottom: 200 }, panel)).toBe(false);
  });
});

describe('useListenScroll', () => {
  const PANEL = 800;
  const ZEILE = 100;
  let panel: HTMLDivElement;
  let rahmen: HTMLDivElement;
  let scrollTo: ReturnType<typeof vi.fn>;
  /** Beendet das Aufklappen der Zeile. */
  let aufklappen: Map<number, () => void>;
  let inhaltGeaendert: () => void;

  const px = (name: string) => parseFloat(rahmen.style.getPropertyValue(name)) || 0;
  const inhalt = () => rahmen.children.length * ZEILE;
  const rect = (top: number, hoehe: number) => ({ top, bottom: top + hoehe, height: hoehe }) as DOMRect;

  /** jsdom kennt kein Layout: jede Zeile ist 100 hoch, das Panel 800. */
  function zeileAnhaengen(id: number, klasse = '') {
    const el = document.createElement('div');
    el.id = `liste-${id}`;
    el.className = klasse;
    el.innerHTML = '<button type="button">Kopf</button>';
    el.getBoundingClientRect = () => rect(px('--luft-oben') + [...rahmen.children].indexOf(el) * ZEILE - panel.scrollTop, ZEILE);
    const finished = new Promise<void>((fertig) => aufklappen.set(id, fertig));
    el.getAnimations = () => [{ finished } as unknown as Animation];
    rahmen.append(el);
  }

  beforeEach(() => {
    aufklappen = new Map();
    panel = document.createElement('div');
    rahmen = document.createElement('div');
    panel.append(rahmen);
    document.body.append(panel);
    panel.getBoundingClientRect = () => rect(0, PANEL);
    Object.defineProperty(panel, 'clientHeight', { value: PANEL });
    Object.defineProperty(panel, 'scrollHeight', { get: () => inhalt() + px('--luft-oben') + px('--luft-unten') });
    scrollTo = vi.fn();
    panel.scrollTo = scrollTo as unknown as typeof panel.scrollTo;
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(f: () => void) {
          inhaltGeaendert = f;
        }
        observe() {}
        disconnect() {}
      },
    );
    for (let id = 0; id < 30; id++) zeileAnhaengen(id);
  });
  afterEach(() => {
    panel.remove();
    vi.unstubAllGlobals();
  });

  function start() {
    const h = renderHook(({ gewaehlt }: { gewaehlt: number | null }) => useListenScroll(gewaehlt), { initialProps: { gewaehlt: null as number | null } });
    h.result.current.panel.current = panel;
    h.result.current.rahmen.current = rahmen;
    return {
      waehle(id: number, herkunft: 'karte' | 'maus' = 'karte') {
        h.result.current.merken(id, herkunft);
        h.rerender({ gewaehlt: id });
      },
    };
  }
  const aufgeklappt = (id: number) =>
    act(async () => {
      aufklappen.get(id)!();
      await new Promise((weiter) => setTimeout(weiter));
    });
  const taste = (key: string, ziel: Element = panel) => ziel.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));

  it('scrollt erst nach dem Aufklappen, mit dem Kopf 8 unter dem Rand', async () => {
    start().waehle(15);
    await act(async () => {
      await new Promise((weiter) => setTimeout(weiter));
    });
    expect(scrollTo).not.toHaveBeenCalled();
    await aufgeklappt(15);
    expect(scrollTo.mock.calls).toEqual([[{ top: 1492, behavior: 'smooth' }]]);
  });

  it('scrollt nur zur letzten Wahl', async () => {
    const liste = start();
    liste.waehle(15);
    liste.waehle(20);
    await aufgeklappt(15);
    expect(scrollTo).not.toHaveBeenCalled();
    await aufgeklappt(20);
    expect(scrollTo.mock.calls).toEqual([[{ top: 1992, behavior: 'smooth' }]]);
  });

  it('springt bei «Bewegung reduzieren»', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }));
    start().waehle(15);
    await aufgeklappt(15);
    expect(scrollTo.mock.calls).toEqual([[{ top: 1492, behavior: 'instant' }]]);
  });

  it.each([
    ['Mausrad', () => panel.dispatchEvent(new Event('wheel'))],
    ['Bild-ab', () => taste('PageDown')],
    ['Leertaste neben einem Knopf', () => taste(' ')],
  ])('%s bricht ab, vor dem Scrollen und während des Gleitens', async (_, eingreifen) => {
    const liste = start();
    liste.waehle(15);
    eingreifen();
    await aufgeklappt(15);
    expect(scrollTo).not.toHaveBeenCalled();

    liste.waehle(20);
    await aufgeklappt(20);
    panel.scrollTop = 300; // unterwegs
    eingreifen();
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 300, behavior: 'instant' });
    expect(scrollTo).toHaveBeenCalledTimes(2);
  });

  it.each(['Enter', ' '])('Taste «%s» auf einem Knopf bricht nicht ab', async (key) => {
    start().waehle(15);
    taste(key, rahmen.querySelector('button')!);
    await aufgeklappt(15);
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });

  it('zählt ausblendende Zeilen nicht zum Platz unter der Liste', async () => {
    for (const id of [30, 31, 32]) zeileAnhaengen(id, 'liste-eintrag-geht');
    start().waehle(29);
    await aufgeklappt(29);
    // Ohne die drei Zeilen ist die Liste 3000 hoch, für den Scrollstand 2892 braucht es 3692.
    expect(scrollTo).toHaveBeenCalledWith({ top: 2892, behavior: 'smooth' });
    expect(px('--luft-unten')).toBe(692);
  });

  it('nimmt den leeren Platz weg, wenn die Liste wächst, und lässt sie dabei stehen', async () => {
    start().waehle(29);
    await aufgeklappt(29);
    panel.scrollTop = 2892;
    panel.dispatchEvent(new Event('scrollend'));
    expect(px('--luft-unten')).toBe(692);
    for (let id = 30; id < 33; id++) zeileAnhaengen(id);
    inhaltGeaendert();
    expect(px('--luft-unten')).toBe(392);
    for (let id = 33; id < 50; id++) zeileAnhaengen(id);
    inhaltGeaendert();
    expect(px('--luft-unten')).toBe(0);
    expect(panel.scrollTop).toBe(2892);
  });
});
