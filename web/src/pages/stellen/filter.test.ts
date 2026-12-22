import { describe, expect, it } from 'vitest';
import { STANDARD, filterAusAdresse, filterInAdresse, filtern, firmen, istStandard, pensumText, sichereAdresse, type Filter } from './filter';
import { SAMMLUNG, stelle } from './testdaten';

const mit = (teil: Partial<Filter>): Filter => ({ ...STANDARD, ...teil });
const ids = (f: Filter) => filtern(SAMMLUNG, f).map((j) => j.id);

describe('Filter', () => {
  it('zeigt standardmässig nur offene, nicht aussortierte, nicht abgelaufene Stellen', () => {
    expect(ids(STANDARD).sort()).toEqual([1, 2, 3]);
  });

  it('zeigt Aussortierte, Abgelaufene und andere Status auf Wunsch', () => {
    expect(ids(mit({ aussortierte: true, abgelaufene: true })).sort()).toEqual([1, 2, 3, 4, 5]);
    expect(ids(mit({ status: 'beworben' }))).toEqual([6]);
    expect(ids(mit({ status: 'alle', aussortierte: true, abgelaufene: true }))).toHaveLength(6);
  });

  it('filtert nach Match: «ab» schliesst unbewertete aus, «ohne» zeigt nur sie', () => {
    expect(ids(mit({ match: '80' }))).toEqual([1]);
    expect(ids(mit({ match: '50' })).sort()).toEqual([1, 3]);
    expect(ids(mit({ match: 'ohne' }))).toEqual([2]);
  });

  it('filtert nach Vermittler und Firma', () => {
    expect(ids(mit({ vermittler: 'vermittler' }))).toEqual([3]);
    expect(ids(mit({ vermittler: 'direkt' })).sort()).toEqual([1, 2]);
    expect(ids(mit({ firma: 'Seewarte Energie AG' }))).toEqual([2]);
  });

  it('filtert nach Pensum; unbekanntes Pensum fällt heraus', () => {
    expect(ids(mit({ pensum: '100', abgelaufene: true })).sort()).toEqual([1, 2, 3]);
    expect(ids(mit({ pensum: '60', abgelaufene: true })).sort()).toEqual([1, 2, 3]);
    expect(ids(mit({ pensum: '60', abgelaufene: true, firma: 'Kornfeld Logistik AG' }))).toEqual([]);
  });

  it('sucht ohne Beachtung der Gross- und Kleinschreibung in Titel, Firma, Ort und Text', () => {
    expect(ids(mit({ suche: 'SUPPORT' }))).toEqual([2]);
    expect(ids(mit({ suche: 'rietwerk' }))).toEqual([3]);
    expect(ids(mit({ suche: 'testlingen' }))).toEqual([3]);
    expect(ids(mit({ suche: 'internen anwendungen' })).sort()).toEqual([1, 2, 3]);
    expect(ids(mit({ suche: 'gibtsnicht' }))).toEqual([]);
  });

  it('sortiert nach Match mit unbewerteten am Ende, nie als 0', () => {
    expect(ids(mit({ sortierung: 'match' }))).toEqual([1, 3, 2]);
  });

  it('sortiert nach Titel und nach neuester Fundzeit', () => {
    expect(ids(mit({ sortierung: 'titel' }))).toEqual([2, 1, 3]);
    const liste = [stelle({ id: 1, erstmals_gesehen: '2026-12-01T00:00:00Z' }), stelle({ id: 2, erstmals_gesehen: '2026-12-05T00:00:00Z' })];
    expect(filtern(liste, mit({ sortierung: 'neu' })).map((j) => j.id)).toEqual([2, 1]);
  });

  it('listet jede Firma einmal', () => {
    expect(firmen([...SAMMLUNG, stelle({ id: 9 })])).toEqual([
      'Gemeinde Seematt',
      'Kornfeld Logistik AG',
      'Lindenhof Digital AG',
      'Rietwerk Maschinen AG',
      'Seewarte Energie AG',
      'Tannrain Software GmbH',
    ]);
  });
});

describe('Adresse', () => {
  it('schreibt nur Abweichungen und liest sie wieder', () => {
    expect(istStandard(STANDARD)).toBe(true);
    const f = mit({ suche: 'react', status: 'alle', vermittler: 'direkt', aussortierte: true });
    const p = filterInAdresse(f);
    expect(p.toString()).toBe('q=react&status=alle&vermittler=direkt&aussortierte=1');
    expect(filterAusAdresse(p)).toEqual(f);
  });

  it('fällt bei unbekannten Werten auf den Standard zurück', () => {
    expect(filterAusAdresse(new URLSearchParams('status=quatsch&match=999&sort=x'))).toEqual(STANDARD);
  });
});

describe('Hilfen', () => {
  it('formatiert das Pensum', () => {
    expect(pensumText({ pensum_min: 80, pensum_max: 100 })).toBe('80–100\u00a0%');
    expect(pensumText({ pensum_min: 100, pensum_max: 100 })).toBe('100\u00a0%');
    expect(pensumText({ pensum_min: 0, pensum_max: 0 })).toBe('');
  });

  it('macht nur http und https zu Links', () => {
    expect(sichereAdresse('https://beispiel.example/a')).toBe('https://beispiel.example/a');
    expect(sichereAdresse('javascript:alert(1)')).toBeNull();
    expect(sichereAdresse('data:text/html,<b>x</b>')).toBeNull();
    expect(sichereAdresse('kein link')).toBeNull();
  });
});
