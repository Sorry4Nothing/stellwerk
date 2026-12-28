// Datum und Zeit in Schweizer Schreibweise: 22.12.2026, 14:00.

const zwei = (n: number) => String(n).padStart(2, '0');

function alsDatum(v: string | Date | null | undefined): Date | null {
  if (!v) return null;
  const d = v instanceof Date ? v : new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** «22.12.2026», bei fehlendem oder ungültigem Wert «–». */
export function datumCH(v: string | Date | null | undefined): string {
  const d = alsDatum(v);
  return d ? `${zwei(d.getDate())}.${zwei(d.getMonth() + 1)}.${d.getFullYear()}` : '–';
}

/** «14:00» */
export function zeitCH(v: string | Date | null | undefined): string {
  const d = alsDatum(v);
  return d ? `${zwei(d.getHours())}:${zwei(d.getMinutes())}` : '–';
}

/** «22.12.2026, 14:00» */
export function datumZeitCH(v: string | Date | null | undefined): string {
  const d = alsDatum(v);
  return d ? `${datumCH(d)}, ${zeitCH(d)}` : '–';
}

/** Liest «22.12.2026» (auch «2.1.2026»). Ungültige oder unmögliche Daten (31.02.) ergeben null. */
export function parseDatumCH(text: string): Date | null {
  const m = /^\s*(\d{1,2})\.(\d{1,2})\.(\d{4})\s*$/.exec(text);
  if (!m) return null;
  const [tag, monat, jahr] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const d = new Date(jahr, monat - 1, tag);
  const stimmt = d.getFullYear() === jahr && d.getMonth() === monat - 1 && d.getDate() === tag;
  return stimmt ? d : null;
}

/** Prozent mit geschütztem Leerschlag: «91 %». */
export const prozent = (n: number) => `${n}\u00a0%`;

/** Dateigrösse: «340 KB», «2.4 MB». */
export const dateigroesse = (bytes: number) =>
  bytes < 1_000_000 ? `${Math.max(1, Math.round(bytes / 1000))}\u00a0KB` : `${(bytes / 1_000_000).toFixed(1)}\u00a0MB`;

/** Ganze Zahl mit Tausendertrennung: «2’109». Fehlt sie, steht 0. */
export const zahl = (n: unknown) => (typeof n === 'number' && Number.isFinite(n) ? n : 0).toLocaleString('de-CH');

/** 2027-02-01 -> 01.02.2027 */
export const isoZuCH = (iso: string) => (iso ? iso.split('-').reverse().join('.') : '');

/** Liest 01.02.2027 und gibt 2027-02-01 zurück; ungültig ergibt null. Leer bleibt leer (kein Datum). */
export function chZuIso(text: string): string | null {
  if (!text.trim()) return '';
  const d = parseDatumCH(text);
  return d ? `${d.getFullYear()}-${zwei(d.getMonth() + 1)}-${zwei(d.getDate())}` : null;
}

const SCHWEIZ = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Zurich', dateStyle: 'short', timeStyle: 'short' });

/** Datum (JJJJ-MM-TT) und Uhrzeit (HH:MM) in der Schweiz, auch wenn der Computer in einer anderen Zeitzone steht. */
export function schweizerZeit(v: string | Date): { datum: string; zeit: string } {
  const [datum = '', zeit = ''] = SCHWEIZ.format(new Date(v)).split(' ');
  return { datum, zeit };
}

/** Wie `datumZeitCH`, aber immer in Schweizer Zeit: «22.12.2026, 14:00». */
export function schweizerZeitText(v: string | null): string {
  if (!alsDatum(v)) return '–';
  const { datum, zeit } = schweizerZeit(v!);
  return `${isoZuCH(datum)}, ${zeit}`;
}
