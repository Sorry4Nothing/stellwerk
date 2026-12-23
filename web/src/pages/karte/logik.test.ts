import { describe, expect, it } from 'vitest';
import { ZUHAUSE, treffer } from './testdaten';
import { aufKarte, begrenzen, geometrie, imUmkreis, matchWort, naechsteAusserhalb, ortKurz, passtZurSuche, rasterKm, sortieren, verteilen, zoomFuerRing } from './logik';

const g = geometrie(1000, 700);

describe('Umkreis', () => {
  it('bleibt ganzzahlig zwischen 1 und 100', () => {
    expect(begrenzen(0)).toBe(1);
    expect(begrenzen(250)).toBe(100);
    expect(begrenzen(17.6)).toBe(18);
  });
  it('Raster: höchstens ein Drittel des Umkreises, rund', () => {
    expect(rasterKm(18)).toBe(5);
    expect(rasterKm(100)).toBe(20);
    expect(rasterKm(1)).toBe(0.2);
  });
});

describe('Koordinaten auf der Karte', () => {
  it('das Zuhause liegt in der Mitte', () => {
    expect(aufKarte(g, ZUHAUSE, 18, ZUHAUSE.lat, ZUHAUSE.lon)).toEqual(g.mitte);
  });
  it('Norden ist oben, Osten rechts; am Ring ist der Umkreis erreicht', () => {
    const nord = aufKarte(g, ZUHAUSE, 18, ZUHAUSE.lat + 18 / 110.574, ZUHAUSE.lon);
    expect(nord.x).toBeCloseTo(g.mitte.x);
    expect(Math.abs(nord.y - (g.mitte.y - g.ring))).toBeLessThan(3); // Mercator dehnt nach Norden leicht: gut 1 % auf 18 km
    const ost = aufKarte(g, ZUHAUSE, 18, ZUHAUSE.lat, ZUHAUSE.lon + 0.1);
    expect(ost.x).toBeGreaterThan(g.mitte.x);
  });
  it('ein grösserer Umkreis rückt Punkte zur Mitte', () => {
    const nah = aufKarte(g, ZUHAUSE, 10, 47.3, 8.8);
    const fern = aufKarte(g, ZUHAUSE, 40, 47.3, 8.8);
    expect(Math.hypot(fern.x - g.mitte.x, fern.y - g.mitte.y)).toBeLessThan(Math.hypot(nah.x - g.mitte.x, nah.y - g.mitte.y));
  });
});

describe('Zoom der Karte', () => {
  it('rechnet die Zoomstufe aus Ring, Umkreis und Breitengrad', () => {
    // Bei 47,2° Nord: 40075016,686 · cos(47,2°) / (512 · 2^z) Meter je Bildpunkt; 2^z = 40075016,686 · cos(47,2°) · 300 / (512 · 100000) = 159,4, also z = 7,32 bei 100 km; bei 21 km 759, bei 5 km 3188.
    expect(zoomFuerRing(47.2, 300, 100)).toBeCloseTo(7.32, 1);
    expect(zoomFuerRing(47.2, 300, 21)).toBeCloseTo(9.57, 1);
    expect(zoomFuerRing(47.2, 300, 5)).toBeCloseTo(11.64, 1);
  });
  it('doppelter Umkreis heisst eine Zoomstufe weniger', () => {
    expect(zoomFuerRing(47, 300, 10) - zoomFuerRing(47, 300, 20)).toBeCloseTo(1, 10);
  });
  it('ein Ort im Abstand des Umkreises liegt auf dem Ring, auch nach Osten (Meter, nicht Grad)', () => {
    // 21 km nach Osten bei 47,2° Nord sind 21 / (111,32 · cos 47,2°) Grad Länge.
    const grad = 21 / (111.32 * Math.cos((ZUHAUSE.lat * Math.PI) / 180));
    const ost = aufKarte(g, ZUHAUSE, 21, ZUHAUSE.lat, ZUHAUSE.lon + grad);
    expect(Math.abs(ost.x - (g.mitte.x + g.ring))).toBeLessThan(1.5);
    expect(ost.y).toBeCloseTo(g.mitte.y);
  });
});

describe('Liste', () => {
  const a = treffer(1, { match: 70, distanz_km: 12 });
  const b = treffer(2, { match: 91, distanz_km: 5 });
  const c = treffer(3, { match: null, distanz_km: 3 });
  it('sortiert nach Match, ohne Match zuletzt', () => {
    expect(sortieren([a, c, b], 'match').map((t) => t.id)).toEqual([2, 1, 3]);
  });
  it('sortiert nach Nähe und nach Neuheit', () => {
    expect(sortieren([a, b, c], 'naehe').map((t) => t.id)).toEqual([3, 2, 1]);
    expect(sortieren([a, b, c], 'neu').map((t) => t.id)).toEqual([3, 2, 1]);
  });
  it('stellt bei gleichem Match «ok» vor «Vorbehalt»', () => {
    const v = treffer(8, { match: 70, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' });
    const o = treffer(9, { match: 70, vorfilter: 'ok' });
    // b (91) vorne; bei 70: die Stellen ohne Vorbehalt (neuere zuerst), dann der Vorbehalt
    expect(sortieren([v, o, b, a], 'match').map((t) => t.id)).toEqual([2, 9, 1, 8]);
  });
  it('verändert das Original nicht', () => {
    const l = [a, b, c];
    sortieren(l, 'match');
    expect(l.map((t) => t.id)).toEqual([1, 2, 3]);
  });
  it('zählt Stellen mit Vorbehalt auch ohne Stichwort zur Suche', () => {
    const t = treffer(10, { stichwort: false, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort', distanz_km: 25 });
    expect(passtZurSuche(t)).toBe(true);
    expect(passtZurSuche(treffer(11, { stichwort: false }))).toBe(false);
    expect(naechsteAusserhalb([t], 18)?.id).toBe(10);
  });
  it('nennt die nächste Stelle ausserhalb, ohne ausgeblendete', () => {
    const weit = [treffer(4, { distanz_km: 30 }), treffer(5, { distanz_km: 22 }), treffer(6, { distanz_km: 20, stichwort: false }), treffer(7, { distanz_km: null, lat: null, lon: null })];
    expect(naechsteAusserhalb(weit, 18)?.id).toBe(5);
    expect(imUmkreis(weit[3]!, 18)).toBe(false);
  });
  it('schreibt den Match nie erfunden', () => {
    expect(matchWort(null)).toBe('Match noch nicht bewertet');
    expect(matchWort(91)).toBe('Match 91 Prozent');
  });
});

describe('Verteilen', () => {
  it('Stellen im selben Ort liegen nicht übereinander, der Ortsname steht einmal', () => {
    const { markierungen, beschriftungen } = verteilen(g, ZUHAUSE, 18, [treffer(1), treffer(2), treffer(3)]);
    const punkte = new Set(markierungen.map((m) => `${Math.round(m.x)},${Math.round(m.y)}`));
    expect(punkte.size).toBe(3);
    expect(beschriftungen.map((b) => b.text)).toEqual(['Musterstadt']);
  });
  it('lässt Stellen ohne Koordinaten weg', () => {
    const { markierungen } = verteilen(g, ZUHAUSE, 18, [treffer(1, { lat: null, lon: null, distanz_km: null })]);
    expect(markierungen).toHaveLength(0);
  });
  it('lässt einen Namen weg, der einen anderen überdecken würde', () => {
    const { beschriftungen } = verteilen(g, ZUHAUSE, 18, [treffer(1, { ort: 'Musterstadt' }), treffer(2, { ort: 'Musterstadtnord', lat: 47.3001, lon: 8.8001 })]);
    expect(beschriftungen).toHaveLength(1);
  });
  it('setzt den Namen über die Punkte, wenn darunter ein Punkt eines anderen Ortes liegt', () => {
    const a = treffer(1, { ort: 'Musterstadt' });
    const { markierungen, beschriftungen } = verteilen(g, ZUHAUSE, 18, [a, treffer(2, { ort: 'Beispieldorf', lat: a.lat! - 1.8 / 110.574, lon: a.lon! })]);
    const name = beschriftungen.find((b) => b.text === 'Musterstadt');
    expect(name).toBeDefined();
    const punkt = markierungen[0]!;
    expect(name!.y).toBeLessThan(punkt.y);
  });
  it('kürzt Orte mit mehreren Namen', () => {
    expect(ortKurz('Musterstadt, Beispieldorf')).toBe('Musterstadt');
    expect(ortKurz('Beispieldorf ZH / Musterstadt')).toBe('Beispieldorf ZH');
  });
});
