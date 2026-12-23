// Filter und Sortierung der Stellenliste. Alles läuft im Browser über die einmal geladene
// Liste: die API kennt weder Vermittler, Pensum noch Firma als Filter, und so reagiert
// die Liste sofort. Der Zustand steht in der Adresse, damit «Zurück zur Liste» ihn behält.
import type { Job, Status } from '../../api';

export type StatusFilter = 'offen' | 'alle' | Status;
export type MatchFilter = 'alle' | '50' | '70' | '80' | 'ohne';
export type VermittlerFilter = 'alle' | 'direkt' | 'vermittler';
export type PensumFilter = 'alle' | '60' | '80' | '100';
export type Sortierung = 'match' | 'neu' | 'titel';
export type VorbehaltFilter = 'zeigen' | 'nur' | 'ausblenden';

export interface Filter {
  suche: string;
  status: StatusFilter;
  match: MatchFilter;
  firma: string;
  vermittler: VermittlerFilter;
  pensum: PensumFilter;
  sortierung: Sortierung;
  aussortierte: boolean;
  /** Stellen mit Vorbehalt: normal gezeigt, nur diese oder ausgeblendet. */
  vorbehalt: VorbehaltFilter;
  abgelaufene: boolean;
}

export const STANDARD: Filter = {
  suche: '',
  status: 'offen',
  match: 'alle',
  firma: '',
  vermittler: 'alle',
  pensum: 'alle',
  sortierung: 'match',
  aussortierte: false,
  vorbehalt: 'zeigen',
  abgelaufene: false,
};

/** Status, die «noch nicht beworben» heissen: das ist, was auf der Stellenliste zu tun ist. */
const OFFEN: readonly Status[] = ['gefunden', 'dossier_bereit'];

const STATUS_WERTE: readonly string[] = [
  'gefunden',
  'dossier_bereit',
  'beworben',
  'antwort',
  'gespraech',
  'zusage',
  'absage',
  'passt_nicht',
];

function eins<T extends string>(wert: string | null, erlaubt: readonly string[], vorgabe: T): T {
  return wert !== null && erlaubt.includes(wert) ? (wert as T) : vorgabe;
}

/** Liest den Filter aus der Adresse. Unbekannte Werte fallen auf den Standard zurück. */
export function filterAusAdresse(p: URLSearchParams): Filter {
  return {
    suche: p.get('q') ?? '',
    status: eins(p.get('status'), ['offen', 'alle', ...STATUS_WERTE], STANDARD.status),
    match: eins(p.get('match'), ['alle', '50', '70', '80', 'ohne'], STANDARD.match),
    firma: p.get('firma') ?? '',
    vermittler: eins(p.get('vermittler'), ['alle', 'direkt', 'vermittler'], STANDARD.vermittler),
    pensum: eins(p.get('pensum'), ['alle', '60', '80', '100'], STANDARD.pensum),
    sortierung: eins(p.get('sort'), ['match', 'neu', 'titel'], STANDARD.sortierung),
    aussortierte: p.get('aussortierte') === '1',
    vorbehalt: eins(p.get('vorbehalt'), ['zeigen', 'nur', 'ausblenden'], STANDARD.vorbehalt),
    abgelaufene: p.get('abgelaufene') === '1',
  };
}

/** Schreibt nur, was vom Standard abweicht: kurze Adressen. */
export function filterInAdresse(f: Filter): URLSearchParams {
  const p = new URLSearchParams();
  if (f.suche) p.set('q', f.suche);
  if (f.status !== STANDARD.status) p.set('status', f.status);
  if (f.match !== STANDARD.match) p.set('match', f.match);
  if (f.firma) p.set('firma', f.firma);
  if (f.vermittler !== STANDARD.vermittler) p.set('vermittler', f.vermittler);
  if (f.pensum !== STANDARD.pensum) p.set('pensum', f.pensum);
  if (f.sortierung !== STANDARD.sortierung) p.set('sort', f.sortierung);
  if (f.aussortierte) p.set('aussortierte', '1');
  if (f.vorbehalt !== STANDARD.vorbehalt) p.set('vorbehalt', f.vorbehalt);
  if (f.abgelaufene) p.set('abgelaufene', '1');
  return p;
}

export const istStandard = (f: Filter) => filterInAdresse(f).size === 0;

/** Höchstes bekanntes Pensum der Stelle, 0 = unbekannt. */
const pensumOben = (j: Job) => Math.max(j.pensum_max, j.pensum_min);

export function passt(j: Job, f: Filter): boolean {
  if (f.status === 'offen' ? !OFFEN.includes(j.status) : f.status !== 'alle' && j.status !== f.status) return false;
  if (!f.aussortierte && j.vorfilter === 'aus') return false;
  if (f.vorbehalt === 'nur' && j.vorfilter !== 'vorbehalt') return false;
  if (f.vorbehalt === 'ausblenden' && j.vorfilter === 'vorbehalt') return false;
  if (!f.abgelaufene && j.abgelaufen) return false;
  if (f.firma && j.firma !== f.firma) return false;
  if (f.vermittler === 'direkt' && j.ist_vermittler) return false;
  if (f.vermittler === 'vermittler' && !j.ist_vermittler) return false;
  if (f.match === 'ohne') {
    if (j.match !== null) return false;
  } else if (f.match !== 'alle' && (j.match === null || j.match < Number(f.match))) {
    return false;
  }
  // Stellen ohne Pensumangabe fallen bei einem Pensum-Filter heraus.
  if (f.pensum !== 'alle' && pensumOben(j) < Number(f.pensum)) return false;
  const q = f.suche.trim().toLocaleLowerCase('de-CH');
  if (q && ![j.titel, j.firma, j.ort, j.text].some((t) => t.toLocaleLowerCase('de-CH').includes(q))) return false;
  return true;
}

const nachTitel = (a: Job, b: Job) => a.titel.localeCompare(b.titel, 'de-CH');

export function sortiert(liste: readonly Job[], s: Sortierung): Job[] {
  const kopie = [...liste];
  if (s === 'titel') return kopie.sort(nachTitel);
  if (s === 'neu') return kopie.sort((a, b) => b.erstmals_gesehen.localeCompare(a.erstmals_gesehen) || b.id - a.id);
  // Match: hoch zuerst, nicht bewertete am Ende (nie als 0 gezählt). Bei gleichem Match steht «ok» vor «Vorbehalt».
  const nachVorbehalt = (a: Job, b: Job) => Number(a.vorfilter === 'vorbehalt') - Number(b.vorfilter === 'vorbehalt');
  return kopie.sort((a, b) => {
    if (a.match === null && b.match === null) return nachVorbehalt(a, b) || nachTitel(a, b);
    if (a.match === null) return 1;
    if (b.match === null) return -1;
    return b.match - a.match || nachVorbehalt(a, b) || nachTitel(a, b);
  });
}

export function filtern(liste: readonly Job[], f: Filter): Job[] {
  return sortiert(
    liste.filter((j) => passt(j, f)),
    f.sortierung,
  );
}

/** Alle Firmen der Liste, einmal, sortiert. Stellen ohne Firma kommen nicht vor. */
export function firmen(liste: readonly Job[]): string[] {
  return [...new Set(liste.map((j) => j.firma).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'de-CH'));
}

/** «80–100 %», «100 %» oder leer bei unbekanntem Pensum. */
export function pensumText(j: Pick<Job, 'pensum_min' | 'pensum_max'>): string {
  const { pensum_min: von, pensum_max: bis } = j;
  if (!von && !bis) return '';
  if (!bis || von === bis) return `${von || bis}\u00a0%`;
  if (!von) return `bis ${bis}\u00a0%`;
  return `${von}–${bis}\u00a0%`;
}

/** Nur http(s)-Adressen werden zu Links. Alles andere (javascript:, data:) bleibt Text. */
export function sichereAdresse(url: string): string | null {
  try {
    const u = new URL(url);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : null;
  } catch {
    return null;
  }
}
