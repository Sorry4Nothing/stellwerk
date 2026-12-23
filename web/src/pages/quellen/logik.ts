// Reine Logik der Quellenseite: Zeilentexte und Zeitangaben.
import type { Quelle } from '../../api';
import { datumCH, datumZeitCH, zeitCH } from '../../ui';

/** «Heute 06:10», «Gestern 06:10» oder «21.12.2026, 06:10». */
export function zeitText(iso: string, jetzt: Date): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '–';
  const tag = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((tag(jetzt) - tag(d)) / 86_400_000);
  if (diff === 0) return `Heute ${zeitCH(d)}`;
  if (diff === 1) return `Gestern ${zeitCH(d)}`;
  return datumZeitCH(d);
}

export interface ZeilenText {
  text: string;
  /** warn: Zustand, der Aufmerksamkeit braucht (angehalten, Fehler). */
  ton: 'ruhig' | 'warn';
}

/** So steht es im Zustand einer Quelle, deren Schlüssel oder Zugang fehlt (Job-Mails, Adzuna). Kein Fehler. */
const KEIN_SCHLUESSEL = 'Kein Schlüssel eingerichtet';

export const nichtEingerichtet = (q: Pick<Quelle, 'zustand_grund'>) => q.zustand_grund.trim() === KEIN_SCHLUESSEL;

/**
 * Fehlertext einer Quelle. Bei Job-Mails nie der Rohtext: er kann den Postfach-Server nennen. Gezeigt wird nur,
 * was schiefging, aus der festen Liste der Fehlerarten des Mail-Lesers.
 */
export function fehlerText(art: Quelle['art'], text: string): string {
  const t = text.trim();
  if (art !== 'mail') return t;
  if (t.startsWith('Mail: Anmeldung abgelehnt')) return 'Das Postfach hat die Anmeldung abgelehnt. Prüfe Benutzer und App-Passwort';
  if (t.startsWith('Mail: Verbindung fehlgeschlagen')) return 'Das Postfach ist nicht erreichbar';
  if (t.startsWith('Mail: Anmeldung fehlgeschlagen')) return 'Die Anmeldung beim Postfach ist fehlgeschlagen';
  if (t.startsWith('Mail: Ordner nicht lesbar')) return 'Der Ordner im Postfach ist nicht lesbar';
  if (t === 'abgebrochen') return 'abgebrochen';
  return t === '' ? '' : 'Das Postfach konnte nicht gelesen werden';
}

/** Hinweis für Firmen im wöchentlichen Takt, sonst null. Nur Text, damit er ohne Farbe und Symbol lesbar bleibt. */
export function taktText(q: Pick<Quelle, 'takt' | 'naechster_lauf'>, jetzt: Date): string | null {
  if (q.takt !== 'woechentlich') return null;
  const dran = q.naechster_lauf && new Date(q.naechster_lauf).getTime() > jetzt.getTime() ? `, wieder dran ab ${datumCH(q.naechster_lauf)}` : '';
  return `Wöchentlich: keine passenden Stellen${dran}`;
}

/** Die zweite Zeile einer Quelle: was zuletzt war. Fehlender Schlüssel ist ruhig; Angehalten und Fehler gehen vor «Ausgeschaltet». */
export function zeilenText(q: Quelle, jetzt: Date): ZeilenText {
  if (nichtEingerichtet(q)) {
    return { text: q.art === 'mail' ? 'Nicht eingerichtet: Stellwerk liest keine Job-Mails' : 'Nicht eingerichtet', ton: 'ruhig' };
  }
  const grund = fehlerText(q.art, q.zustand_grund);
  if (q.zustand === 'angehalten') {
    return { text: `Angehalten${grund ? `: ${grund}` : ''}. Stellwerk umgeht keine Sperren, warte besser eine Weile.`, ton: 'warn' };
  }
  if (q.zustand === 'fehler') return { text: `Fehler beim letzten Lauf${grund ? `: ${grund}` : ''}.`, ton: 'warn' };
  if (!q.aktiv) return { text: 'Ausgeschaltet', ton: 'ruhig' };
  if (!q.letzter_lauf) return { text: 'Noch nie gelaufen', ton: 'ruhig' };
  return { text: `${zeitText(q.letzter_lauf, jetzt)}, alles gut`, ton: 'ruhig' };
}
