// Reiter, Filter und Sortierung der Stellenliste. Gefiltert, sortiert und gezählt wird auf dem Server.
// Der Zustand steht in der Adresse, damit «Zurück zur Liste» ihn behält.
import type { Job, JobsFilter, JobsGrundfilter, JobsZahlenFilter, Status } from '../../api';

export type Ansicht = 'bewertet' | 'unbewertet' | 'initiativ';
export type StatusFilter = 'offen' | 'alle' | Status;
export type MatchFilter = 'alle' | '50' | '70' | '80';
export type VermittlerFilter = 'alle' | 'direkt' | 'vermittler';
export type PensumFilter = 'alle' | '60' | '80' | '100';
export type Sortierung = 'match' | 'neu' | 'titel';
export type VorbehaltFilter = 'zeigen' | 'nur' | 'ausblenden';

export interface Filter {
  ansicht: Ansicht;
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
  ansicht: 'bewertet',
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

/** Unbewertete haben keinen Match: dort steht das Neueste zuerst. */
const standardSortierung = (a: Ansicht): Sortierung => (a === 'unbewertet' ? 'neu' : 'match');

/** Derselbe Filter auf einem anderen Reiter. Der Match gilt nur für Bewertete, die Sortierung folgt dem Reiter, wenn du sie nicht geändert hast. */
export function mitAnsicht(f: Filter, ansicht: Ansicht): Filter {
  const sortierung = f.sortierung === 'titel' ? 'titel' : standardSortierung(ansicht);
  return { ...f, ansicht, sortierung, match: ansicht === 'unbewertet' ? 'alle' : f.match };
}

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
  // Alte Adressen: «noch nicht bewertet» war früher ein Wert des Match-Filters.
  const ansicht = p.get('match') === 'ohne' ? 'unbewertet' : eins<Ansicht>(p.get('ansicht'), ['bewertet', 'unbewertet', 'initiativ'], STANDARD.ansicht);
  const unbewertet = ansicht === 'unbewertet';
  return {
    ansicht,
    suche: p.get('q') ?? '',
    status: eins(p.get('status'), ['offen', 'alle', ...STATUS_WERTE], STANDARD.status),
    match: unbewertet ? 'alle' : eins(p.get('match'), ['alle', '50', '70', '80'], STANDARD.match),
    firma: p.get('firma') ?? '',
    vermittler: eins(p.get('vermittler'), ['alle', 'direkt', 'vermittler'], STANDARD.vermittler),
    pensum: eins(p.get('pensum'), ['alle', '60', '80', '100'], STANDARD.pensum),
    sortierung: eins(p.get('sort'), unbewertet ? ['neu', 'titel'] : ['match', 'neu', 'titel'], standardSortierung(ansicht)),
    aussortierte: p.get('aussortierte') === '1',
    vorbehalt: eins(p.get('vorbehalt'), ['zeigen', 'nur', 'ausblenden'], STANDARD.vorbehalt),
    abgelaufene: p.get('abgelaufene') === '1',
  };
}

/** Schreibt nur, was vom Standard abweicht: kurze Adressen. */
export function filterInAdresse(f: Filter): URLSearchParams {
  const p = new URLSearchParams();
  if (f.ansicht !== STANDARD.ansicht) p.set('ansicht', f.ansicht);
  if (f.suche) p.set('q', f.suche);
  if (f.status !== STANDARD.status) p.set('status', f.status);
  if (f.match !== STANDARD.match) p.set('match', f.match);
  if (f.firma) p.set('firma', f.firma);
  if (f.vermittler !== STANDARD.vermittler) p.set('vermittler', f.vermittler);
  if (f.pensum !== STANDARD.pensum) p.set('pensum', f.pensum);
  if (f.sortierung !== standardSortierung(f.ansicht)) p.set('sort', f.sortierung);
  if (f.aussortierte) p.set('aussortierte', '1');
  if (f.vorbehalt !== STANDARD.vorbehalt) p.set('vorbehalt', f.vorbehalt);
  if (f.abgelaufene) p.set('abgelaufene', '1');
  return p;
}

/** Kein Filter gesetzt; der Reiter zählt nicht als Filter. */
export const istStandard = (f: Filter) => [...filterInAdresse(f).keys()].every((k) => k === 'ansicht');

/** Filter, die für die Liste und für die Zahlen auf den Reitern gelten. */
export function grundfilter(f: Filter): JobsGrundfilter {
  return {
    suche: f.suche.trim() || undefined,
    status: f.status === 'offen' ? OFFEN.join(',') : f.status === 'alle' ? undefined : f.status,
    firma: f.firma || undefined,
    vermittler: f.vermittler === 'alle' ? undefined : f.vermittler === 'vermittler' ? 'ja' : 'nein',
    pensum: f.pensum === 'alle' ? undefined : Number(f.pensum),
    vorbehalt: f.vorbehalt === 'zeigen' ? undefined : f.vorbehalt === 'nur' ? 'nur' : 'ohne',
    ohne_aus: f.aussortierte ? undefined : '1',
    offen: f.abgelaufene ? undefined : '1',
  };
}

/** Für die Zahlen: Reiter und Match gelten dort nur für `neu`. Unter «Initiativ möglich» gibt es keine Stellen und nichts Neues. */
export function zahlenfilter(f: Filter): JobsZahlenFilter {
  if (f.ansicht === 'initiativ') return grundfilter(f);
  return {
    ...grundfilter(f),
    bewertet: f.ansicht === 'unbewertet' ? 'nein' : 'ja',
    min_match: f.match === 'alle' ? undefined : Number(f.match),
  };
}

export const listenfilter = (f: Filter): JobsFilter => ({ ...zahlenfilter(f), sortierung: f.sortierung });

/** «80–100 %», «100 %» oder leer bei unbekanntem Pensum. */
export function pensumText(j: Pick<Job, 'pensum_min' | 'pensum_max'>): string {
  const { pensum_min: von, pensum_max: bis } = j;
  if (!von && !bis) return '';
  if (!bis || von === bis) return `${von || bis}\u00a0%`;
  if (!von) return `bis ${bis}\u00a0%`;
  return `${von}–${bis}\u00a0%`;
}

/** Nur http(s)-Adressen werden zu Links. Alles andere (javascript:, data:) bleibt Text. */
/** Was bei einer Stelle ohne Inserat-Text steht; leer, wenn es einen Text gibt. */
export function textHinweis(j: Pick<Job, 'text' | 'text_suche'>): string {
  if (j.text.trim()) return '';
  if (j.text_suche === 'laeuft') return 'Text wird gesucht';
  return j.text_suche === 'nicht_gefunden' ? 'Kein Text gefunden' : 'Inserat-Text fehlt';
}

export function sichereAdresse(url: string): string | null {
  try {
    const u = new URL(url);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : null;
  } catch {
    return null;
  }
}

/** Nur eine schlichte Mail-Adresse wird zum mailto-Link; mit «?» oder «&» liessen sich sonst weitere Felder einschleusen. */
export const mailAdresse = (kontakt: string): string | null => {
  const k = kontakt.trim();
  return /^[\w.+-]+@[\w-]+(\.[\w-]+)+$/.test(k) ? `mailto:${k}` : null;
};
