import { describe, expect, it } from 'vitest';
import { ZUHAUSE, treffer } from './testdaten';
import {
  MITTE_GRENZE,
  ZOOM_MAX,
  ZOOM_MIN,
  abstandZuPunkt,
  aufKarte,
  begrenzeKamera,
  begrenzen,
  geometrie,
  imUmkreis,
  massstab,
  matchWort,
  meterProPixel,
  naechsteAusserhalb,
  ortKurz,
  passtZurSuche,
  projiziere,
  rasterPfad,
  ruheKamera,
  sortieren,
  verschiebe,
  verteilen,
  zoomFuerRing,
  zoomGrenzen,
  zoomeUm,
} from './logik';

const g = geometrie(1000, 700);

describe('Umkreis', () => {
  it('bleibt ganzzahlig zwischen 1 und 100', () => {
    expect(begrenzen(0)).toBe(1);
    expect(begrenzen(250)).toBe(100);
    expect(begrenzen(17.6)).toBe(18);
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
  it('hält auch 500 Stellen im selben Ort im Bild', () => {
    const { markierungen } = verteilen(g, ZUHAUSE, 18, Array.from({ length: 500 }, (_, i) => treffer(i + 1)));
    const ort = projiziere(g, ruheKamera(g, ZUHAUSE, 18), 47.3, 8.8);
    expect(markierungen).toHaveLength(500);
    expect(Math.max(...markierungen.map((m) => Math.hypot(m.x - ort.x, m.y - ort.y)))).toBeLessThan(135);
    expect(new Set(markierungen.map((m) => `${m.x.toFixed(1)},${m.y.toFixed(1)}`)).size).toBe(500);
  });
  it('lässt Stellen ohne Koordinaten weg', () => {
    const { markierungen } = verteilen(g, ZUHAUSE, 18, [treffer(1, { lat: null, lon: null, distanz_km: null })]);
    expect(markierungen).toHaveLength(0);
  });
  it('lässt einen Namen weg, der einen anderen überdecken würde', () => {
    const { beschriftungen } = verteilen(g, ZUHAUSE, 18, [treffer(1, { ort: 'Musterstadt' }), treffer(2, { ort: 'Musterstadtnord', lat: 47.3, lon: 8.8 + 0.0159 })]);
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

describe('Verteilen für einen Ausschnitt', () => {
  const nah = (id: number, dLon: number) => treffer(id, { lat: 47.3, lon: 8.8 + dLon });
  const abstand = (m: { x: number; y: number }[]) => Math.hypot(m[0]!.x - m[1]!.x, m[0]!.y - m[1]!.y);

  it('dicht beieinander liegende Stellen bilden einen Haufen, beim Hineinzoomen gehen sie auseinander', () => {
    const paar = [nah(1, 0), nah(2, 0.004)]; // gut 300 m
    const ruhe = ruheKamera(g, ZUHAUSE, 21);
    const weit = verteilen(g, ZUHAUSE, 21, paar, ruhe).markierungen;
    expect(abstand(weit)).toBeCloseTo(34, 0); // Haufen aus zwei Stellen: im Kreis auf Abstand
    const nahe = verteilen(g, ZUHAUSE, 21, paar, { ...ruhe, zoom: ruhe.zoom + 4 }).markierungen;
    expect(abstand(nahe)).toBeGreaterThan(50); // jede Stelle steht wieder an ihrem Ort
  });
  it('legt Namen und Zuhause für die Kamera, nicht für die Mitte der Fläche', () => {
    const k = { ...ruheKamera(g, ZUHAUSE, 21), lon: ZUHAUSE.lon + 0.05 };
    const heim = projiziere(g, k, ZUHAUSE.lat, ZUHAUSE.lon);
    expect(heim.x).toBeLessThan(g.mitte.x);
    const { beschriftungen } = verteilen(g, ZUHAUSE, 21, [treffer(1, { ort: 'Musterstadt', lat: 47.3, lon: 8.8 })], k);
    expect(beschriftungen[0]!.x).toBeCloseTo(projiziere(g, k, 47.3, 8.8).x);
  });
});

describe('Bedienung der Kamera', () => {
  const ruhe = ruheKamera(g, ZUHAUSE, 21);

  it('verschieben: Der Inhalt wandert mit dem Zeiger, die Mitte um das Gegenteil', () => {
    const k = verschiebe(ruhe, 100, -50);
    expect(k.zoom).toBe(ruhe.zoom);
    expect(k.lon).toBeLessThan(ruhe.lon); // Inhalt nach rechts: wir sehen weiter westlich
    expect(k.lat).toBeLessThan(ruhe.lat); // Inhalt nach oben: wir sehen weiter südlich
    // Das Zuhause liegt nun 100 rechts und 50 oberhalb der Mitte.
    const h = projiziere(g, k, ZUHAUSE.lat, ZUHAUSE.lon);
    expect(h.x).toBeCloseTo(g.mitte.x + 100, 3);
    expect(h.y).toBeCloseTo(g.mitte.y - 50, 3);
  });

  it('zoomen um einen Bildpunkt: der Ort unter dem Zeiger bleibt an seinem Bildpunkt', () => {
    const k = zoomeUm(g, ruhe, 720, 180, ruhe.zoom + 2.3);
    expect(k.zoom).toBeCloseTo(ruhe.zoom + 2.3, 10);
    const vorher = projiziere(g, ruhe, 47.3, 8.8); // ein Ort, den wir uns als Anker nehmen
    const anker = { lat: 47.3, lon: 8.8 };
    // Zoom um genau den Bildpunkt dieses Ortes: er darf sich nicht bewegen.
    const k2 = zoomeUm(g, ruhe, vorher.x, vorher.y, ruhe.zoom + 1.7);
    const nachher = projiziere(g, k2, anker.lat, anker.lon);
    expect(nachher.x).toBeCloseTo(vorher.x, 3);
    expect(nachher.y).toBeCloseTo(vorher.y, 3);
    // und hinaus
    const k3 = zoomeUm(g, k2, vorher.x, vorher.y, ruhe.zoom - 0.8);
    expect(projiziere(g, k3, anker.lat, anker.lon).x).toBeCloseTo(vorher.x, 3);
  });

  it('zoomen um die Mitte ändert die Mitte nicht', () => {
    const k = zoomeUm(g, ruhe, g.mitte.x, g.mitte.y, ruhe.zoom + 1);
    expect(k.lat).toBeCloseTo(ruhe.lat, 8);
    expect(k.lon).toBeCloseTo(ruhe.lon, 8);
  });

  it('Grenzen: Zoom 7 bis 16, die Mitte bleibt in der Schweiz mit Rand', () => {
    expect(zoomeUm(g, ruhe, g.mitte.x, g.mitte.y, 30).zoom).toBe(ZOOM_MAX);
    expect(zoomeUm(g, ruhe, g.mitte.x, g.mitte.y, 0).zoom).toBe(ZOOM_MIN);
    const weitWeg = verschiebe(ruhe, -1e9, 1e9);
    expect(weitWeg.lon).toBeLessThanOrEqual(MITTE_GRENZE.ost);
    expect(weitWeg.lat).toBeGreaterThanOrEqual(MITTE_GRENZE.sued);
    const anderswo = begrenzeKamera({ lat: 60, lon: -20, zoom: 3 });
    expect(anderswo).toEqual({ lat: MITTE_GRENZE.nord, lon: MITTE_GRENZE.west, zoom: ZOOM_MIN });
  });

  it('ein Ruhestand ausserhalb der Grenzen zählt als Grenze mit', () => {
    expect(zoomGrenzen(5.3)).toEqual({ min: 5.3, max: ZOOM_MAX });
    expect(zoomGrenzen(14.5)).toEqual({ min: ZOOM_MIN, max: 16 });
    expect(zoomGrenzen(17)).toEqual({ min: ZOOM_MIN, max: 17 });
    expect(begrenzeKamera({ ...ruhe, zoom: 5.5 }, 5.3).zoom).toBe(5.5);
  });
});

describe('Massstab und Raster', () => {
  it('wählt die längste runde Strecke, die in 140 Bildpunkte passt, und gibt ihre Länge', () => {
    const k = { lat: 47.2, lon: 8.5, zoom: 9.57 };
    const m = massstab(k);
    expect(m.km).toBe(5);
    expect(m.px).toBeCloseTo(5000 / meterProPixel(k.zoom, k.lat), 6);
    expect(m.px).toBeLessThanOrEqual(140);
    expect(m.px).toBeGreaterThan(55);
  });
  it('gilt bei jedem Zoom von 7 bis 16 und wird beim Hineinzoomen kürzer', () => {
    let letzte = Infinity;
    for (let z = ZOOM_MIN; z <= ZOOM_MAX; z++) {
      const m = massstab({ lat: 47.2, lon: 8.5, zoom: z });
      expect(m.px).toBeLessThanOrEqual(140);
      expect(m.px).toBeGreaterThan(50);
      expect(m.km).toBeLessThanOrEqual(letzte);
      letzte = m.km;
    }
    expect(massstab({ lat: 47.2, lon: 8.5, zoom: 16 }).km).toBe(0.1);
    expect(massstab({ lat: 47.2, lon: 8.5, zoom: 7 }).km).toBe(50);
  });
  it('Raster: Linien füllen die ganze Fläche, auch bei verschobenem Ursprung', () => {
    const d = rasterPfad({ breite: 400, hoehe: 200 }, { x: 1000, y: -30 }, 100);
    const senkrecht = [...d.matchAll(/M([\d.]+) 0V200/g)].map((m) => Number(m[1]));
    const waagerecht = [...d.matchAll(/M0 ([\d.]+)H400/g)].map((m) => Number(m[1]));
    expect(senkrecht).toEqual([0, 100, 200, 300, 400]);
    expect(waagerecht).toEqual([70, 170]);
    expect(rasterPfad({ breite: 400, hoehe: 200 }, { x: 0, y: 0 }, 2)).toBe(''); // zu dicht
  });
});

describe('Umkreis-Griff', () => {
  it('misst den Abstand vom Zuhause im Bild, nicht von der Mitte der Fläche', () => {
    const rect = { left: 10, top: 20, width: 500, height: 350 }; // halb so gross wie die Zeichnung
    const heim = { x: 600, y: 300 }; // Bildpunkt von Zuhause (die Karte ist verschoben)
    // Der Zeiger steht auf dem Zuhause: Abstand 0.
    expect(abstandZuPunkt(rect, g, heim, 10 + 300, 20 + 150)).toBeCloseTo(0);
    // 50 Bildschirmpunkte rechts davon sind 100 Einheiten der Zeichnung.
    expect(abstandZuPunkt(rect, g, heim, 10 + 350, 20 + 150)).toBeCloseTo(100);
  });
});
