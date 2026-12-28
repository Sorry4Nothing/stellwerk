import type { Bewerbung, Bewerbungsform, NachweisAngaben, NachweisEintrag } from '../../api';
import { isoZuCH } from '../../ui';

const datumsteil = (iso: string, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('de-CH', { ...o, timeZone: 'UTC' }).format(new Date(`${iso}T00:00:00Z`));

/** «2026-12» -> «Dezember» */
export const monatsName = (monat: string) => datumsteil(`${monat}-01`, { month: 'long' });
/** «2026-12» -> «Dezember 2026» */
export const monatJahr = (monat: string) => datumsteil(`${monat}-01`, { month: 'long', year: 'numeric' });
/** «2027-01-05» -> «5. Januar» */
export const fristText = (iso: string) => datumsteil(iso, { day: 'numeric', month: 'long' });

export function monatPlus(monat: string, n: number): string {
  const d = new Date(`${monat}-01T00:00:00Z`);
  d.setUTCMonth(d.getUTCMonth() + n);
  return d.toISOString().slice(0, 7);
}

export const FORMEN: readonly { wert: Bewerbungsform; label: string }[] = [
  { wert: 'elektronisch', label: 'Elektronisch' },
  { wert: 'brieflich', label: 'Brieflich' },
  { wert: 'persoenlich', label: 'Persönlich' },
  { wert: 'telefonisch', label: 'Telefonisch' },
];

const ERGEBNISSE: Record<NachweisEintrag['ergebnis'], string> = {
  offen: 'Noch offen',
  gespraech: 'Vorstellungsgespräch',
  anstellung: 'Anstellung',
  absage: 'Absage',
};

/** Eine Zeile der Maske. `waehlen`: im Job-Room anzukreuzen, dort gibt es nichts zu kopieren. */
export interface Feld {
  schluessel: string;
  name: string;
  wert: string;
  waehlen?: boolean;
  fehlt?: boolean;
}

/** Reihenfolge und Namen wie in der Maske «Arbeitsbemühungen erfassen» im Job-Room. Leeres, das niemand verlangt, fällt weg. */
export function felder(e: NachweisEintrag): Feld[] {
  const alle: Feld[] = [
    { schluessel: 'datum', name: 'Datum', wert: isoZuCH(e.datum) },
    { schluessel: 'form', name: 'Bewerbungsform', wert: FORMEN.find((f) => f.wert === e.form)?.label ?? '', waehlen: true },
    { schluessel: 'firma', name: 'Unternehmen', wert: e.firma },
    { schluessel: 'strasse', name: 'Strasse und Nr.', wert: e.strasse },
    { schluessel: 'plz_ort', name: 'PLZ und Ort', wert: e.plz_ort },
    { schluessel: 'kontaktperson', name: 'Kontaktperson', wert: e.kontaktperson },
    { schluessel: 'email', name: 'E-Mail', wert: e.email },
    { schluessel: 'link', name: 'Online-Formular', wert: e.link },
    { schluessel: 'telefon', name: 'Telefonnummer', wert: e.telefon },
    { schluessel: 'titel', name: 'Stellenbezeichnung', wert: e.titel },
    { schluessel: 'zuweisung_rav', name: 'Zuweisung des RAV', wert: e.zuweisung_rav === null ? '' : e.zuweisung_rav ? 'Ja' : 'Nein', waehlen: true },
    { schluessel: 'pensum', name: 'Arbeitspensum', wert: e.pensum === 'vollzeit' ? 'Vollzeit' : e.pensum === 'teilzeit' ? 'Teilzeit' : '', waehlen: true },
    { schluessel: 'ergebnis', name: 'Ergebnis', wert: ERGEBNISSE[e.ergebnis], waehlen: true },
    { schluessel: 'absagegrund', name: 'Absagegrund', wert: e.absagegrund },
  ];
  return alle.map((f) => ({ ...f, fehlt: e.fehlt.includes(f.schluessel) })).filter((f) => f.wert || f.fehlt);
}

export const ORT_HINWEIS = 'Ohne deine Angabe steht hier der Arbeitsort aus dem Inserat. Die Adresse der Firma kann abweichen.';

export const alsAngaben = (e: NachweisEintrag): Required<NachweisAngaben> => ({
  strasse: e.strasse,
  plz_ort: e.plz_ort,
  kontaktperson: e.kontaktperson,
  email: e.email,
  link: e.link,
  telefon: e.telefon,
  zuweisung_rav: e.zuweisung_rav,
  pensum: e.pensum || null,
  absagegrund: e.absagegrund,
});

/** Nur was der Nutzer geändert hat: sonst würden Werte aus der Stelle zu seinen Angaben. */
export const geaendert = (vorher: NachweisAngaben, a: NachweisAngaben): NachweisAngaben =>
  Object.fromEntries(Object.entries(a).filter(([k, wert]) => wert !== vorher[k as keyof NachweisAngaben]));

/** Nachtragen geht, solange die Bewerbung offen ist und Stellwerk sie nicht selbst verschickt oder verschicken wird. */
export const kannVonHand = (b: Bewerbung) =>
  (b.status === 'gefunden' || b.status === 'dossier_bereit') && !['geplant', 'laeuft', 'verschickt', 'unklar'].includes(b.versand?.stand ?? '');

/**
 * Kopiert den Text aus `el`. `navigator.clipboard` gibt es nur über HTTPS oder auf localhost, das Dashboard läuft im
 * Heimnetz aber oft über HTTP. Dann hilft der alte Befehl; geht auch der nicht, bleibt der Text markiert für Ctrl+C.
 */
export async function kopieren(el: HTMLElement): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(el.textContent ?? '');
    return true;
  } catch {
    const auswahl = window.getSelection();
    auswahl?.selectAllChildren(el);
    const ok = document.execCommand('copy');
    if (ok) auswahl?.removeAllRanges();
    return ok;
  }
}
