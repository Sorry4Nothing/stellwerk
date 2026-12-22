// Erfundene Testdaten für die Statistikseite.
import type { Statistik } from '../../api';

const q = (anzahl: number, von: number) => ({ anzahl, von, prozent: von === 0 ? null : Math.round((100 * anzahl) / von) });

/** 24 Bewerbungen: 14 Antworten, 6 Gespräche, 1 Zusage. */
export function statistikDaten(ueber: Partial<Statistik> = {}): Statistik {
  return {
    zeitraum: '30',
    gefunden: 214,
    dossiers: 26,
    beworben: 24,
    min_bewerbungen: 10,
    wenig_daten: false,
    antwort: q(14, 24),
    gespraech: q(6, 24),
    zusage: q(1, 24),
    stand: [
      { schluessel: 'wartet', name: 'Wartet auf Antwort', anzahl: 10 },
      { schluessel: 'antwort', name: 'Antwort erhalten', anzahl: 0 },
      { schluessel: 'gespraech', name: 'Gespräch läuft', anzahl: 5 },
      { schluessel: 'zusage', name: 'Zusage', anzahl: 1 },
      { schluessel: 'absage', name: 'Absage', anzahl: 8 },
      { schluessel: 'beendet', name: 'Nicht weiterverfolgt', anzahl: 0 },
    ],
    antwortdauer: { anzahl: 14, median_tage: 7, min_tage: 2, max_tage: 16 },
    nach_match: [
      { name: '80 und mehr', ...q(4, 9) },
      { name: '70 bis 79', ...q(2, 10) },
      { name: 'Unter 70', ...q(0, 0) },
      { name: 'Noch nicht bewertet', ...q(0, 5) },
    ],
    nach_quelle: [
      { name: 'Firmen in deiner Nähe', ...q(3, 6) },
      { name: 'jobs.ch', ...q(2, 11) },
    ],
    pro_woche: [
      { start: '2026-11-30', anzahl: 4 },
      { start: '2026-12-07', anzahl: 7 },
      { start: '2026-12-14', anzahl: 8 },
      { start: '2026-12-21', anzahl: 5 },
    ],
    pro_monat: [
      { start: '2026-10-01', anzahl: 2 },
      { start: '2026-11-01', anzahl: 5 },
      { start: '2026-12-01', anzahl: 24 },
    ],
    monat: { monat: '2026-12', anzahl: 24, ziel: 8 },
    gespraeche: [
      { job_id: 7, firma: 'Kornfeld Logistik AG', datum: '2026-12-18' },
      { job_id: 9, firma: 'Seewarte Energie AG', datum: null },
    ],
    ...ueber,
  };
}

/** Eine einzige Bewerbung, noch ohne Antwort. */
export const wenigeDaten = (n = 3) =>
  statistikDaten({
    beworben: n,
    wenig_daten: true,
    antwort: q(1, n),
    gespraech: q(0, n),
    zusage: q(0, n),
    stand: [
      { schluessel: 'wartet', name: 'Wartet auf Antwort', anzahl: n - 1 },
      { schluessel: 'absage', name: 'Absage', anzahl: 1 },
    ],
    antwortdauer: { anzahl: 1, median_tage: 4, min_tage: 4, max_tage: 4 },
    gespraeche: [],
  });

export const keineBewerbung = () =>
  statistikDaten({
    beworben: 0,
    gefunden: 3,
    dossiers: 0,
    wenig_daten: true,
    antwort: q(0, 0),
    gespraech: q(0, 0),
    zusage: q(0, 0),
    antwortdauer: { anzahl: 0, median_tage: null, min_tage: null, max_tage: null },
    nach_quelle: [],
    pro_woche: [],
    pro_monat: [],
    gespraeche: [],
  });
