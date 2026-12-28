// Regeln der Freigabe, ohne React.
import { ApiFehler, type VersandDetail, type VersandInhalt, type VersandStand, type VersandZeit } from '../../api';
import { chZuIso, istUhrzeit, schweizerZeit } from '../../ui';

/** In diesen Ständen lässt sich die Mail ändern und prüfen. */
const ENTWURF: readonly VersandStand[] = ['entwurf', 'frage_offen', 'bereit', 'von_hand', 'fehlgeschlagen', 'verpasst'];
export const istAenderbar = (s: VersandStand) => ENTWURF.includes(s);

/** Geprüft und nicht unterwegs. Nach «Fehlgeschlagen» und «Verpasst» ist nichts rausgegangen: eine neue Freigabe ist möglich. */
export const istGeprueft = (v: VersandDetail) =>
  (v.stand === 'bereit' || v.stand === 'fehlgeschlagen' || v.stand === 'verpasst') && v.weg_bestaetigt && v.pruefsumme !== '';

const zeilen = (s: string) => s.replace(/\r\n/g, '\n');
export const istGleich = (a: VersandInhalt, b: VersandInhalt) =>
  a.empfaenger.trim() === b.empfaenger.trim() && a.betreff.trim() === b.betreff.trim() && zeilen(a.text) === zeilen(b.text);

export const gleicheAdresse = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Fängt Tippfehler und mehrere Adressen ab; massgebend prüft der Server. */
export const istMail = (s: string) => /^[^\s@,;<>]+@[^\s@,;<>]+\.[^\s@,;<>]+$/.test(s.trim());

export interface Zeitwahl {
  art: 'sofort' | 'spaeter';
  /** TT.MM.JJJJ */
  datum: string;
  zeit: string;
}

export type ZeitErgebnis = { zeit: VersandZeit; fehler?: undefined } | { zeit?: undefined; fehler: { feld: 'datum' | 'zeit'; text: string } };

/** Liest die Wahl als Schweizer Zeit. Die Lücke bei der Zeitumstellung kennt nur der Server. */
export function zeitLesen(w: Zeitwahl, jetzt: Date): ZeitErgebnis {
  if (w.art === 'sofort') return { zeit: { datum: null, zeit: null } };
  const datum = chZuIso(w.datum);
  if (!datum) return { fehler: { feld: 'datum', text: w.datum.trim() ? 'Diesen Tag gibt es nicht. Schreib das Datum so: 01.02.2027.' : 'Trag ein Datum ein.' } };
  const nun = schweizerZeit(jetzt);
  if (datum < nun.datum) return { fehler: { feld: 'datum', text: 'Dieser Tag ist schon vorbei.' } };
  if (!istUhrzeit(w.zeit)) return { fehler: { feld: 'zeit', text: 'Trag eine Uhrzeit ein, zum Beispiel 08:00.' } };
  if (datum === nun.datum && w.zeit <= nun.zeit) return { fehler: { feld: 'zeit', text: 'Diese Uhrzeit ist schon vorbei.' } };
  return { zeit: { datum, zeit: w.zeit } };
}

/** Keine klare Antwort: der Server kann den Auftrag trotzdem angenommen haben. */
export const istUngewiss = (e: unknown) => !(e instanceof ApiFehler) || e.keineAntwort || e.status >= 500;
