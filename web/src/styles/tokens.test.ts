import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

const css = readFileSync(resolve(process.cwd(), 'src/styles/tokens.css'), 'utf8');

/** Liest die --variablen aus dem Block hinter dem Selektor. */
function block(selektor: string): Record<string, string> {
  const start = css.indexOf(selektor + ' {');
  if (start < 0) throw new Error(`Selektor fehlt: ${selektor}`);
  const ende = css.indexOf('}', start);
  const out: Record<string, string> = {};
  for (const m of css.slice(start, ende).matchAll(/(--[\w-]+):\s*([^;]+);/g)) out[m[1]!] = m[2]!.trim();
  return out;
}

const dunkel = block(':root');
const hell = block(":root[data-theme='hell']");
const hellSystem = block(":root:not([data-theme='dunkel'])");

// WCAG 2.2: relative Leuchtdichte und Kontrastverhältnis (nicht gerundet).
function leuchtdichte(hex: string): number {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const l = c.map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)) as [number, number, number];
  return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2];
}
export function kontrast(a: string, b: string): number {
  const [hi, lo] = [leuchtdichte(a), leuchtdichte(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

// [Vordergrund, Hintergrund, Minimum, Zweck]
const PAARE: [string, string, number, string][] = [
  // Text 4,5:1
  ['--text', '--bg', 4.5, 'Text auf Seite'],
  ['--text', '--flaeche', 4.5, 'Text auf Fläche'],
  ['--text', '--flaeche-2', 4.5, 'Text auf Karte'],
  ['--text', '--aktiv', 4.5, 'Text auf aktivem Eintrag'],
  ['--gedaempft', '--bg', 4.5, 'Nebentext auf Seite'],
  ['--gedaempft', '--leiste', 4.5, 'Navigation inaktiv'],
  ['--gedaempft', '--flaeche', 4.5, 'Nebentext auf Fläche'],
  ['--gedaempft', '--flaeche-2', 4.5, 'Nebentext/Chip auf Karte'],
  ['--auf-akzent', '--akzent', 4.5, 'Primärer Button'],
  ['--akzent-text', '--bg', 4.5, 'Akzenttext auf Seite'],
  ['--akzent-text', '--flaeche', 4.5, 'Akzenttext auf Fläche'],
  ['--akzent-text', '--flaeche-2', 4.5, 'Akzent-Chip'],
  ['--gruen', '--bg', 4.5, 'Grün auf Seite'],
  ['--gruen', '--flaeche-2', 4.5, 'Grün-Chip'],
  ['--blau', '--bg', 4.5, 'Blau auf Seite'],
  ['--blau', '--flaeche-2', 4.5, 'Blau-Chip'],
  ['--fehler-text', '--fehler-flaeche', 4.5, 'Fehlerbox'],
  ['--auf-gefahr', '--gefahr', 4.5, 'Gefährlicher Button'],
  ['--toast-text', '--toast-bg', 4.5, 'Toast'],
  ['--bg', '--text', 4.5, 'Gewähltes Segment'],
  // Bedienelemente 3:1. Der orange Button grenzt sich im hellen Design mit 2,6:1 ab; erlaubt, weil der Text
  // (nicht die Fläche) ihn kenntlich macht und seine Beschriftung 4,5:1 hat (WCAG 1.4.11).
  ['--rahmen', '--bg', 3, 'Feldrahmen'],
  ['--rahmen', '--flaeche', 3, 'Schalter aus, Rahmen in Dialog'],
  ['--fokus', '--bg', 3, 'Fokusring auf Seite'],
  ['--fokus', '--flaeche', 3, 'Fokusring auf Fläche'],
  ['--fokus', '--flaeche-2', 3, 'Fokusring auf Karte'],
  ['--gruen-flaeche', '--flaeche', 3, 'Schalter an'],
  ['--akzent-text', '--bg', 3, 'Fehlerrahmen im Feld'],
  ['--toast-text', '--toast-bg', 3, 'Fokusring im Toast'],
];

const DAUMEN = '#ffffff'; // Griff des Schalters
const THEMEN = { dunkel, hell } as const;

describe.each(Object.entries(THEMEN))('Kontrast im Design %s', (_name, t) => {
  it.each(PAARE)('%s auf %s mindestens %s:1 (%s)', (fg, bg, min) => {
    const a = t[fg];
    const b = t[bg];
    if (!a || !b) throw new Error(`Token fehlt: ${fg} oder ${bg}`);
    expect(kontrast(a, b)).toBeGreaterThanOrEqual(min);
  });

  it('Schalter-Griff hebt sich von Schalter an und aus ab (3:1)', () => {
    expect(kontrast(DAUMEN, t['--gruen-flaeche']!)).toBeGreaterThanOrEqual(3);
    expect(kontrast(DAUMEN, t['--rahmen']!)).toBeGreaterThanOrEqual(3);
  });
});

describe('Hell-Block', () => {
  it('gilt per Schalter und per Systemeinstellung gleich', () => {
    const { 'color-scheme': _ignored, ...a } = hell as Record<string, string>;
    void _ignored;
    expect(hellSystem).toEqual(a);
  });
});
