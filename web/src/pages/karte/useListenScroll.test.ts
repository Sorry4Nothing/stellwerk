import { describe, expect, it } from 'vitest';
import { ganzSichtbar, scrollLage } from './useListenScroll';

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
