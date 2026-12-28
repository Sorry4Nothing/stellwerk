import { describe, expect, it } from 'vitest';
import { chZuIso, schweizerZeit, schweizerZeitText } from '../../ui';
import { istMail, zeitLesen } from './logik';

const JETZT = new Date('2026-12-22T12:00:00Z'); // 13:00 in der Schweiz

describe('zeitLesen', () => {
  const spaeter = (datum: string, zeit: string) => zeitLesen({ art: 'spaeter', datum, zeit }, JETZT);

  it('sofort heisst beide null', () => {
    expect(zeitLesen({ art: 'sofort', datum: 'x', zeit: '' }, JETZT).zeit).toEqual({ datum: null, zeit: null });
  });
  it('liest Tag und Uhrzeit und vergleicht in Schweizer Zeit', () => {
    expect(spaeter('30.12.2026', '08:00').zeit).toEqual({ datum: '2026-12-30', zeit: '08:00' });
    expect(spaeter('22.12.2026', '13:01').zeit).toEqual({ datum: '2026-12-22', zeit: '13:01' });
    expect(spaeter('22.12.2026', '12:30').fehler).toEqual({ feld: 'zeit', text: 'Diese Uhrzeit ist schon vorbei.' });
    expect(spaeter('21.12.2026', '23:00').fehler?.feld).toBe('datum');
  });
  it('nennt fehlende und unmögliche Angaben', () => {
    expect(spaeter('', '08:00').fehler?.text).toBe('Trag ein Datum ein.');
    expect(spaeter('31.02.2027', '08:00').fehler?.text).toMatch(/Diesen Tag gibt es nicht/);
    expect(spaeter('30.12.2026', '8').fehler?.feld).toBe('zeit');
  });
});

it('schweizerZeit kennt Winter- und Sommerzeit', () => {
  expect(schweizerZeit('2026-12-30T07:00:00Z')).toEqual({ datum: '2026-12-30', zeit: '08:00' });
  expect(schweizerZeitText('2027-07-01T22:30:00Z')).toBe('02.07.2027, 00:30');
  expect(schweizerZeitText(null)).toBe('–');
  expect(chZuIso('1.2.2027')).toBe('2027-02-01');
});

it('istMail lehnt mehrere Adressen und Unvollständiges ab', () => {
  expect(istMail(' jobs@tannrain.example ')).toBe(true);
  for (const s of ['', 'jobs', 'jobs@tannrain', 'a@x.example,b@x.example', 'a@x.example b@x.example']) expect(istMail(s)).toBe(false);
});
