import { expect, it } from 'vitest';
import type { Herkunft } from '../../api';
import { herkunftText } from './herkunft';

const q = (name: string, art: Herkunft['art'] = 'portal') => ({ name, art });

it('nennt die Herkunft knapp', () => {
  expect(herkunftText(undefined)).toBe('');
  expect(herkunftText([])).toBe('');
  expect(herkunftText([q('Muster AG', 'firma')])).toBe('Quelle: Firmenseite');
  expect(herkunftText([q('Job-Mails', 'mail'), q('Adzuna', 'adzuna')])).toBe('Quellen: Job-Mail, Adzuna');
  expect(herkunftText([q('A'), q('B'), q('C'), q('D')])).toBe('Quellen: A, B und 2 weitere');
});
