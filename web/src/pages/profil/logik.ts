// Reine Funktionen der Profil-Seite (ohne React), damit sie sich einzeln testen lassen.
import type { Angaben, Kenntnis, Profil, Stufe, Unterschied } from '../../api';

export const STUFEN: readonly { wert: Stufe; label: string }[] = [
  { wert: 'alltag', label: 'Im Alltag' },
  { wert: 'gut', label: 'Gut' },
  { wert: 'grundlagen', label: 'Grundlagen' },
];

export const ART_NAMEN: Record<Unterschied['art'], string> = {
  kenntnis: 'Kenntnis',
  stufe: 'Stufe',
  erfahrung: 'Erfahrung',
  angabe: 'Angabe',
};

export const ANGABEN_FELDER: readonly { feld: keyof Angaben; label: string; beispiel?: string }[] = [
  { feld: 'email', label: 'E-Mail' },
  { feld: 'telefon', label: 'Telefon' },
  { feld: 'wohnort', label: 'Wohnort' },
  { feld: 'sprachen', label: 'Sprachen' },
  { feld: 'ausweis', label: 'Ausweis' },
  { feld: 'verfuegbar_ab', label: 'Verfügbar ab' },
  { feld: 'pensum', label: 'Pensum' },
];

export const MAX_DATEI = 2 * 1024 * 1024;
export const ERLAUBTE_ENDUNGEN = ['.pdf', '.docx', '.md', '.txt'] as const;

const gleich = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Fehlertext fürs Hinzufügen einer Kenntnis, oder undefined, wenn sie passt. */
export function kenntnisFehler(name: string, vorhanden: Kenntnis[]): string | undefined {
  const n = name.trim();
  if (!n) return 'Schreib zuerst, was du kannst.';
  if (n.length > 60) return 'Der Name ist zu lang (höchstens 60 Zeichen).';
  const doppelt = vorhanden.find((k) => gleich(k.name, n));
  if (doppelt) return `${doppelt.name} steht schon in deinem Profil.`;
  return undefined;
}

/** Wie der Server: nur ein einfacher Check, ob eine Adresse wie x@y.z aussieht. */
export function emailFehler(email: string): string | undefined {
  const m = email.trim();
  if (!m) return undefined;
  if (!m.includes('@')) return 'Der E-Mail-Adresse fehlt das @, zum Beispiel robin@example.ch.';
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(m)) return 'Die E-Mail-Adresse ist nicht vollständig, zum Beispiel robin@example.ch.';
  return undefined;
}

/** Prüft eine Datei, bevor sie hochgeladen wird. Der Server prüft zusätzlich am Inhalt. */
export function dateiFehler(datei: { name: string; size: number }): { titel: string; text: string } | undefined {
  const endung = datei.name.toLowerCase().slice(datei.name.lastIndexOf('.'));
  if (!(ERLAUBTE_ENDUNGEN as readonly string[]).includes(endung)) {
    return { titel: 'Dateityp nicht erlaubt', text: 'Nimm ein PDF, Word-Dokument (.docx), Markdown oder Text.' };
  }
  if (datei.size > MAX_DATEI) return { titel: 'Datei zu gross', text: 'Die Datei ist grösser als 2 MB.' };
  if (datei.size === 0) return { titel: 'Datei nicht lesbar', text: 'Die Datei ist leer.' };
  return undefined;
}

/** Titel der Fehlerkarte nach Status der Antwort. */
export function uploadFehlerTitel(status: number): string {
  if (status === 413) return 'Datei zu gross';
  if (status === 415) return 'Dateityp nicht erlaubt';
  if (status === 422) return 'Datei nicht lesbar';
  if (status === 429) return 'Bitte warten';
  return 'Hochladen fehlgeschlagen';
}

export function ueberschrift(p: Profil): { titel: string; unter: string } {
  return { titel: p.name || 'Profil', unter: [p.titel, p.angaben.wohnort].filter(Boolean).join(', ') };
}

export const istLeer = (p: Profil) => p.kenntnisse.length === 0 && p.erfahrung.length === 0;

export function dateigroesse(bytes: number): string {
  return bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1).replace('.', ',')} MB`;
}
