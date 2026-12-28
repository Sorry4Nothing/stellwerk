import { describe, expect, it } from 'vitest';
import { STANDARD, filterAusAdresse, filterInAdresse, grundfilter, istStandard, listenfilter, mailAdresse, mitAnsicht, pensumText, sichereAdresse, zahlenfilter, type Filter, textHinweis } from './filter';

const mit = (teil: Partial<Filter>): Filter => ({ ...STANDARD, ...teil });
const gesetzt = (o: object) => Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined));

describe('Parameter an den Server', () => {
  it('Standard: nur offene, nicht aussortierte, nicht abgelaufene, bewertete Stellen nach Match', () => {
    expect(gesetzt(listenfilter(STANDARD))).toEqual({ status: 'gefunden,dossier_bereit', ohne_aus: '1', offen: '1', bewertet: 'ja', sortierung: 'match' });
  });

  it('übersetzt jeden Filter', () => {
    const f = mit({ suche: ' react ', status: 'alle', match: '80', firma: 'Alpha AG', vermittler: 'direkt', pensum: '80', vorbehalt: 'ausblenden', aussortierte: true, abgelaufene: true, sortierung: 'titel' });
    expect(gesetzt(listenfilter(f))).toEqual({ suche: 'react', min_match: 80, firma: 'Alpha AG', vermittler: 'nein', pensum: 80, vorbehalt: 'ohne', bewertet: 'ja', sortierung: 'titel' });
    expect(grundfilter(mit({ vermittler: 'vermittler', vorbehalt: 'nur', status: 'beworben' }))).toMatchObject({ vermittler: 'ja', vorbehalt: 'nur', status: 'beworben' });
  });

  it('die Zahlen bekommen Reiter und Match für «neu», aber keine Sortierung', () => {
    expect(zahlenfilter(mit({ match: '80' }))).toMatchObject({ bewertet: 'ja', min_match: 80 });
    expect(zahlenfilter(STANDARD)).not.toHaveProperty('sortierung');
    expect(zahlenfilter(mitAnsicht(STANDARD, 'initiativ'))).not.toHaveProperty('bewertet');
  });
});

describe('Reiter', () => {
  it('«Noch nicht bewertet» sortiert nach Neuestem und kennt keinen Match', () => {
    const f = mitAnsicht(mit({ match: '80', suche: 'react' }), 'unbewertet');
    expect(f).toMatchObject({ sortierung: 'neu', match: 'alle', suche: 'react' });
    expect(filterInAdresse(f).toString()).toBe('ansicht=unbewertet&q=react');
    expect(gesetzt(listenfilter(f))).toMatchObject({ bewertet: 'nein', sortierung: 'neu' });
    expect(mitAnsicht(f, 'bewertet').sortierung).toBe('match');
    expect(filterAusAdresse(new URLSearchParams('ansicht=unbewertet&sort=match&match=80'))).toMatchObject({ sortierung: 'neu', match: 'alle' });
  });

  it('alte Adressen mit match=ohne führen auf «Noch nicht bewertet»', () => {
    expect(filterAusAdresse(new URLSearchParams('match=ohne&q=react'))).toMatchObject({ ansicht: 'unbewertet', match: 'alle', suche: 'react', sortierung: 'neu' });
  });

  it('der Reiter allein ist kein Filter', () => {
    expect(istStandard(mitAnsicht(STANDARD, 'unbewertet'))).toBe(true);
    expect(istStandard(mit({ vorbehalt: 'nur' }))).toBe(false);
  });
});

describe('Adresse', () => {
  it('schreibt nur Abweichungen und liest sie wieder', () => {
    expect(istStandard(STANDARD)).toBe(true);
    const f = mit({ suche: 'react', status: 'alle', vermittler: 'direkt', aussortierte: true });
    const p = filterInAdresse(f);
    expect(p.toString()).toBe('q=react&status=alle&vermittler=direkt&aussortierte=1');
    expect(filterAusAdresse(p)).toEqual(f);
  });

  it('fällt bei unbekannten Werten auf den Standard zurück', () => {
    expect(filterAusAdresse(new URLSearchParams('status=quatsch&match=999&sort=x'))).toEqual(STANDARD);
  });
});

describe('Hilfen', () => {
  it('formatiert das Pensum', () => {
    expect(pensumText({ pensum_min: 80, pensum_max: 100 })).toBe('80–100\u00a0%');
    expect(pensumText({ pensum_min: 100, pensum_max: 100 })).toBe('100\u00a0%');
    expect(pensumText({ pensum_min: 0, pensum_max: 0 })).toBe('');
  });

  it('macht nur http und https zu Links', () => {
    expect(sichereAdresse('https://beispiel.example/a')).toBe('https://beispiel.example/a');
    expect(sichereAdresse('javascript:alert(1)')).toBeNull();
    expect(sichereAdresse('data:text/html,<b>x</b>')).toBeNull();
    expect(sichereAdresse('kein link')).toBeNull();
  });

  it('macht nur schlichte Mail-Adressen zu mailto', () => {
    expect(mailAdresse(' jobs@alpha.example ')).toBe('mailto:jobs@alpha.example');
    expect(mailAdresse('jobs@alpha.example?bcc=x@y.example')).toBeNull();
    expect(mailAdresse('Telefon 000 000 00 00')).toBeNull();
  });
});

it('textHinweis sagt nur ohne Text etwas', () => {
  expect(textHinweis({ text: 'Inserat', text_suche: 'laeuft' })).toBe('');
  expect(textHinweis({ text: ' ', text_suche: 'laeuft' })).toBe('Text wird gesucht');
  expect(textHinweis({ text: '', text_suche: 'nicht_gefunden' })).toBe('Kein Text gefunden');
  expect(textHinweis({ text: '' })).toBe('Inserat-Text fehlt');
});
