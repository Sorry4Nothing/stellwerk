// Erfundene Testdaten für den Versand.
import type { Formular, FormularFeld, VersandDetail, VersandKurz, VersandUebersicht } from '../../api';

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
  nachweis: null,
  vormonat: null,
  ...ueber,
});

export const FORMULAR_ADRESSE = 'https://karriere.tannrain.example/bewerben/1';

export function feld(ueber: Partial<FormularFeld> & { id: string }): FormularFeld {
  return { schritt: 1, beschriftung: ueber.id, art: 'text', pflicht: true, optionen: [], wert: '', quelle: 'offen', einwilligung: false, link: '', merkbar: true, gemerkt: false, ...ueber };
}

export const formular = (ueber: Partial<Formular> = {}): Formular => ({
  pruefbar: true,
  zustand: '',
  grund: '',
  geprueft_am: null,
  felder: [],
  bilder: [],
  belege: [],
  pruefsumme: '',
  ...ueber,
});

/** Stelle mit Online-Formular; `f` ändert das Formular, `ueber` den Versand. */
export const mitFormular = (f: Partial<Formular> = {}, ueber: Partial<VersandDetail> = {}) =>
  versand({
    empfaenger: '',
    weg: { art: 'formular', adresse: FORMULAR_ADRESSE, fundstelle: 'https://tannrain.example/jobs/1', aus_inserat: true },
    formular: formular(f),
    ...ueber,
  });

/** Ausgefüllt, noch nicht als geprüft gespeichert. */
export const AUSGEFUELLT: Partial<Formular> = {
  zustand: 'bereit',
  pruefsumme: 'formular-1',
  bilder: ['schritt-1.png', 'schritt-2.png'],
  felder: [
    feld({ id: 'vorname', beschriftung: 'Vorname', wert: 'Erika', quelle: 'regel' }),
    feld({ id: 'ort', beschriftung: 'Wo wohnst du?', wert: 'Musterdorf', quelle: 'zuordnung' }),
    feld({ id: 'website', beschriftung: 'Website', pflicht: false }),
    feld({ id: 'start', beschriftung: 'Eintritt ab', art: 'datum', wert: '2027-02-01', quelle: 'antwort', gemerkt: true, schritt: 2 }),
    feld({ id: 'cv', beschriftung: 'Lebenslauf', art: 'datei', optionen: ['gesamt', 'lebenslauf'], wert: 'Lebenslauf.pdf', quelle: 'datei', schritt: 2 }),
    feld({ id: 'dsg', beschriftung: 'Ich akzeptiere den Datenschutz', art: 'haken', einwilligung: true, wert: 'ja', quelle: 'antwort', schritt: 2 }),
  ],
};

/** Vom Nutzer geprüft und bereit zur Freigabe. */
export const formularBereit = (ueber: Partial<VersandDetail> = {}, f: Partial<Formular> = {}) =>
  mitFormular({ ...AUSGEFUELLT, ...f }, { stand: 'bereit', weg_bestaetigt: true, empfaenger: FORMULAR_ADRESSE, pruefsumme: 'summe-1', ...ueber });
