// Regeln für das Online-Formular, ohne React.
import type { Formular, FormularEingabe, FormularFeld, VersandDetail } from '../../api';
import { chZuIso, isoZuCH } from '../../ui';
import { sichereAdresse } from '../stellen/filter';
import { istGeprueft } from './logik';

/** Was hier geändert, aber noch nicht gesendet ist, nach Feld-id. */
export interface Entwurf {
  antworten: Record<string, string>;
  einwilligungen: Record<string, boolean>;
  merken: Record<string, boolean>;
  /** Hier angekreuzte Dateien aus der Ablage. Sie kommen beim Absenden zur Wahl der Bewerbung dazu. */
  beilagen: string[];
  /** Davon schon an den Server geschickt: Abwählen nimmt sie sofort auch dort weg. */
  geschickt: string[];
}
export const LEERER_ENTWURF: Entwurf = { antworten: {}, einwilligungen: {}, merken: {}, beilagen: [], geschickt: [] };

/** Der Empfänger ist eine Mail-Adresse oder die Adresse eines Formulars: dann genügt der Host. */
export function formularHost(empfaenger: string): string | null {
  const adresse = sichereAdresse(empfaenger);
  return adresse && new URL(adresse).host;
}

const istAngekreuzt = (f: FormularFeld) => f.wert === 'ja';

/** Die Seite hat eine Einwilligung vorausgewählt: ohne Entscheid des Nutzers ginge sie so raus. */
const istUntergeschoben = (f: FormularFeld) => f.einwilligung && f.quelle === 'offen' && istAngekreuzt(f);

/** Wartet auf den Nutzer, so wie es der Server zuletzt gemeldet hat. */
export const istOffen = (f: FormularFeld) => (f.pflicht && f.quelle === 'offen') || istUntergeschoben(f);

export type Phase = 'start' | 'laeuft' | 'fragen' | 'bereit' | 'von_hand';

/** Welcher Teil der Prüfung gerade dran ist, solange nichts geplant oder verschickt ist. */
export function formularPhase(v: VersandDetail, f: Formular): Phase {
  if (f.zustand === 'laeuft') return 'laeuft';
  if (f.zustand === 'bereit' && istGeprueft(v)) return 'bereit';
  if (!f.pruefbar || f.zustand === 'von_hand' || (f.zustand === 'bereit' && v.stand === 'von_hand')) return 'von_hand';
  if (f.zustand === 'fragen' || (f.zustand === 'bereit' && f.felder.some(istUntergeschoben))) return 'fragen';
  return f.zustand === 'bereit' ? 'bereit' : 'start';
}

/** Datumsfelder liefern JJJJ-MM-TT. */
export const alsText = (f: FormularFeld) => (f.art === 'datum' && /^\d{4}-\d{2}-\d{2}$/.test(f.wert) ? isoZuCH(f.wert) : f.wert);

/** Der Wert vor jeder Änderung. Eine Pflicht, die nur die Seite vorbelegt hat, gilt als leer. */
function ausgang(f: FormularFeld): string {
  if (f.art === 'haken') return istAngekreuzt(f) ? 'ja' : 'nein';
  return f.pflicht && f.quelle === 'offen' ? '' : alsText(f);
}

export const antwortVon = (f: FormularFeld, e: Entwurf) => e.antworten[f.id] ?? ausgang(f);
export const istGeaendert = (f: FormularFeld, e: Entwurf) => antwortVon(f, e).trim() !== ausgang(f).trim();
/** Nur die eigene Zustimmung zählt, nie ein Häkchen der Seite. */
export const istZugestimmt = (f: FormularFeld, e: Entwurf) => e.einwilligungen[f.id] ?? (f.quelle === 'antwort' && istAngekreuzt(f));

/** Merken lässt sich nur eine eigene Antwort, und nur wo der Server es zulässt. Nie eine Einwilligung, ein Häkchen oder eine Datei. */
export const istMerkbar = (f: FormularFeld, e: Entwurf) =>
  f.merkbar && !f.einwilligung && f.art !== 'haken' && f.art !== 'datei' && antwortVon(f, e).trim() !== '' && (f.quelle === 'antwort' || istGeaendert(f, e));
export const istGemerkt = (f: FormularFeld, e: Entwurf) => e.merken[f.id] ?? f.gemerkt;

const PERSOENLICH = /lohn|gehalt|salär|salar|salaire|rémun|verfügbar|availab|disponib|eintritt|antritt|beginn|start|kündigung|notice|préavis|pensum/i;

/** Was die Seite bei einer Pflicht vorgewählt hat. Lohn, Verfügbarkeit und Ähnliches gibt nur der Nutzer an. */
export const vorgabe = (f: FormularFeld) =>
  f.pflicht && f.quelle === 'offen' && !f.einwilligung && f.art !== 'haken' && f.wert ? { text: alsText(f), persoenlich: PERSOENLICH.test(f.beschriftung) } : null;

/** Ein offenes Datei-Feld, und beim letzten Ausfüllen ging keine Beilage mit: der Nutzer kann hier eine ankreuzen. */
export const ohneBeilage = (f: FormularFeld) => f.art === 'datei' && istOffen(f) && !f.optionen.includes('beilage');

/** `beilageDa`: seit dem letzten Ausfüllen ist eine Beilage dazugekommen. Ob sie passt, sagt der nächste Versuch. */
export function feldFehler(f: FormularFeld, e: Entwurf, beilageDa = false): string {
  if (f.einwilligung) return f.pflicht && !istZugestimmt(f, e) ? 'Ohne diesen Haken geht es nicht weiter.' : '';
  const wert = antwortVon(f, e).trim();
  if (f.art === 'datum' && chZuIso(wert) === null) return 'Diesen Tag gibt es nicht. Schreib das Datum so: 01.02.2027.';
  if (!f.pflicht || wert) return '';
  // Ohne passende Datei hilft hier keine Eingabe: der Server sagt nach dem nächsten Versuch, was fehlt.
  if (ohneBeilage(f) && beilageDa) return '';
  if (f.art === 'datei') return f.optionen.length > 0 ? 'Wähl eine Datei.' : '';
  return f.art === 'auswahl' || f.art === 'radio' ? 'Wähl eine Antwort.' : 'Beantworte diese Frage.';
}

/** Nur was der Nutzer selbst angegeben oder geändert hat. Früheres behält der Server. */
export function eingabeVon(felder: readonly FormularFeld[], e: Entwurf, adresse_bestaetigt: boolean): FormularEingabe {
  const out: FormularEingabe = { antworten: {}, einwilligungen: {}, merken: [], adresse_bestaetigt };
  for (const f of felder) {
    if (f.einwilligung) {
      const ja = istZugestimmt(f, e);
      // Ein Häkchen der Seite, das der Nutzer nicht will, muss ausdrücklich weg.
      if (ja !== istAngekreuzt(f) || istUntergeschoben(f)) out.einwilligungen[f.id] = ja;
      continue;
    }
    const merkbar = istMerkbar(f, e);
    if (!istGeaendert(f, e) && !(merkbar && istGemerkt(f, e) !== f.gemerkt)) continue;
    const wert = antwortVon(f, e).trim();
    out.antworten[f.id] = f.art === 'datum' ? (chZuIso(wert) ?? wert) : wert;
    if (merkbar && istGemerkt(f, e)) out.merken.push(f.id);
  }
  return out;
}

/** Felder je Schritt der Seite, in ihrer Reihenfolge. */
export function nachSchritt(felder: readonly FormularFeld[]): [number, FormularFeld[]][] {
  const schritte = new Map<number, FormularFeld[]>();
  for (const f of felder) schritte.set(f.schritt, [...(schritte.get(f.schritt) ?? []), f]);
  return [...schritte].sort(([a], [b]) => a - b);
}

/** Offenes zuerst: die Schritte mit offenen Fragen und darin die offenen Felder. Sonst bleibt die Reihenfolge der Seite. */
export function offeneZuerst(felder: readonly FormularFeld[]): [number, FormularFeld[]][] {
  const rang = (liste: readonly FormularFeld[]) => (liste.some(istOffen) ? 0 : 1);
  return nachSchritt(felder)
    .map(([n, liste]): [number, FormularFeld[]] => [n, [...liste].sort((a, b) => rang([a]) - rang([b]))])
    .sort(([, a], [, b]) => rang(a) - rang(b));
}

/** Woher ein Wert kommt, in Worten. */
export function herkunft(f: FormularFeld): string {
  switch (f.quelle) {
    case 'antwort':
      return f.einwilligung ? 'von dir entschieden' : f.gemerkt ? 'von dir, für später gemerkt' : 'von dir';
    case 'regel':
      return f.gemerkt ? 'von dir, für später gemerkt' : 'aus deinem Profil';
    case 'zuordnung':
      return 'aus deinem Profil, vom lokalen Modell zugeordnet';
    case 'datei':
      return 'Datei aus deinem Dossier';
    default:
      if (f.wert && f.wert !== 'nein') return 'von der Seite vorgewählt';
      return f.pflicht ? 'noch offen' : 'freiwillig, nicht ausgefüllt';
  }
}

export const DATEI_NAMEN: Record<string, string> = {
  gesamt: 'Ganze Bewerbung in einer PDF',
  anschreiben: 'Anschreiben',
  lebenslauf: 'Lebenslauf',
  beilage: 'Beilage',
};
