// Erfundene Testdaten für die Bewerbungsseite.
import type { Bewerbung } from '../../api';

// Feste Uhr: Dienstag, 22.12.2026, 12:00 Uhr (UTC).
export const JETZT = new Date('2026-12-22T12:00:00Z');

export function bewerbung(id: number, ueber: Partial<Bewerbung> = {}): Bewerbung {
  return {
    id,
    titel: 'Junior Softwareentwickler/-in',
    firma: 'Tannrain Software GmbH',
    ist_vermittler: false,
    ort: 'Beispielstadt',
    pensum_min: 80,
    pensum_max: 100,
    text: '',
    kontakt: '',
    bewerbungsweg: '',
    erstmals_gesehen: '2026-12-03T12:00:00Z',
    zuletzt_gesehen: '2026-12-21T12:00:00Z',
    abgelaufen: false,
    vorfilter: 'ok',
    vorfilter_grund: '',
    match: 82,
    passt: '',
    fehlt: '',
    status: 'beworben',
    notizen: '',
    beworben_am: '2026-12-10T12:00:00Z',
    antwort_am: null,
    gespraech_am: null,
    gespraech_ort: '',
    nachfassen: false,
    tage_seit_bewerbung: 0,
    gespraech_gehabt: false,
    ...ueber,
  };
}

