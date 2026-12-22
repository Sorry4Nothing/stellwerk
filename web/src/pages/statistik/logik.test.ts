import { describe, expect, it } from 'vitest';
import {
  anzahlVon,
  balkenBreite,
  beschriftet,
  dauerHinweis,
  datumVoll,
  monatKurz,
  monatMitJahr,
  monatsName,
  prozentText,
  dauerTitel,
  dauerWert,
  wochenKurz,
  zeitraumOptionen,
} from './logik';

describe('Formate', () => {
  it('zeigt Anzahl und Prozent, ohne Grundgesamtheit einen Strich statt 0 %', () => {
    expect(anzahlVon({ anzahl: 14, von: 24 })).toBe('14 von 24');
    expect(prozentText({ prozent: 58 })).toBe('58\u00a0%');
    expect(prozentText({ prozent: 0 })).toBe('0\u00a0%');
    expect(prozentText({ prozent: null })).toBe('–');
    expect(balkenBreite({ anzahl: 6, von: 24 })).toBe(25);
    expect(balkenBreite({ anzahl: 0, von: 0 })).toBe(0);
  });

  it('schreibt die Antwortdauer in Einzahl, Mehrzahl und mit Komma, nie «0 Tagen»', () => {
    expect(dauerWert(1)).toBe('1 Tag');
    expect(dauerWert(7)).toBe('7 Tagen');
    expect(dauerWert(6.5)).toBe('6,5 Tagen');
    expect(dauerWert(0)).toBe('am selben Tag');
    expect(dauerTitel(7)).toBe('Antwort kommt nach');
    expect(dauerTitel(0)).toBe('Antwort kommt');
  });

  it('bietet den laufenden Monat beim Namen und «Alles» an', () => {
    expect(zeitraumOptionen(new Date(2026, 11, 22)).map((o) => [o.wert, o.label])).toEqual([['monat', 'Dezember'], ['alle', 'Alles']]);
    expect(zeitraumOptionen(new Date(2027, 2, 1))[0]?.label).toBe('März');
  });

  it('erklärt die Spannweite der Antwortdauer oder warum es keine gibt', () => {
    const d = (anzahl: number, min: number | null, max: number | null) => ({ anzahl, median_tage: null, min_tage: min, max_tage: max });
    expect(dauerHinweis(d(0, null, null))).toBe('noch keine Antwort');
    expect(dauerHinweis(d(1, 4, 4))).toBe('bisher eine Antwort');
    expect(dauerHinweis(d(3, 4, 4))).toBe('alle nach 4 Tagen');
    expect(dauerHinweis(d(2, 1, 1))).toBe('alle nach 1 Tag');
    expect(dauerHinweis(d(14, 2, 16))).toBe('zwischen 2 und 16 Tagen');
  });

  it('liest Kalendertage ohne Zeitzone', () => {
    expect(wochenKurz('2027-03-22')).toBe('22.3.');
    expect(datumVoll('2026-12-05')).toBe('05.12.2026');
    expect(monatsName('2027-03')).toBe('März');
    expect(monatMitJahr('2026-10-01')).toBe('Oktober 2026');
    expect(monatKurz('2026-03-01')).toBe('März');
    expect(monatKurz('2026-02-01')).toBe('Feb.');
    expect(monatKurz('2026-05-01')).toBe('Mai');
    expect(monatKurz('2026-06-01')).toBe('Juni');
  });

  it('beschriftet die neueste Achsenstelle immer', () => {
    for (const n of [1, 4, 6, 7, 12, 13, 14]) expect(beschriftet(n - 1, n)).toBe(true);
    expect([0, 1, 2, 3].map((i) => beschriftet(i, 4))).toEqual([true, true, true, true]);
    expect([...Array(14).keys()].filter((i) => beschriftet(i, 14))).toEqual([1, 4, 7, 10, 13]);
  });
});
