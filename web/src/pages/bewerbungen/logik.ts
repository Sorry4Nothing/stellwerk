// Reine Rechenlogik der Bewerbungsseite (ohne React), damit sie sich mit fester Uhr testen lässt.
import type { Bewerbung, JobPatch, Status, VersandKurz, VersandStand } from '../../api';
import { versandText, zeitCH } from '../../ui';

/** So viele Tage nach «beworben» ohne Antwort kommt der Nachfass-Hinweis (gleiche Regel wie in der API). */
export const NACHFASS_TAGE = 10;
const TAG_MS = 86_400_000;

/** Alle Stufen von «Vorgemerkt» bis «Absage», in der Reihenfolge des Ablaufs (für «Status ändern»). */
export const SPALTEN = ['gefunden', 'dossier_bereit', 'beworben', 'antwort', 'gespraech', 'zusage', 'absage'] as const satisfies readonly Status[];

export const SPALTEN_NAMEN: Record<(typeof SPALTEN)[number], string> = {
  gefunden: 'Vorgemerkt',
  dossier_bereit: 'Dossier bereit',
  beworben: 'Beworben',
  antwort: 'Antwort',
  gespraech: 'Gespräch',
  zusage: 'Zusage',
  absage: 'Absage',
};

export interface TafelSpalte {
  id: string;
  name: string;
  /** Welche Status in dieser Spalte stehen. */
  stati: readonly Status[];
  /** Status, den eine hierher gezogene Karte bekommt. null: Ziehen geht nicht (Zusage oder Absage wählt man mit dem Knopf). */
  ziel: Status | null;
}

/** Die fünf Spalten der Tafel wie im Design. «Antwort» steht bei «Beworben», «Zusage» und «Absage» bei «Entschieden». */
export const TAFEL: readonly TafelSpalte[] = [
  { id: 'vorgemerkt', name: 'Vorgemerkt', stati: ['gefunden'], ziel: 'gefunden' },
  { id: 'dossier', name: 'Dossier bereit', stati: ['dossier_bereit'], ziel: 'dossier_bereit' },
  { id: 'beworben', name: 'Beworben', stati: ['beworben', 'antwort'], ziel: 'beworben' },
  { id: 'gespraech', name: 'Gespräch', stati: ['gespraech'], ziel: 'gespraech' },
  { id: 'entschieden', name: 'Entschieden', stati: ['zusage', 'absage'], ziel: null },
];

/** Nächste Schritte je Status; der erste steht als Knopf auf der Karte. */
export const SCHRITTE: Partial<Record<Status, { ziel: Status; label: string }[]>> = {
  gefunden: [{ ziel: 'dossier_bereit', label: 'Als bereit markieren' }],
  dossier_bereit: [{ ziel: 'beworben', label: 'Als beworben markieren' }],
  beworben: [
    { ziel: 'gespraech', label: 'Als Gespräch markieren' },
    { ziel: 'antwort', label: 'Als Antwort markieren' },
    { ziel: 'absage', label: 'Als Absage markieren' },
  ],
  antwort: [
    { ziel: 'gespraech', label: 'Als Gespräch markieren' },
    { ziel: 'absage', label: 'Als Absage markieren' },
  ],
  gespraech: [
    { ziel: 'zusage', label: 'Als Zusage markieren' },
    { ziel: 'absage', label: 'Als Absage markieren' },
  ],
};

const zeit = (iso: string | null | undefined) => {
  const t = iso ? new Date(iso).getTime() : NaN;
  return Number.isNaN(t) ? null : t;
};

export const tagesanfang = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

/** Volle Tage seit `iso` (nie negativ), null ohne gültiges Datum. */
export function tageSeit(iso: string | null | undefined, jetzt: Date): number | null {
  const t = zeit(iso);
  return t === null ? null : Math.max(0, Math.floor((jetzt.getTime() - t) / TAG_MS));
}

/** Tage ohne Antwort, wenn Nachfassen fällig ist, sonst null. */
export function nachfassenTage(b: Bewerbung, jetzt: Date): number | null {
  if (b.status !== 'beworben' || b.antwort_am) return null;
  const tage = tageSeit(b.beworben_am, jetzt);
  return tage !== null && tage >= NACHFASS_TAGE ? tage : null;
}

const WOCHENTAGE = ['So', 'Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa'];
export const tagMonat = (d: Date) => `${d.getDate()}.${d.getMonth() + 1}.`;

/** «Mo 28.12., 14:00» */
export function terminKurz(iso: string | null | undefined): string {
  const t = zeit(iso);
  if (t === null) return '';
  const d = new Date(t);
  return `${WOCHENTAGE[d.getDay()]} ${tagMonat(d)}, ${zeitCH(d)}`;
}

/** «28. Dezember» */
export const tagMonatLang = (d: Date) => new Intl.DateTimeFormat('de-CH', { day: 'numeric', month: 'long' }).format(d);

/** «Montag» */
export const wochentagLang = (d: Date) => new Intl.DateTimeFormat('de-CH', { weekday: 'long' }).format(d);

export const firmaOderTitel = (b: Bewerbung) => b.firma || b.titel;

/** Stände, bei denen etwas auf diese Person wartet, das Dringende zuerst. */
const WARTET_AUF_MICH: readonly VersandStand[] = ['unklar', 'fehlgeschlagen', 'verpasst', 'frage_offen', 'von_hand', 'bereit'];
const RUHIG: readonly VersandStand[] = ['geplant', 'laeuft', 'verschickt'];

const vorBewerbung = (b: Bewerbung) => b.status === 'gefunden' || b.status === 'dossier_bereit';

/** Der Versand, solange er das Wichtigste an der Bewerbung ist: vor «Beworben», oder wenn unklar ist, ob die Mail raus ist. */
export function offenerVersand(b: Bewerbung): VersandKurz | null {
  return b.versand && (vorBewerbung(b) || b.versand.stand === 'unklar') ? b.versand : null;
}

/** Geprüft und wartet nur noch auf die Freigabe. */
export const istBereit = (b: Bewerbung) => offenerVersand(b)?.stand === 'bereit';

export interface StatusZeile {
  text: string;
  ton: 'dran' | 'wartet' | 'gespraech' | 'still';
}

/** Die eine Zeile auf Karte und Zeitachse: was ist jetzt los. */
export function statusZeile(b: Bewerbung, jetzt: Date): StatusZeile {
  const v = offenerVersand(b);
  if (v) return { text: versandText(v), ton: RUHIG.includes(v.stand) ? 'wartet' : v.stand === 'entwurf' ? 'still' : 'dran' };
  switch (b.status) {
    case 'gefunden':
      return { text: 'Dossier-Text liegt vor', ton: 'still' };
    case 'dossier_bereit':
      return { text: 'Bereit zum Abschicken', ton: 'dran' };
    case 'beworben': {
      const tage = nachfassenTage(b, jetzt);
      return tage === null
        ? { text: 'Wartet auf Antwort', ton: 'wartet' }
        : { text: `${tage} Tage ohne Antwort`, ton: 'dran' };
    }
    case 'antwort':
      return { text: 'Antwort erhalten', ton: 'wartet' };
    case 'gespraech':
      return { text: b.gespraech_am ? terminKurz(b.gespraech_am) : 'Termin folgt', ton: 'gespraech' };
    case 'zusage':
      return { text: 'Zusage', ton: 'gespraech' };
    default:
      return { text: 'Absage', ton: 'still' };
  }
}

export interface JetztDran {
  nachfassen: { b: Bewerbung; tage: number }[];
  /** Versand, der auf eine Eingabe, einen Entscheid oder die Freigabe wartet */
  versand: { b: Bewerbung; versand: VersandKurz }[];
  dossiers: Bewerbung[];
  gespraeche: Bewerbung[];
}

/** Was jetzt dran ist: Versand, Nachfassen, bereite Dossiers, Gespräche ab heute oder ohne Termin. */
export function jetztDran(liste: readonly Bewerbung[], jetzt: Date): JetztDran {
  const heute = tagesanfang(jetzt).getTime();
  const nachfassen: JetztDran['nachfassen'] = [];
  for (const b of liste) {
    const tage = nachfassenTage(b, jetzt);
    if (tage !== null) nachfassen.push({ b, tage });
  }
  nachfassen.sort((a, b) => b.tage - a.tage);
  const versand = liste
    .flatMap((b) => {
      const v = offenerVersand(b);
      return v && WARTET_AUF_MICH.includes(v.stand) ? [{ b, versand: v }] : [];
    })
    .sort((a, b) => WARTET_AUF_MICH.indexOf(a.versand.stand) - WARTET_AUF_MICH.indexOf(b.versand.stand));
  return {
    versand,
    nachfassen,
    dossiers: liste.filter((b) => b.status === 'dossier_bereit' && (!b.versand || b.versand.stand === 'entwurf')),
    gespraeche: liste
      // Ohne Termin (Claude trägt ihn noch nach) steht das Gespräch trotzdem da.
      .filter((b) => b.status === 'gespraech' && (zeit(b.gespraech_am) ?? Infinity) >= heute)
      .sort((a, b) => (zeit(a.gespraech_am) ?? Infinity) - (zeit(b.gespraech_am) ?? Infinity)),
  };
}

/** Reihenfolge der Zeilen auf der Zeitachse: zuerst, was dich braucht, zuletzt, was erledigt ist. */
export function zeilenRang(b: Bewerbung, jetzt: Date): number {
  if (nachfassenTage(b, jetzt) !== null || offenerVersand(b)?.stand === 'unklar') return 0;
  switch (b.status) {
    case 'gespraech':
    case 'zusage':
      return 1;
    case 'dossier_bereit':
      return 2;
    case 'beworben':
    case 'antwort':
      return 3;
    case 'gefunden':
      return 4;
    default:
      return 5;
  }
}

// ---- Statuswechsel ohne Eingabe -------------------------------------------

/**
 * PATCH für einen Statuswechsel per Klick. Nichts wird getippt: Das Datum ist «jetzt».
 * Antwort, Gespräch, Zusage und Absage setzen das Antwortdatum, falls noch keines da ist.
 * Den Termin eines Gesprächs trägt Claude über den MCP ein, nicht das Dashboard.
 */
export function patchFuerStatus(ziel: Status, b: Bewerbung, jetzt: Date): JobPatch {
  const antwortet = ziel === 'antwort' || ziel === 'gespraech' || ziel === 'zusage' || ziel === 'absage';
  return { status: ziel, ...(antwortet && !b.antwort_am ? { antwort_am: jetzt.toISOString() } : {}) };
}

// ---- Zeitachse -----------------------------------------------------------

export type BalkenArt = 'dossier' | 'wartet' | 'dran' | 'gespraech';

export interface Balken {
  von: number;
  bis: number;
  art: BalkenArt;
}

/** Abschnitte einer Bewerbung als Zeitstempel (ms), von der ersten Sichtung bis heute. */
export function balken(b: Bewerbung, jetzt: Date): Balken[] {
  const heute = jetzt.getTime();
  const start = zeit(b.erstmals_gesehen) ?? heute;
  const beworben = zeit(b.beworben_am);
  const out: Balken[] = [];
  if (beworben === null) {
    out.push({ von: start, bis: Math.max(start, heute), art: b.status === 'dossier_bereit' ? 'dran' : 'dossier' });
    return out;
  }
  out.push({ von: start, bis: Math.max(start, beworben), art: 'dossier' });
  const antwort = zeit(b.antwort_am);
  const wartetBis = b.status === 'beworben' ? Math.max(beworben, antwort ?? heute) : Math.max(beworben, antwort ?? beworben);
  const frist = beworben + NACHFASS_TAGE * TAG_MS;
  if (b.status === 'beworben' && wartetBis > frist) {
    out.push({ von: beworben, bis: frist, art: 'wartet' }, { von: frist, bis: wartetBis, art: 'dran' });
  } else {
    out.push({ von: beworben, bis: wartetBis, art: 'wartet' });
  }
  const gespraech = zeit(b.gespraech_am);
  if ((b.status === 'gespraech' || b.status === 'zusage') && gespraech !== null) {
    out.push({ von: Math.min(wartetBis, gespraech), bis: gespraech, art: 'gespraech' });
  }
  return out;
}

export interface Achse {
  von: number;
  bis: number;
  /** Wochenmarken */
  ticks: { t: number; label: string }[];
}

/** Zeitraum für alle Zeilen: ab dem ersten Fund bis heute (oder dem letzten Termin) plus zwei Tage. */
export function achse(zeilen: readonly Balken[][], jetzt: Date): Achse {
  const alle = zeilen.flat();
  const von = tagesanfang(new Date(Math.min(jetzt.getTime() - 7 * TAG_MS, ...alle.map((x) => x.von)))).getTime();
  const bis = tagesanfang(new Date(Math.max(jetzt.getTime(), ...alle.map((x) => x.bis)) + 3 * TAG_MS)).getTime();
  const ticks: Achse['ticks'] = [];
  // setDate statt Millisekunden addieren, damit die Zeitumstellung die Tage nicht verschiebt.
  for (const d = new Date(von); d.getTime() <= bis; d.setDate(d.getDate() + 7)) ticks.push({ t: d.getTime(), label: tagMonat(d) });
  return { von, bis, ticks };
}
