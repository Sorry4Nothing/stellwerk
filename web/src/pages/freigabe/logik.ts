// Regeln der Ansicht «Zur Freigabe», ohne React.
import type { AnschreibenAenderung, AnschreibenDetail, AnschreibenKurz, BriefTeil } from '../../api';

export const ZUSTAND_NAMEN: Record<AnschreibenKurz['zustand'], string> = {
  '': 'Noch kein Anschreiben',
  laeuft: 'Wird geschrieben',
  entwurf: 'Wartet auf deine Freigabe',
  fehler: 'Nicht fertig geworden',
  freigegeben: 'Freigegeben',
  verworfen: 'Verworfen',
};

/** Knopf in der Stelle, der hierher führt. */
export const zurFreigabeText = (z: AnschreibenKurz['zustand']) =>
  z === '' || z === 'verworfen' ? 'Anschreiben schreiben' : z === 'freigegeben' || z === 'laeuft' ? 'Anschreiben ansehen' : 'Anschreiben prüfen';

export const VON_NAMEN: Record<BriefTeil['von'], string> = {
  '': '',
  modell: 'Vom lokalen Modell geschrieben',
  mcp: 'Über den MCP-Server geschrieben',
  hand: 'Von dir geschrieben',
};

/** Alles, was der Nutzer ändern kann, als Text in den Feldern. Empfänger: eine Zeile je Eintrag. */
export type Werte = Required<Omit<AnschreibenAenderung, 'empfaenger'>> & { empfaenger: string };

export const werteVon = (a: AnschreibenDetail): Werte => ({
  form: a.form,
  empfaenger: (a.empfaenger ?? []).join('\n'),
  betreff: a.betreff,
  anrede: a.anrede,
  beispiel: a.beispiel,
  technik: a.technik,
  einstieg: a.einstieg.text,
  firmensatz: a.firmensatz.text,
});

/** Der Entwurf über dem Stand des Servers. */
export const werteMit = (entwurf: Partial<Werte>, a: AnschreibenDetail): Werte => ({
  ...werteVon(a),
  ...(Object.fromEntries(Object.entries(entwurf).filter(([, v]) => v !== undefined)) as Partial<Werte>),
});

/** Nur was vom Stand des Servers abweicht. */
export function aenderungVon(entwurf: Partial<Werte>, a: AnschreibenDetail): AnschreibenAenderung {
  const alt = werteVon(a);
  const { empfaenger, ...rest } = Object.fromEntries(Object.entries(entwurf).filter(([k, v]) => v !== undefined && v !== alt[k as keyof Werte])) as Partial<Werte>;
  return empfaenger === undefined ? rest : { ...rest, empfaenger: empfaenger.split('\n').map((z) => z.trim()).filter(Boolean) };
}

export const woerter = (text: string) => text.split(/\s+/).filter(Boolean).length;

/**
 * Wörter im ganzen Brief mit den Texten im Formular; null, solange es keinen Brief gibt.
 * shortcut: der Schluss wechselt mit «du/Sie» und zählt erst nach dem Speichern neu. Massgebend zählt der Server.
 */
export function woerterGesamt(a: AnschreibenDetail, w: Werte): number | null {
  if (!a.absaetze?.length) return null;
  const alt = werteVon(a);
  const beispiel = (id: string) => a.beispiele?.find((b) => b.id === id)?.text ?? '';
  return (
    woerter(a.absaetze.join(' ')) +
    (['einstieg', 'firmensatz', 'technik'] as const).reduce((n, k) => n + woerter(w[k]) - woerter(alt[k]), 0) +
    woerter(beispiel(w.beispiel)) -
    woerter(beispiel(alt.beispiel))
  );
}
