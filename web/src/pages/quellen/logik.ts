// Reine Logik der Quellenseite: Zeilentexte und Zeitangaben.
import type { Quelle } from '../../api';
import { datumZeitCH, zeitCH } from '../../ui';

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

export const ANGEHALTEN_HINWEIS =
  'Stellwerk umgeht keine Sperren. Wenn du fortsetzt, ruft der nächste Lauf die Seite wieder ab. Warte besser eine Weile.';

/** Die zweite Zeile einer Quelle: was zuletzt war. Angehalten und Fehler gehen vor «Ausgeschaltet». */
export function zeilenText(q: Quelle, jetzt: Date): ZeilenText {
  const grund = q.zustand_grund.trim();
  if (q.zustand === 'angehalten') {
    return { text: `Angehalten${grund ? `: ${grund}` : ''}. Ich suche hier nicht weiter, bis du fortsetzt.`, ton: 'warn' };
  }
  if (q.zustand === 'fehler') return { text: `Fehler beim letzten Lauf${grund ? `: ${grund}` : ''}.`, ton: 'warn' };
  if (!q.aktiv) return { text: 'Ausgeschaltet', ton: 'ruhig' };
  if (!q.letzter_lauf) return { text: 'Noch nie gelaufen', ton: 'ruhig' };
  return { text: `${zeitText(q.letzter_lauf, jetzt)}, alles gut`, ton: 'ruhig' };
}
