// Pfade in lebenslauf.json und brief.json, ohne React. Ein Pfad heisst überall gleich wie in den Meldungen des Servers: `beruf[2].titel`.
import type { AngabenEintrag, AngabenStand } from '../../api';

export type Pfad = readonly (string | number)[];
/** Die zwei Dateien mit Text. Jede hat einen eigenen Entwurf und wird für sich gespeichert. */
export type Datei = 'lebenslauf' | 'brief';
export type Teil = 'person' | 'seite1' | 'seite2' | 'brief' | 'dateien';

export const TEILE: readonly { teil: Teil; name: string; datei?: Datei }[] = [
  { teil: 'person', name: 'Person', datei: 'lebenslauf' },
  { teil: 'seite1', name: 'Lebenslauf, Seite 1', datei: 'lebenslauf' },
  { teil: 'seite2', name: 'Lebenslauf, Seite 2', datei: 'lebenslauf' },
  { teil: 'brief', name: 'Brief', datei: 'brief' },
  { teil: 'dateien', name: 'Foto und Dateien' },
];

export const DATEI_NAMEN: Record<Datei, string> = { lebenslauf: 'Lebenslauf', brief: 'Brief' };

export function lesen(wert: unknown, pfad: Pfad): unknown {
  return pfad.reduce<unknown>((w, k) => (w as Record<string | number, unknown> | null | undefined)?.[k], wert);
}

/** Kopie mit dem neuen Wert an dieser Stelle. Was nicht auf dem Weg liegt, bleibt dasselbe Objekt. */
export function setzen<T>(wert: T, pfad: Pfad, tun: (alt: unknown) => unknown): T {
  const [k, ...rest] = pfad;
  if (k === undefined) return tun(wert) as T;
  const kopie = (Array.isArray(wert) ? [...wert] : { ...wert }) as Record<string | number, unknown>;
  kopie[k] = setzen(kopie[k], rest, tun);
  return kopie as T;
}

/** `['lebenslauf', 'beruf', 2, 'titel']` ergibt «beruf[2].titel». */
export const schluessel = (pfad: Pfad) =>
  (pfad[0] === 'lebenslauf' ? pfad.slice(1) : pfad).reduce<string>((s, k) => (typeof k === 'number' ? `${s}[${k}]` : s ? `${s}.${k}` : k), '');

export const gleich = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export const LEERER_EINTRAG: AngabenEintrag = { zeit: '', firma: '', titel: '', text: '', technik: '' };

// --- Fehler des Servers: «lebenslauf.json: beruf[2].titel fehlt · brief.json: gruss fehlt» ---

export interface FeldFehler {
  /** «beruf[2].titel», leer = keinem Feld zugeordnet */
  feld: string;
  /** Was am Feld steht: «Fehlt.» */
  text: string;
  /** Der ganze Satz mit lesbarem Ort: «Berufserfahrung 3, Titel: fehlt» */
  satz: string;
}

const NAMEN: Record<string, string> = {
  person: 'Person',
  name: 'Name',
  beruf: 'Berufserfahrung',
  schwerpunkt: 'Schwerpunkt',
  strasse: 'Strasse',
  ort: 'PLZ und Ort',
  telefon: 'Telefon',
  mail: 'E-Mail',
  web: 'Website',
  geboren: 'Geburtsdatum',
  rand_1: 'Randspalte Seite 1',
  rand_2: 'Randspalte Seite 2',
  zeilen: 'Zeile',
  projekte: 'Projekte',
  abschluss: 'Abschluss',
  ausbildung: 'Ausbildung',
  homelab_text: 'Homelab, Einleitung',
  homelab: 'Homelab',
  weitere_projekte: 'Weitere Projekte',
  freizeit: 'Freizeit',
  zeit: 'Zeit',
  firma: 'Firma',
  titel: 'Titel',
  text: 'Text',
  technik: 'Technik',
  regeln: 'Wortgrenzen',
  woerter_max: 'Ganzer Brief',
  einstieg_woerter_max: 'Einstieg',
  firmensatz_woerter_max: 'Firmensatz',
  einstieg: 'Einstieg',
  auftrag: 'Auftrag',
  muster: 'Muster',
  beispiele: 'Beispiel',
  id: 'Kurzname',
  wann: 'Passt zu',
  werdegang: 'Werdegang',
  technik_erlaubt: 'Erlaubte Technik',
  firmensatz: 'Firmensatz',
  schluss: 'Schluss',
  du: 'Du-Form',
  sie: 'Sie-Form',
  gruss: 'Gruss',
};

function lesbar(feld: string): string | null {
  if (feld === 'person.beruf') return 'Person, Beruf';
  const teile = feld.match(/[a-z][a-z0-9_]*|\[\d+\]/g) ?? [];
  let s = '';
  for (const [i, t] of teile.entries()) {
    if (t.startsWith('[') && teile[i - 1]?.startsWith('[')) continue; // Bezeichnung oder Text derselben Zeile
    if (t.startsWith('[')) s += ` ${Number(t.slice(1, -1)) + 1}`;
    else if (NAMEN[t]) s += `${s && ', '}${NAMEN[t]}`;
    else return null;
  }
  return s;
}

const PFAD = /^(?:[\w-]+\.(?:json|png): *)?([a-z][a-z0-9_]*(?:\[\d+\]|\.[a-z][a-z0-9_]*)*):? +(.+)$/;

export function fehlerLesen(meldung: string): FeldFehler[] {
  return meldung
    .split(' · ')
    .map((s) => s.trim())
    .filter(Boolean)
    .map((satz) => {
      const [, roh = '', rest = ''] = PFAD.exec(satz) ?? [];
      const feld = roh.replace(/^lebenslauf\./, '');
      const ort = feld && lesbar(feld);
      if (!ort) return { feld: '', text: satz, satz };
      return { feld, text: `${rest.charAt(0).toUpperCase()}${rest.slice(1).replace(/\.$/, '')}.`, satz: `${ort}: ${rest}` };
    });
}

const SEITE_1 = ['rand_1', 'projekte', 'beruf', 'abschluss', 'ausbildung'];

/** In welchem Reiter ein Feld steht. */
export function teilVon(datei: Datei, feld: string): Teil {
  if (datei === 'brief') return 'brief';
  const erstes = /^[a-z0-9_]+/.exec(feld)?.[0] ?? '';
  return erstes === 'person' ? 'person' : SEITE_1.includes(erstes) ? 'seite1' : 'seite2';
}

/** Listen, die auf dem Weg zum Feld offen sein müssen: «rand_1[0].zeilen[2][1]» ergibt `[['rand_1', 0]]`. */
export function eintragVon(feld: string): [string, number] | null {
  const m = /^([a-z0-9_]+)\[(\d+)\]/.exec(feld);
  return m ? [m[1]!, Number(m[2])] : null;
}

// --- Dateien ---

export const ERLAUBT = ['lebenslauf.json', 'brief.json', 'foto.png'] as const;
export type Name = (typeof ERLAUBT)[number];
export const MAX_BYTES = 8_000_000;

export const istZip = (f: File) => f.name.toLowerCase().endsWith('.zip');

/** Fängt falsche Dateien vor dem Hochladen ab; massgebend prüft der Server. */
export function uploadFehler(dateien: readonly File[]): string {
  if (dateien.some(istZip)) {
    if (dateien.length > 1) return 'Lade das ZIP allein hoch, ohne weitere Dateien.';
  } else {
    const fremd = dateien.find((f) => !(ERLAUBT as readonly string[]).includes(f.name));
    if (fremd) return `«${fremd.name}» gehört nicht dazu. Die Dateien müssen genau so heissen: ${ERLAUBT.join(', ')}.`;
  }
  return dateien.reduce((n, f) => n + f.size, 0) > MAX_BYTES ? 'Das ist zu gross. Zusammen gehen höchstens 8 MB.' : '';
}

export const vorhanden = (s: AngabenStand): Record<Name, boolean> => ({ 'lebenslauf.json': s.lebenslauf !== null, 'brief.json': s.brief !== null, 'foto.png': s.foto });

export const aufzaehlen = (l: readonly string[]) => (l.length < 2 ? l.join('') : `${l.slice(0, -1).join(', ')} und ${l[l.length - 1]}`);
