import { describe, expect, it } from 'vitest';
import { STANDARD, filterAusAdresse, filterInAdresse, filtern, firmen, istStandard, pensumText, sichereAdresse, type Filter } from './filter';
import { SAMMLUNG, stelle } from './testdaten';

const mit = (teil: Partial<Filter>): Filter => ({ ...STANDARD, ...teil });
const ids = (f: Filter) => filtern(SAMMLUNG, f).map((j) => j.id);

const MIT_VORBEHALT = [
  stelle({ id: 11, titel: 'Cloud Solution Engineer', match: 70, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
  stelle({ id: 12, titel: 'Systemtechniker/-in', match: 70 }),
  stelle({ id: 13, titel: 'Applikationsbetreuer/-in', match: 70 }),
  stelle({ id: 14, titel: 'Network DevOps Engineer', match: null, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
  stelle({ id: 15, titel: 'Support Engineer', match: null }),
  stelle({ id: 16, titel: 'Projektleiter/-in IT', match: 88, vorfilter: 'vorbehalt', vorfilter_grund: 'Pensum 60 %, du suchst ab 80 %' }),
];

describe('Vorbehalt', () => {
  it('zeigt Stellen mit Vorbehalt standardmässig wie «ok»', () => {
    expect(filtern(MIT_VORBEHALT, STANDARD)).toHaveLength(6);
    expect(filterAusAdresse(new URLSearchParams()).vorbehalt).toBe('zeigen');
  });

  it('«nur» zeigt nur Vorbehalte, «ausblenden» alle anderen', () => {
    expect(filtern(MIT_VORBEHALT, mit({ vorbehalt: 'nur' })).map((j) => j.id)).toEqual([16, 11, 14]);
    expect(filtern(MIT_VORBEHALT, mit({ vorbehalt: 'ausblenden' })).map((j) => j.id)).toEqual([13, 12, 15]);
  });

  it('sortiert bei gleichem Match «ok» vor «Vorbehalt», sonst zählt der Match', () => {
    // 88 vorne, dann 70: ok (Applikation, Systemtechniker) vor Vorbehalt (Cloud), dann unbewertet: ok vor Vorbehalt
    expect(filtern(MIT_VORBEHALT, STANDARD).map((j) => j.id)).toEqual([16, 13, 12, 11, 15, 14]);
  });

  it('steht in der Adresse und kommt von dort zurück; Unbekanntes fällt auf den Standard', () => {
    expect(filterInAdresse(mit({ vorbehalt: 'nur' })).get('vorbehalt')).toBe('nur');
    expect(filterAusAdresse(new URLSearchParams('vorbehalt=ausblenden')).vorbehalt).toBe('ausblenden');
    expect(filterAusAdresse(new URLSearchParams('vorbehalt=quatsch')).vorbehalt).toBe('zeigen');
    expect(istStandard(mit({ vorbehalt: 'nur' }))).toBe(false);
  });
});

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
