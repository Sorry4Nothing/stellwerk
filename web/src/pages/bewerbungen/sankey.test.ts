import { describe, expect, it } from 'vitest';
import { KOPF, anordnen, inStufe, type Stufe } from './sankey';
import { bewerbung } from './testdaten';

const LISTE = [
  bewerbung(1, { status: 'gefunden' }),
  bewerbung(2, { status: 'dossier_bereit' }),
  bewerbung(3),
  bewerbung(4, { status: 'antwort' }),
  bewerbung(5, { status: 'absage' }),
  bewerbung(6, { status: 'absage', gespraech_gehabt: true }),
  bewerbung(7, { status: 'gespraech', gespraech_gehabt: true }),
  bewerbung(8, { status: 'zusage' }), // direkt zugesagt: zählt trotzdem als Gespräch
];
const ids = (s: Stufe) => inStufe(LISTE, s).map((b) => b.id);

describe('Stufen', () => {
  it('ordnet jede Stelle ihrem Weg zu, eine Absage nach dem Gespräch bleibt beim Gespräch', () => {
    expect(ids('alle')).toHaveLength(8);
    expect(ids('vorgemerkt')).toEqual([1]);
    expect(ids('dossier')).toEqual([2]);
    expect(ids('beworben')).toEqual([3, 4, 5, 6, 7, 8]);
    expect(ids('wartet')).toEqual([3]);
    expect(ids('absage')).toEqual([5]);
    expect(ids('gespraech')).toEqual([6, 7, 8]);
    expect(ids('absage_gespraech')).toEqual([6]);
  });
});

describe('Anordnung', () => {
  it('zeichnet je Stufe ausser der ersten einen Strom, Balken so hoch wie ihre Stellen', () => {
    const { knoten, stroeme } = anordnen(LISTE, 1000);
    expect(stroeme.map((s) => s.nach)).toEqual(knoten.slice(1).map((k) => k.stufe));
    const jeStelle = knoten[0]!.hoehe / 8;
    for (const k of knoten) expect(k.hoehe).toBeCloseTo(k.anzahl * jeStelle);
    for (const k of knoten.filter((x) => x.stufe === 'alle' || x.stufe === 'beworben' || x.stufe === 'gespraech')) {
      const kinder = knoten.filter((x) => x.eltern === k.stufe);
      expect(kinder.reduce((n, x) => n + x.anzahl, 0)).toBe(k.anzahl);
    }
  });

  it('lässt leere Stufen weg', () => {
    expect(anordnen([bewerbung(1)], 1000).knoten.map((k) => k.stufe)).toEqual(['alle', 'beworben', 'wartet']);
  });

  it('überlappt keine Stufen derselben Spalte und bleibt in der Fläche, auch bei vielen Stellen', () => {
    for (const mal of [1, 60]) {
      const { knoten, hoehe } = anordnen(Array.from({ length: mal }, () => LISTE).flat(), 800);
      for (const a of knoten) {
        expect(a.x + a.breite).toBeLessThanOrEqual(800);
        expect(a.y + a.hoehe).toBeLessThanOrEqual(hoehe);
        for (const b of knoten) if (a !== b && a.x === b.x && a.y < b.y) expect(b.y - KOPF).toBeGreaterThanOrEqual(a.y + a.hoehe);
      }
    }
  });
});
