import type { Status, VersandStand } from '../api/types';

export const STATUS_ALLE: readonly Status[] = [
  'gefunden',
  'dossier_bereit',
  'beworben',
  'antwort',
  'gespraech',
  'zusage',
  'absage',
  'passt_nicht',
];

export const STATUS_NAMEN: Record<Status, string> = {
  gefunden: 'Gefunden',
  dossier_bereit: 'Dossier bereit',
  beworben: 'Beworben',
  antwort: 'Antwort erhalten',
  gespraech: 'Gespräch',
  zusage: 'Zusage',
  absage: 'Absage',
  passt_nicht: 'Passt nicht',
};

/** Farbton des Chips. Der Name steht immer im Text, die Farbe ist nur Zusatz. */
export const STATUS_TON: Record<Status, 'neutral' | 'akzent' | 'blau' | 'gruen'> = {
  gefunden: 'neutral',
  dossier_bereit: 'akzent',
  beworben: 'blau',
  antwort: 'blau',
  gespraech: 'gruen',
  zusage: 'gruen',
  absage: 'neutral',
  passt_nicht: 'neutral',
};

export const VERSAND_NAMEN: Record<VersandStand, string> = {
  entwurf: 'Entwurf',
  frage_offen: 'Frage offen',
  bereit: 'Bereit zur Freigabe',
  geplant: 'Geplant',
  laeuft: 'Wird verschickt',
  verschickt: 'Verschickt',
  von_hand: 'Von Hand nötig',
  fehlgeschlagen: 'Fehlgeschlagen',
  unklar: 'Unklar',
  verpasst: 'Verpasst',
};
