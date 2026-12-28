// Erfundene Testdaten für den Versand.
import type { VersandDetail, VersandKurz, VersandUebersicht } from '../../api';

export function kurz(ueber: Partial<VersandKurz> = {}): VersandKurz {
  return { stand: 'entwurf', grund: '', zeitpunkt: null, verschickt_am: null, test_am: null, empfaenger: '', pruefsumme: '', ...ueber };
}

export function versand(ueber: Partial<VersandDetail> = {}): VersandDetail {
  return {
    ...kurz(),
    modus: 'ein',
    eingerichtet: true,
    weg: { art: 'mail', adresse: 'jobs@tannrain.example', fundstelle: 'https://tannrain.example/jobs/1', aus_inserat: true },
    weg_bestaetigt: false,
    empfaenger: 'jobs@tannrain.example',
    betreff: 'Bewerbung als Junior Softwareentwickler',
    text: 'Guten Tag\n\nAnbei meine Bewerbung.',
    dossier_version: 2,
    datei: null,
    link: 'https://tannrain.example/jobs/1',
    formular: null,
    ...ueber,
  };
}

/** Geprüft und bereit zur Freigabe. */
export const bereit = (ueber: Partial<VersandDetail> = {}) =>
  versand({
    stand: 'bereit',
    weg_bestaetigt: true,
    pruefsumme: 'summe-1',
    datei: { name: 'Bewerbung_Tannrain.pdf', groesse: 1_200_000, gross: false, beilagen: ['Diplom.pdf'] },
    ...ueber,
  });

export const uebersicht = (ueber: Partial<VersandUebersicht> = {}): VersandUebersicht => ({
  modus: 'ein',
  eingerichtet: true,
  monat: '2026-12',
  verschickt: 7,
  ziel: 10,
  ...ueber,
});
