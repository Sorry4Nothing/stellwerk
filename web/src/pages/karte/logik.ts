// Rechnen für die Karte: Koordinaten in Bildpunkte, Sortierung, Verteilen von Punkten. Reine Funktionen.
import type { KarteTreffer, Punkt } from '../../api';
import type { MitHerkunft } from '../stellen/herkunft';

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

/** Weitester und engster Zoom, den die Bedienung zulässt (Überblick über die Schweiz bis Ortsansicht). */
export const ZOOM_MIN = 7;
export const ZOOM_MAX = 16;
/** Die Mitte bleibt in der Schweiz (45,8 bis 47,8 Nord, 6,0 bis 10,5 Ost) plus gut ein halbes Grad Rand. */
export const MITTE_GRENZE = { sued: 45.3, nord: 48.3, west: 5.3, ost: 11.2 } as const;

const klemme = (x: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, x));

/**
 * Zoomgrenzen der Bedienung. Liegt der Ruhestand ausserhalb (kleines Fenster, 1 km Umkreis),
 * zählt er als Grenze mit, damit die Karte nie auf einen engeren Bereich springt.
 */
export const zoomGrenzen = (ruheZoom: number = ZOOM_MIN) => ({ min: Math.min(ZOOM_MIN, ruheZoom), max: Math.max(ZOOM_MAX, ruheZoom) });

/** Zoom und Mitte in die Grenzen holen. */
export function begrenzeKamera(k: Kamera, ruheZoom?: number): Kamera {
  const { min, max } = zoomGrenzen(ruheZoom);
  return { lat: klemme(k.lat, MITTE_GRENZE.sued, MITTE_GRENZE.nord), lon: klemme(k.lon, MITTE_GRENZE.west, MITTE_GRENZE.ost), zoom: klemme(k.zoom, min, max) };
}

/** Umkehrung von `weltPunkt`: der Ort zu einer Weltkoordinate in Bildpunkten. */
function ortZuWelt(x: number, y: number, zoom: number) {
  const welt = KACHEL * 2 ** zoom;
  return { lon: (x / welt) * 360 - 180, lat: (Math.atan(Math.sinh(Math.PI * (1 - (2 * y) / welt))) * 180) / Math.PI };
}

/** Der Inhalt wandert um dx, dy Bildpunkte (wie beim Ziehen), die Mitte also um das Gegenteil. */
export function verschiebe(k: Kamera, dx: number, dy: number, ruheZoom?: number): Kamera {
  const c = weltPunkt(k.lat, k.lon, k.zoom);
  return begrenzeKamera({ ...ortZuWelt(c.x - dx, c.y - dy, k.zoom), zoom: k.zoom }, ruheZoom);
}

/** Neuer Zoom, wobei der Ort unter dem Bildpunkt (bx, by) an diesem Bildpunkt bleibt (soweit die Grenzen es erlauben). */
export function zoomeUm(g: Geometrie, k: Kamera, bx: number, by: number, zoom: number, ruheZoom?: number): Kamera {
  const { min, max } = zoomGrenzen(ruheZoom);
  const z = klemme(zoom, min, max);
  const c = weltPunkt(k.lat, k.lon, k.zoom);
  const ort = ortZuWelt(c.x + bx - g.mitte.x, c.y + by - g.mitte.y, k.zoom);
  const o = weltPunkt(ort.lat, ort.lon, z);
  return begrenzeKamera({ ...ortZuWelt(o.x - (bx - g.mitte.x), o.y - (by - g.mitte.y), z), zoom: z }, ruheZoom);
}

/** Meter je Bildpunkt bei dieser Zoomstufe und diesem Breitengrad. */
export const meterProPixel = (zoom: number, lat: number) => (ERDUMFANG_M * Math.cos((lat * Math.PI) / 180)) / (KACHEL * 2 ** zoom);

const MASSSTAB_KM = [0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500];

/** Massstab: die längste runde Strecke, die höchstens `maxPx` Bildpunkte lang ist, samt ihrer Länge in Bildpunkten. */
export function massstab(k: Kamera, maxPx = 140): { km: number; px: number } {
  const mpp = meterProPixel(k.zoom, k.lat);
  const grenze = (maxPx * mpp) / 1000;
  const km = [...MASSSTAB_KM].reverse().find((s) => s <= grenze) ?? MASSSTAB_KM[0]!;
  return { km, px: (km * 1000) / mpp };
}

/** Gitterlinien im Abstand `schritt`, eine davon durch `ursprung`. Sie füllen die ganze Fläche, wohin auch die Karte geschoben ist. */
export function rasterPfad(g: { breite: number; hoehe: number }, ursprung: { x: number; y: number }, schritt: number): string {
  if (!(schritt >= 4)) return ''; // zu dicht: nur ein Grau
  const r = (x: number) => Math.round(x * 100) / 100;
  const teile: string[] = [];
  for (let x = ((ursprung.x % schritt) + schritt) % schritt; x <= g.breite; x += schritt) teile.push(`M${r(x)} 0V${g.hoehe}`);
  for (let y = ((ursprung.y % schritt) + schritt) % schritt; y <= g.hoehe; y += schritt) teile.push(`M0 ${r(y)}H${g.breite}`);
  return teile.join('');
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
/** Bis so viele Stellen liegen im Kreis; mehr füllen eine Scheibe, sonst wüchse der Kreis aus dem Bild. */
const KREIS_MAX = 12;
/** Grösster Radius einer Scheibe. shortcut: Hunderte im selben Ort überdecken sich, einzeln wählt man sie in der Liste. */
const SCHEIBE_MAX_PX = 130;
const GOLDENER_WINKEL = Math.PI * (3 - Math.sqrt(5));

/** Liegt ein Punkt (Kreis, Radius 19 samt Rand) auf dem Namen (13 px Schrift, Basislinie y)? */
function ueberdeckt(b: Beschriftung, p: { x: number; y: number }) {
  const halb = b.text.length * 3.6;
  const dx = Math.max(Math.abs(p.x - b.x) - halb, 0);
  const dy = Math.max(b.y - 12 - p.y, p.y - (b.y + 4), 0);
  return Math.hypot(dx, dy) < 19;
}

/** Stellen, die im Bild näher beieinander liegen (Bildpunkte), bilden einen Haufen. */
const HAUFEN_PX = 16;

/**
 * Punkte und Ortsnamen auf die Karte legen, so wie sie bei dieser Kamera aussehen (Vorgabe: Ruhestand).
 * Ein Haufen (Stellen im selben Ort oder dicht beieinander) wird im Kreis auseinandergelegt, ein grosser als Scheibe; wer näher
 * heranzoomt, trennt ihn. Namen, die sich mit einem schon gesetzten oder einem Punkt überdecken würden,
 * bleiben weg (die Liste nennt jeden Ort).
 */
export function verteilen(g: Geometrie, zuhause: Punkt, umkreisKm: number, treffer: readonly KarteTreffer[], kamera: Kamera = ruheKamera(g, zuhause, umkreisKm)) {
  const orte = treffer.filter((t) => t.lat !== null && t.lon !== null).map((t) => ({ t, p: projiziere(g, kamera, t.lat!, t.lon!) }));
  const gruppen: (typeof orte)[] = [];
  for (const o of orte) {
    const nahe = gruppen.filter((gr) => gr.some((m) => Math.hypot(m.p.x - o.p.x, m.p.y - o.p.y) < HAUFEN_PX));
    const ziel = nahe[0] ?? [];
    if (nahe.length === 0) gruppen.push(ziel);
    ziel.push(o);
    for (const rest of nahe.slice(1)) {
      ziel.push(...rest);
      gruppen.splice(gruppen.indexOf(rest), 1);
    }
  }
  const markierungen: Markierung[] = [];
  const beschriftungen: Beschriftung[] = [];
  const kandidaten: { text: string; x: number; unten: number; oben: number; lat: number; lon: number }[] = [];
  for (const gruppe of gruppen) {
    const n = gruppe.length;
    const mitte = { x: gruppe.reduce((s, m) => s + m.p.x, 0) / n, y: gruppe.reduce((s, m) => s + m.p.y, 0) / n };
    const scheibe = n > KREIS_MAX;
    const radius = n === 1 ? 0 : scheibe ? Math.min(SCHEIBE_MAX_PX, VERSATZ * Math.sqrt(n)) : VERSATZ * Math.max(1, n / 5);
    let oben = mitte.y;
    let unten = mitte.y;
    gruppe.forEach(({ t }, i) => {
      const winkel = -Math.PI / 2 + (scheibe ? i * GOLDENER_WINKEL : (2 * Math.PI * i) / n);
      const r = scheibe ? radius * Math.sqrt(i / n) : radius;
      const x = mitte.x + r * Math.cos(winkel);
      const y = mitte.y + r * Math.sin(winkel);
      oben = Math.min(oben, y);
      unten = Math.max(unten, y);
      markierungen.push({ treffer: t, x, y });
    });
    const erste = gruppe[0]!.t;
    const text = ortKurz(erste.ort);
    if (text) kandidaten.push({ text, x: mitte.x, unten: unten + 32, oben: oben - 24, lat: erste.lat!, lon: erste.lon! });
  }
  // Der Name steht unter dem Ort; liegt dort ein Punkt (auch aus einem anderen Ort), darüber.
  const heim = projiziere(g, kamera, zuhause.lat, zuhause.lon);
  const punkte = [heim, ...markierungen];
  for (const k of kandidaten) {
    const ort = { lat: k.lat, lon: k.lon };
    const b = [k.unten, k.oben].map((y) => ({ text: k.text, x: k.x, y, ...ort })).find((c) => !punkte.some((p) => ueberdeckt(c, p))) ?? { text: k.text, x: k.x, y: k.unten, ...ort };
    beschriftungen.push(b);
  }
  // «Zuhause» steht schon unter der Mitte: nichts darf darüber liegen.
  const gesetzt: Beschriftung[] = [{ text: 'Zuhause', x: heim.x, y: heim.y + 34, lat: zuhause.lat, lon: zuhause.lon }];
  for (const b of beschriftungen.sort((a, c) => a.y - c.y)) {
    const frei = gesetzt.every((g) => Math.abs(g.x - b.x) > (g.text.length + b.text.length) * 3.6 || Math.abs(g.y - b.y) > 15);
    if (frei && !punkte.some((p) => ueberdeckt(b, p))) gesetzt.push(b);
  }
  return { markierungen, beschriftungen: gesetzt.slice(1) };
}

/** «Match 91 Prozent» oder «Match noch nicht bewertet», für Screenreader. */
/** Was der Server seit der Herkunft in der Liste zusätzlich schickt; bei einem älteren Server fehlt es. */
export type Treffer = MitHerkunft<KarteTreffer> & {
  ist_vermittler?: boolean;
  /** Leer: der Inserat-Text ist da. */
  text_suche?: '' | 'laeuft' | 'nicht_gefunden';
};

/** Satz bei einer Stelle ohne Match, mit dem Grund, wenn er bekannt ist. Bewertet wird nur, was im Status «gefunden» steht. */
export function bewertungText(t: Pick<Treffer, 'text_suche' | 'status'>): string {
  const grund = t.text_suche ? 'Inserat-Text fehlt' : t.text_suche === '' && t.status === 'gefunden' ? 'wartet auf Bewertung' : '';
  return grund ? `Noch nicht bewertet: ${grund}` : 'Noch nicht bewertet';
}

export const matchWort = (m: number | null) => (m === null ? 'Match noch nicht bewertet' : `Match ${m} Prozent`);

/** Abstand des Zeigers vom Bildpunkt `punkt` (Zuhause) in Einheiten der Zeichnung, für das Ziehen des Umkreises. */
export function abstandZuPunkt(rect: { left: number; top: number; width: number; height: number }, g: { breite: number; hoehe: number }, punkt: { x: number; y: number }, px: number, py: number) {
  const sx = rect.width > 0 ? g.breite / rect.width : 1;
  const sy = rect.height > 0 ? g.hoehe / rect.height : 1;
  return Math.hypot((px - rect.left) * sx - punkt.x, (py - rect.top) * sy - punkt.y);
}
