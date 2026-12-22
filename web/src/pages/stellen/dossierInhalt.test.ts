import { describe, expect, it } from 'vitest';
import { dossierLesen } from './dossierInhalt';
import { DOSSIER_JSON } from './testdaten';

describe('dossierLesen', () => {
  it('liest Anschreiben und Lebenslauf', () => {
    const d = dossierLesen(DOSSIER_JSON);
    expect(d.brief?.betreff).toBe('Bewerbung als Junior Softwareentwickler');
    expect(d.brief?.absaetze).toHaveLength(2);
    expect(d.cv?.[0]).toEqual({
      titel: 'Ausbildung',
      eintraege: [{ zeit: '2020–2024', was: 'Informatiker EFZ', wo: 'Musterdorf', text: 'Applikationsentwicklung' }],
      zeilen: [{ links: 'Sprachen', rechts: 'Deutsch' }],
    });
    expect(d.untertitel).toBe('Informatiker EFZ');
  });

  it('ergibt bei Unsinn leere Teile statt eines Fehlers', () => {
    expect(dossierLesen('kein json')).toEqual({ brief: null, cv: null, untertitel: '' });
    expect(dossierLesen('[1,2]')).toEqual({ brief: null, cv: null, untertitel: '' });
    const d = dossierLesen('{"brief":{"absaetze":[1,null,{"a":1},"Text"]},"cv":[null,{"eintraege":"x"}]}');
    expect(d.brief?.absaetze).toEqual(['1', 'Text']);
    expect(d.cv).toEqual([{ titel: '', eintraege: [], zeilen: [] }]);
  });
});
