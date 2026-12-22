import { describe, expect, it } from 'vitest';
import { dateiFehler, dateigroesse, emailFehler, istLeer, kenntnisFehler, ueberschrift, uploadFehlerTitel } from './logik';

describe('kenntnisFehler', () => {
  const da = [{ name: 'React', stufe: 'alltag' as const }];
  it('erkennt doppelte Kenntnisse ohne Rücksicht auf Gross- und Kleinschreibung', () => {
    expect(kenntnisFehler(' react ', da)).toBe('React steht schon in deinem Profil.');
  });
  it('lehnt leere und zu lange Namen ab', () => {
    expect(kenntnisFehler('  ', da)).toMatch(/zuerst/);
    expect(kenntnisFehler('x'.repeat(61), da)).toMatch(/zu lang/);
  });
  it('lässt neue Namen durch', () => expect(kenntnisFehler('Go', da)).toBeUndefined());
});

describe('emailFehler', () => {
  it('nennt das fehlende @', () => expect(emailFehler('robin.keller.example.ch')).toMatch(/fehlt das @/));
  it('prüft Punkt nach dem @', () => expect(emailFehler('robin@beispiel')).toMatch(/nicht vollständig/));
  it('erlaubt leer und gültig', () => {
    expect(emailFehler('')).toBeUndefined();
    expect(emailFehler('max.muster@example.ch')).toBeUndefined();
  });
});

describe('dateiFehler', () => {
  it('lässt PDF, Word, Markdown und Text bis 2 MB durch', () => {
    for (const n of ['a.pdf', 'B.DOCX', 'c.md', 'd.txt']) expect(dateiFehler({ name: n, size: 1000 })).toBeUndefined();
  });
  it('lehnt andere Typen, zu grosse und leere Dateien ab', () => {
    expect(dateiFehler({ name: 'a.exe', size: 10 })?.titel).toBe('Dateityp nicht erlaubt');
    expect(dateiFehler({ name: 'ohne-endung', size: 10 })?.titel).toBe('Dateityp nicht erlaubt');
    expect(dateiFehler({ name: 'a.pdf', size: 2 * 1024 * 1024 + 1 })?.titel).toBe('Datei zu gross');
    expect(dateiFehler({ name: 'a.pdf', size: 0 })?.titel).toBe('Datei nicht lesbar');
  });
});

describe('Kleinkram', () => {
  it('Titel nach Status', () => {
    expect(uploadFehlerTitel(413)).toBe('Datei zu gross');
    expect(uploadFehlerTitel(415)).toBe('Dateityp nicht erlaubt');
    expect(uploadFehlerTitel(422)).toBe('Datei nicht lesbar');
    expect(uploadFehlerTitel(500)).toBe('Hochladen fehlgeschlagen');
  });
  it('Überschrift fällt auf «Profil» zurück', () => {
    const leer = { name: '', titel: '', kenntnisse: [], erfahrung: [], angaben: { wohnort: '' } } as never;
    expect(ueberschrift(leer)).toEqual({ titel: 'Profil', unter: '' });
    expect(istLeer(leer)).toBe(true);
  });
  it('Dateigrösse in KB und MB, mit Komma', () => {
    expect(dateigroesse(10)).toBe('1 KB');
    expect(dateigroesse(1536 * 1024)).toBe('1,5 MB');
  });
});
