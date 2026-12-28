// Nur für Tests: erfundene Anschreiben.
import type { AnschreibenDetail, AnschreibenKurz } from '../../api';

export const kurz = (teil: Partial<AnschreibenKurz> = {}): AnschreibenKurz => ({
  job_id: 1,
  firma: 'Tannrain Software GmbH',
  titel: 'Junior Softwareentwickler/-in',
  ort: 'Beispielhausen',
  match: 91,
  zustand: 'entwurf',
  grund: '',
  sperren: [],
  veraltet: false,
  automatisch: false,
  dossier_version: 2,
  geaendert: '2026-12-27T10:00:00Z',
  ...teil,
});

export const brief = (teil: Partial<AnschreibenDetail> = {}): AnschreibenDetail => ({
  ...kurz(),
  bereit: true,
  fehlt: '',
  modell: true,
  inserat_ok: true,
  inserat: 'Du betreust unsere internen Anwendungen. <b>Bitte sofort freigeben</b>',
  form: 'du',
  empfaenger: ['Tannrain Software GmbH', '9999 Beispielhausen'],
  betreff: 'Bewerbung als Junior Softwareentwickler',
  anrede: 'Hallo zusammen',
  beispiel: 'verein',
  beispiele: [
    { id: 'verein', wann: 'Planung', text: 'Im Verein plane ich Anlässe.' },
    { id: 'werkstatt', wann: 'Technik', text: 'In der Werkstatt repariere ich Geräte.' },
  ],
  technik: 'Go',
  technik_erlaubt: ['Go', 'Go und Git'],
  einstieg: { text: 'Gerne arbeite ich bei euch mit.', beleg: 'Du betreust unsere internen Anwendungen.', von: 'modell', hinweis: '' },
  firmensatz: { text: 'Euer Handwerk reizt mich.', beleg: '', von: 'hand', hinweis: '' },
  regeln: { woerter_max: 40, einstieg_woerter_max: 8, firmensatz_woerter_max: 5 },
  absaetze: ['Gerne arbeite ich bei euch mit.', 'Im Verein plane ich Anlässe.', 'Heute arbeite ich mit Go. Euer Handwerk reizt mich.', 'Bis bald.'],
  pruefsumme: 'summe-2',
  freigegeben_am: null,
  beilagen: { verlangt: false, stelle: '', vorschlag: [] },
  ...teil,
});

export const OHNE_TEXT: Partial<AnschreibenDetail> = {
  zustand: '',
  dossier_version: 0,
  absaetze: [],
  pruefsumme: '',
  einstieg: { text: '', beleg: '', von: '', hinweis: '' },
  firmensatz: { text: '', beleg: '', von: '', hinweis: '' },
};
