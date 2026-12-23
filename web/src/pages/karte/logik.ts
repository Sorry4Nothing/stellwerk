// Rechnen für die Karte: Koordinaten in Bildpunkte, Sortierung, Verteilen von Punkten. Reine Funktionen.
import type { KarteTreffer, Punkt } from '../../api';

/** Grösse der Zeichenfläche in Bildpunkten. Vor der ersten Messung (und in Tests) gilt diese Vorgabe. */
export const VORGABE_GROESSE = { breite: 1000, hoehe: 700 };

export interface Geometrie {
  breite: number;
  hoehe: number;
  mitte: { x: number; y: number };
  /** Halbmesser des Umkreisrings. Er bleibt immer gleich gross, der Massstab richtet sich nach dem Umkreis. */
  ring: number;
}

/** Die Mitte der Fläche ist das Zuhause; oben und unten bleibt Platz für die Leisten. */
export function geometrie(breite: number, hoehe: number): Geometrie {
  return { breite, hoehe, mitte: { x: breite / 2, y: hoehe / 2 }, ring: Math.max(60, Math.min(breite, hoehe) / 2 - 90) };
}

export const MIN_KM = 1;
export const MAX_KM = 100;

/** Ganze Kilometer zwischen 1 und 100. */
export const begrenzen = (km: number) => Math.min(MAX_KM, Math.max(MIN_KM, Math.round(km)));

/** Umfang der Erde am Äquator in Metern (Web-Mercator). */
const ERDUMFANG_M = 40075016.686;
/** Kantenlänge einer MapLibre-Kachel in Bildpunkten. */
const KACHEL = 512;

/**
 * Zoomstufe, bei der der Umkreisring (ringPx Bildpunkte Halbmesser) genau umkreisKm Kilometer
 * am Breitengrad lat entspricht. Karte und Zeichnung nutzen dieselbe Rechnung und decken sich deshalb.
 */
export function zoomFuerRing(lat: number, ringPx: number, umkreisKm: number): number {
  return Math.log2((ERDUMFANG_M * Math.cos((lat * Math.PI) / 180) * ringPx) / (KACHEL * umkreisKm * 1000));
}

/** Weltkoordinate in Bildpunkten bei dieser Zoomstufe, wie MapLibre sie rechnet (Web-Mercator). */
function weltPunkt(lat: number, lon: number, zoom: number) {
  const welt = KACHEL * 2 ** zoom;
  const sinus = Math.sin((lat * Math.PI) / 180);
  return { x: ((lon + 180) / 360) * welt, y: (0.5 - Math.log((1 + sinus) / (1 - sinus)) / (4 * Math.PI)) * welt };
}

/** Bildpunkt eines Ortes; das Zuhause liegt in der Mitte, Norden oben. Rechnet wie die Karte darunter (Web-Mercator). */
export function aufKarte(g: Geometrie, zuhause: Punkt, umkreisKm: number, lat: number, lon: number) {
  const zoom = zoomFuerRing(zuhause.lat, g.ring, umkreisKm);
  const ort = weltPunkt(lat, lon, zoom);
  const mitte = weltPunkt(zuhause.lat, zuhause.lon, zoom);
  return { x: g.mitte.x + ort.x - mitte.x, y: g.mitte.y + ort.y - mitte.y };
}

/** Blickpunkt der Karte: Mitte der Fläche und Zoomstufe. Eine Kamera steuert Kartenbild und Zeichnung gemeinsam. */
export interface Kamera {
  lat: number;
  lon: number;
  zoom: number;
}

/** Ruhestand: Zuhause in der Mitte, der Umkreisring genau `g.ring` Bildpunkte gross. */
export function ruheKamera(g: Geometrie, zuhause: Punkt, umkreisKm: number): Kamera {
  return { lat: zuhause.lat, lon: zuhause.lon, zoom: zoomFuerRing(zuhause.lat, g.ring, umkreisKm) };
}

/** Bildpunkt eines Ortes für diese Kamera (Web-Mercator, wie MapLibre). */
export function projiziere(g: Geometrie, k: Kamera, lat: number, lon: number) {
  const ort = weltPunkt(lat, lon, k.zoom);
  const mitte = weltPunkt(k.lat, k.lon, k.zoom);
  return { x: g.mitte.x + ort.x - mitte.x, y: g.mitte.y + ort.y - mitte.y };
}

/** Wie gross der Umkreisring bei dieser Kamera erscheint, im Verhältnis zum Ruhestand (Zoom um 1 = doppelt). */
export const ringFaktor = (k: Kamera, ruhe: Kamera) => 2 ** (k.zoom - ruhe.zoom);

/** Zwischenstand zweier Kameras; e = 0 ist `von`, e = 1 ist `nach`. */
export const mischen = (von: Kamera, nach: Kamera, e: number): Kamera => ({
  lat: von.lat + (nach.lat - von.lat) * e,
  lon: von.lon + (nach.lon - von.lon) * e,
  zoom: von.zoom + (nach.zoom - von.zoom) * e,
});

/** Wie weit die Auswahl näher heranzoomt, höchstens (Faktor 1,68 wie in der Vorschau). */
const NAH_ZOOM = 0.75;

/**
 * Kamera für eine gewählte Stelle: Mitte zwischen Zuhause und Stelle, näher herangezoomt, aber so,
 * dass beide im Bild bleiben. Ohne Stelle der Ruhestand.
 */
export function stellenKamera(g: Geometrie, zuhause: Punkt, umkreisKm: number, stelle: { lat: number; lon: number } | null): Kamera {
  const ruhe = ruheKamera(g, zuhause, umkreisKm);
  if (!stelle) return ruhe;
  const weg = projiziere(g, ruhe, stelle.lat, stelle.lon);
  const abstand = Math.hypot(weg.x - g.mitte.x, weg.y - g.mitte.y);
  const platz = 0.7 * Math.min(g.breite, g.hoehe);
  const dazu = abstand < 1 ? NAH_ZOOM : Math.min(NAH_ZOOM, Math.max(0, Math.log2(platz / abstand)));
  return { lat: (zuhause.lat + stelle.lat) / 2, lon: (zuhause.lon + stelle.lon) / 2, zoom: ruhe.zoom + dazu };
}

const SCHRITTE = [0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50];

/** Rasterweite in km: die grösste runde Zahl, die höchstens ein Drittel des Umkreises beträgt. */
export function rasterKm(umkreisKm: number): number {
  const grenze = umkreisKm / 3;
  return [...SCHRITTE].reverse().find((s) => s <= grenze) ?? SCHRITTE[0]!;
}

/** «0,2 km», «5 km» im Schweizer Format. */
export const kmText = (km: number) => `${km.toLocaleString('de-CH', { maximumFractionDigits: 1 })}\u00a0km`;

export type Sortierung = 'match' | 'naehe' | 'neu';

/** Neue Reihenfolge, das Original bleibt unverändert. Ohne Match kommt zuletzt, ohne Entfernung ebenso. */
export function sortieren(treffer: readonly KarteTreffer[], art: Sortierung): KarteTreffer[] {
  const l = [...treffer];
  switch (art) {
    case 'match':
      // Bei gleichem Match steht «ok» vor «Vorbehalt».
      return l.sort((a, b) => (b.match ?? -1) - (a.match ?? -1) || Number(a.vorfilter === 'vorbehalt') - Number(b.vorfilter === 'vorbehalt') || neuer(a, b));
    case 'naehe':
      return l.sort((a, b) => (a.distanz_km ?? Infinity) - (b.distanz_km ?? Infinity) || neuer(a, b));
    case 'neu':
      return l.sort(neuer);
  }
}
const neuer = (a: KarteTreffer, b: KarteTreffer) => b.erstmals_gesehen.localeCompare(a.erstmals_gesehen);

/** Stellen zu den Stichwörtern, dazu solche mit Vorbehalt: «IT, aber kein Stichwort» bleibt sichtbar. */
export const passtZurSuche = (t: KarteTreffer) => t.stichwort || t.vorfilter === 'vorbehalt';

export const imUmkreis = (t: KarteTreffer, umkreisKm: number) => t.distanz_km !== null && t.distanz_km <= umkreisKm;

/** Die nächste Stelle ausserhalb des Umkreises (nur solche, die zu den Stichwörtern passen). */
export function naechsteAusserhalb(treffer: readonly KarteTreffer[], umkreisKm: number): KarteTreffer | undefined {
  return treffer
    .filter((t) => passtZurSuche(t) && t.distanz_km !== null && t.distanz_km > umkreisKm)
    .sort((a, b) => a.distanz_km! - b.distanz_km!)[0];
}

export interface Markierung {
  treffer: KarteTreffer;
  x: number;
  y: number;
}
export interface Beschriftung {
  text: string;
  x: number;
  y: number;
  /** Ort, zu dem der Name gehört; die Zeichnung verschiebt ihn mit der Kamera. */
  lat: number;
  lon: number;
}

/** Erster Ort aus «Musterstadt, Beispieldorf». */
export const ortKurz = (ort: string) => (ort.split(/[,/(;]/)[0] ?? '').trim();

const VERSATZ = 17;

/** Liegt ein Punkt (Kreis, Radius 19 samt Rand) auf dem Namen (13 px Schrift, Basislinie y)? */
function ueberdeckt(b: Beschriftung, p: { x: number; y: number }) {
  const halb = b.text.length * 3.6;
  const dx = Math.max(Math.abs(p.x - b.x) - halb, 0);
  const dy = Math.max(b.y - 12 - p.y, p.y - (b.y + 4), 0);
  return Math.hypot(dx, dy) < 19;
}

/**
 * Punkte und Ortsnamen auf die Karte legen. Stellen im selben Ort liegen
 * übereinander und werden im Kreis auseinandergelegt. Namen, die sich mit einem
 * schon gesetzten oder einen Punkt überdecken würden, bleiben weg (die Liste nennt jeden Ort).
 */
export function verteilen(g: Geometrie, zuhause: Punkt, umkreisKm: number, treffer: readonly KarteTreffer[]) {
  const gruppen = new Map<string, KarteTreffer[]>();
  for (const t of treffer) {
    if (t.lat === null || t.lon === null) continue;
    const k = `${t.lat.toFixed(5)},${t.lon.toFixed(5)}`;
    gruppen.set(k, [...(gruppen.get(k) ?? []), t]);
  }
  const markierungen: Markierung[] = [];
  const beschriftungen: Beschriftung[] = [];
  const kandidaten: { text: string; x: number; unten: number; oben: number; lat: number; lon: number }[] = [];
  for (const gruppe of gruppen.values()) {
    const mitte = aufKarte(g, zuhause, umkreisKm, gruppe[0]!.lat!, gruppe[0]!.lon!);
    const n = gruppe.length;
    const radius = n === 1 ? 0 : VERSATZ * Math.max(1, n / 5);
    let oben = mitte.y;
    let unten = mitte.y;
    gruppe.forEach((t, i) => {
      const winkel = -Math.PI / 2 + (2 * Math.PI * i) / n;
      const x = mitte.x + radius * Math.cos(winkel);
      const y = mitte.y + radius * Math.sin(winkel);
      oben = Math.min(oben, y);
      unten = Math.max(unten, y);
      markierungen.push({ treffer: t, x, y });
    });
    const text = ortKurz(gruppe[0]!.ort);
    if (text) kandidaten.push({ text, x: mitte.x, unten: unten + 32, oben: oben - 24, lat: gruppe[0]!.lat!, lon: gruppe[0]!.lon! });
  }
  // Der Name steht unter dem Ort; liegt dort ein Punkt (auch aus einem anderen Ort), darüber.
  const punkte = [g.mitte, ...markierungen];
  for (const k of kandidaten) {
    const ort = { lat: k.lat, lon: k.lon };
    const b = [k.unten, k.oben].map((y) => ({ text: k.text, x: k.x, y, ...ort })).find((c) => !punkte.some((p) => ueberdeckt(c, p))) ?? { text: k.text, x: k.x, y: k.unten, ...ort };
    beschriftungen.push(b);
  }
  // «Zuhause» steht schon unter der Mitte: nichts darf darüber liegen.
  const gesetzt: Beschriftung[] = [{ text: 'Zuhause', x: g.mitte.x, y: g.mitte.y + 34, lat: zuhause.lat, lon: zuhause.lon }];
  for (const b of beschriftungen.sort((a, c) => a.y - c.y)) {
    const frei = gesetzt.every((g) => Math.abs(g.x - b.x) > (g.text.length + b.text.length) * 3.6 || Math.abs(g.y - b.y) > 15);
    if (frei && !punkte.some((p) => ueberdeckt(b, p))) gesetzt.push(b);
  }
  return { markierungen, beschriftungen: gesetzt.slice(1) };
}

/** «Match 91 Prozent» oder «Match noch nicht bewertet», für Screenreader. */
export const matchWort = (m: number | null) => (m === null ? 'Match noch nicht bewertet' : `Match ${m} Prozent`);

/** Abstand des Zeigers von der Mitte der Fläche in Bildpunkten, für das Ziehen des Umkreises. */
export function abstandZurMitte(rect: { left: number; top: number; width: number; height: number }, px: number, py: number) {
  return Math.hypot(px - (rect.left + rect.width / 2), py - (rect.top + rect.height / 2));
}
