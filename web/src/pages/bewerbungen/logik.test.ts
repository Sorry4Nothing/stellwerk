import { describe, expect, it } from 'vitest';
import { achse, balken, jetztDran, nachfassenTage, patchFuerStatus, statusZeile, tageSeit, terminKurz } from './logik';
import { JETZT, bewerbung } from './testdaten';

describe('Nachfassen', () => {
  it('rechnet volle Tage seit der Bewerbung', () => {
    expect(tageSeit('2026-12-10T12:00:00Z', JETZT)).toBe(12);
    expect(tageSeit('2026-12-12T13:00:00Z', JETZT)).toBe(9);
    expect(tageSeit(null, JETZT)).toBeNull();
  });

  it('wird ab dem zehnten Tag fällig, nicht früher', () => {
    expect(nachfassenTage(bewerbung(1, { beworben_am: '2026-12-12T12:00:00Z' }), JETZT)).toBe(10);
    expect(nachfassenTage(bewerbung(1, { beworben_am: '2026-12-12T13:00:00Z' }), JETZT)).toBeNull();
  });

  it('entfällt bei Antwort oder anderem Status', () => {
    expect(nachfassenTage(bewerbung(1, { antwort_am: '2026-12-15T12:00:00Z' }), JETZT)).toBeNull();
    expect(nachfassenTage(bewerbung(1, { status: 'gespraech' }), JETZT)).toBeNull();
    expect(nachfassenTage(bewerbung(1, { status: 'dossier_bereit', beworben_am: null }), JETZT)).toBeNull();
  });
});

describe('Jetzt dran', () => {
  it('sammelt Nachfassen, bereite Dossiers und anstehende Gespräche', () => {
    const liste = [
      bewerbung(1, { firma: 'Seewarte Energie AG' }),
      bewerbung(2, { status: 'dossier_bereit', beworben_am: null }),
      bewerbung(3, { status: 'gespraech', gespraech_am: '2026-12-28T13:00:00Z' }),
      bewerbung(4, { status: 'gespraech', gespraech_am: '2026-12-15T13:00:00Z' }), // vorbei
      bewerbung(5, { beworben_am: '2026-12-20T12:00:00Z' }), // erst 2 Tage
    ];
    const dran = jetztDran(liste, JETZT);
    expect(dran.nachfassen.map((n) => [n.b.id, n.tage])).toEqual([[1, 12]]);
    expect(dran.dossiers.map((b) => b.id)).toEqual([2]);
    expect(dran.gespraeche.map((b) => b.id)).toEqual([3]);
  });

  it('zeigt ein Gespräch ohne Termin zuletzt, weil Claude ihn noch nachträgt', () => {
    const dran = jetztDran(
      [bewerbung(1, { status: 'gespraech', gespraech_am: null }), bewerbung(2, { status: 'gespraech', gespraech_am: '2026-12-30T10:00:00Z' })],
      JETZT,
    );
    expect(dran.gespraeche.map((b) => b.id)).toEqual([2, 1]);
    expect(statusZeile(bewerbung(1, { status: 'gespraech', gespraech_am: null }), JETZT).text).toBe('Termin folgt');
  });

  it('sortiert Gespräche nach Termin und Nachfassen nach Dauer', () => {
    const dran = jetztDran(
      [
        bewerbung(1, { status: 'gespraech', gespraech_am: '2026-12-30T10:00:00Z' }),
        bewerbung(2, { status: 'gespraech', gespraech_am: '2026-12-23T10:00:00Z' }),
        bewerbung(3, { beworben_am: '2026-12-11T12:00:00Z' }),
        bewerbung(4, { beworben_am: '2026-12-05T12:00:00Z' }),
      ],
      JETZT,
    );
    expect(dran.gespraeche.map((b) => b.id)).toEqual([2, 1]);
    expect(dran.nachfassen.map((n) => n.b.id)).toEqual([4, 3]);
  });
});

describe('Statuszeile', () => {
  it('nennt Tage ohne Antwort und den Termin', () => {
    expect(statusZeile(bewerbung(1), JETZT)).toEqual({ text: '12 Tage ohne Antwort', ton: 'dran' });
    expect(statusZeile(bewerbung(1, { beworben_am: '2026-12-20T12:00:00Z' }), JETZT).text).toBe('Wartet auf Antwort');
    expect(terminKurz('2026-12-28T13:00:00Z')).toMatch(/^Mo 28\.12\., \d\d:\d\d$/);
  });
});

describe('Statuswechsel per Klick', () => {
  it('beworben und Rückschritte brauchen nur den Status (die API setzt das Bewerbungsdatum selbst)', () => {
    expect(patchFuerStatus('beworben', bewerbung(1, { status: 'dossier_bereit', beworben_am: null }), JETZT)).toEqual({ status: 'beworben' });
    expect(patchFuerStatus('dossier_bereit', bewerbung(1), JETZT)).toEqual({ status: 'dossier_bereit' });
  });

  it('Antwort, Gespräch, Zusage und Absage setzen das Antwortdatum auf jetzt, wenn noch keines da ist', () => {
    for (const ziel of ['antwort', 'gespraech', 'zusage', 'absage'] as const) {
      expect(patchFuerStatus(ziel, bewerbung(1), JETZT)).toEqual({ status: ziel, antwort_am: '2026-12-22T12:00:00.000Z' });
    }
  });

  it('lässt ein vorhandenes Antwortdatum stehen und erfindet keinen Gesprächstermin', () => {
    const p = patchFuerStatus('gespraech', bewerbung(1, { antwort_am: '2026-12-15T12:00:00Z' }), JETZT);
    expect(p).toEqual({ status: 'gespraech' });
    expect(p).not.toHaveProperty('gespraech_am');
  });
});

describe('Zeitachse', () => {
  it('beworben ohne Antwort nach 12 Tagen: Dossier, Warten bis zum 10. Tag, dann «du bist dran»', () => {
    const bs = balken(bewerbung(1), JETZT);
    expect(bs.map((b) => b.art)).toEqual(['dossier', 'wartet', 'dran']);
    expect(bs[1]!.bis).toBe(bs[2]!.von);
    expect(bs[2]!.bis).toBe(JETZT.getTime());
  });

  it('Dossier bereit ist ein einzelner Balken «du bist dran»', () => {
    expect(balken(bewerbung(1, { status: 'dossier_bereit', beworben_am: null }), JETZT).map((b) => b.art)).toEqual(['dran']);
  });

  it('Gespräch ergibt einen grünen Balken bis zum Termin', () => {
    const bs = balken(bewerbung(1, { status: 'gespraech', antwort_am: '2026-12-17T12:00:00Z', gespraech_am: '2026-12-28T13:00:00Z' }), JETZT);
    expect(bs.map((b) => b.art)).toEqual(['dossier', 'wartet', 'gespraech']);
  });

  it('Achse umfasst alle Balken, heute und Wochenmarken', () => {
    const bs = balken(bewerbung(1), JETZT);
    const a = achse([bs], JETZT);
    expect(a.von).toBeLessThanOrEqual(bs[0]!.von);
    expect(a.bis).toBeGreaterThan(JETZT.getTime());
    expect(a.ticks.length).toBeGreaterThan(2);
  });
});
