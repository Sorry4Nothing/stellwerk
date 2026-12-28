// Erfundene Testdaten für Karte und Einstellungen.
import type { Einstellungen, Karte, KarteTreffer } from '../../api';

export const ZUHAUSE = { lat: 47.24, lon: 8.73, name: 'Beispielweg 1, Beispieldorf, Schweiz' };

export function einstellungen(ueber: Partial<Einstellungen> = {}): Einstellungen {
  return {
    adresse: 'Beispielweg 1, Beispieldorf',
    zuhause: ZUHAUSE,
    umkreis_km: 18,
    stichwoerter: ['Entwicklung', 'Support', '-Senior'],
    pensum_min: 80,
    start_datum: '2027-02-01',
    suche: { aktiv: true, zeiten: ['06:00'] },
    beilagen_standard: [],
    monatsziel: 10,
    dossiers_ab_match: 0,
    floskeln: [],
    sperrwoerter: [],
    nachweis: false,
    claude: { port_aktiv: true, zuletzt: '2026-12-22T05:20:00Z' },
    ...ueber,
  };
}

export function treffer(id: number, ueber: Partial<KarteTreffer> = {}): KarteTreffer {
  return {
    id,
    titel: `Stelle ${id}`,
    firma: 'Tannrain Software GmbH',
    ort: 'Musterstadt',
    match: 80,
    passt: 'Go, SQL',
    fehlt: '',
    status: 'gefunden',
    erstmals_gesehen: `2026-12-${String(10 + id).padStart(2, '0')}T08:00:00Z`,
    lat: 47.3,
    lon: 8.8,
    distanz_km: 9,
    stichwort: true,
    ...ueber,
  };
}

export function karte(trefferListe: KarteTreffer[] = [], ueber: Partial<Karte> = {}): Karte {
  return { zuhause: ZUHAUSE, umkreis_km: 18, ortungen_offen: 0, treffer: trefferListe, ...ueber };
}
