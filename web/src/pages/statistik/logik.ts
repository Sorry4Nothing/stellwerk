// Texte und Formate der Statistik. Reine Funktionen, mit Tests.
import { prozent } from '../../ui';
import type { Quote, Statistik, StatistikZeitraum } from '../../api';

/** «14 von 24». */
export const anzahlVon = (q: Pick<Quote, 'anzahl' | 'von'>) => `${q.anzahl} von ${q.von}`;

/** «58 %», ohne Grundgesamtheit «–» (nie 0 %, wenn es nichts zu teilen gibt). */
export const prozentText = (q: Pick<Quote, 'prozent'>) => (q.prozent === null ? '–' : prozent(q.prozent));

/** Breite eines Balkens in Prozent, 0 ohne Grundgesamtheit. */
export const balkenBreite = (q: Pick<Quote, 'anzahl' | 'von'>) => (q.von > 0 ? (100 * q.anzahl) / q.von : 0);

/** Wert der Antwortdauer: «1 Tag», «7 Tagen», «6,5 Tagen». Unter einem Tag (Median 0) heisst es «am selben Tag», nie «0 Tagen». */
export function dauerWert(tage: number): string {
  if (tage <= 0) return 'am selben Tag';
  if (tage === 1) return '1 Tag';
  return `${String(tage).replace('.', ',')} Tagen`;
}

/** Beschriftung davor: «Antwort kommt nach» passt zu «7 Tagen», nicht zu «am selben Tag». */
export const dauerTitel = (tage: number | null) => (tage !== null && tage <= 0 ? 'Antwort kommt' : 'Antwort kommt nach');

/** Zeile unter der Antwortdauer: Spannweite oder warum es noch keine gibt. */
export function dauerHinweis(d: Statistik['antwortdauer']): string {
  if (d.anzahl === 0 || d.min_tage === null || d.max_tage === null) return 'noch keine Antwort';
  if (d.anzahl === 1) return 'bisher eine Antwort';
  if (d.min_tage === d.max_tage) return `alle nach ${d.min_tage === 1 ? '1 Tag' : `${d.min_tage} Tagen`}`;
  return `zwischen ${d.min_tage} und ${d.max_tage} Tagen`;
}

const MONATE = ['Januar', 'Februar', 'März', 'April', 'Mai', 'Juni', 'Juli', 'August', 'September', 'Oktober', 'November', 'Dezember'];

/** Liest `2027-03-22` oder `2027-03` ohne Zeitzone (ein Datum ist hier ein Kalendertag, keine Uhrzeit). */
function teile(start: string): { jahr: number; monat: number; tag: number } {
  const [j, m, t] = start.split('-').map(Number);
  return { jahr: j ?? 0, monat: m ?? 1, tag: t ?? 1 };
}

/** «März» aus `2027-03` oder `2027-03-01`. */
export const monatsName = (start: string) => MONATE[teile(start).monat - 1] ?? '';

/** «März 2027» */
export const monatMitJahr = (start: string) => `${monatsName(start)} ${teile(start).jahr}`;

/** «Mär.», kurz für die Achse. */
export const monatKurz = (start: string) => {
  const n = monatsName(start);
  return n.length <= 4 ? n : `${n.slice(0, 3)}.`;
};

/** «22.3.» für den Montag einer Woche. */
export const wochenKurz = (start: string) => {
  const { monat, tag } = teile(start);
  return `${tag}.${monat}.`;
};

/** «22.12.2026» aus `2026-12-22`. */
export const datumVoll = (start: string) => {
  const { jahr, monat, tag } = teile(start);
  return `${String(tag).padStart(2, '0')}.${String(monat).padStart(2, '0')}.${jahr}`;
};

/** Umschalter im Kopf: der laufende Monat beim Namen genannt («Dezember»), dazu «Alles». */
export const zeitraumOptionen = (jetzt: Date): readonly { wert: StatistikZeitraum; label: string }[] => [
  { wert: 'monat', label: MONATE[jetzt.getMonth()] ?? 'Monat' },
  { wert: 'alle', label: 'Alles' },
];

/** Welche Achsenbeschriftungen stehen: von rechts gezählt jede `schritt`-te, damit die neueste immer da ist. */
export const beschriftet = (i: number, n: number) => (n - 1 - i) % (n <= 6 ? 1 : n <= 12 ? 2 : 3) === 0;
