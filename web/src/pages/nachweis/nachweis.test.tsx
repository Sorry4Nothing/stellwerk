import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { NachweisEintrag, NachweisMonat } from '../../api';
import { apiErsatz, json, zeige } from '../stellen/testdaten';
import NachweisSeite from './index';
import { felder } from './logik';

afterEach(() => vi.unstubAllGlobals());

const eintrag = (id: number, ueber: Partial<NachweisEintrag> = {}): NachweisEintrag => ({
  job_id: id, datum: '2026-12-03', von_hand: false, form: 'elektronisch', firma: `Firma ${id} AG`, strasse: 'Beispielweg 1', plz_ort: '9999 Musterdorf',
  kontaktperson: '', email: `jobs@f${id}.example`, link: '', telefon: '', titel: 'Entwickler/-in', zuweisung_rav: false, pensum: 'vollzeit',
  ergebnis: 'offen', absagegrund: '', fehlt: [], zustand: 'offen', grund: '', uebertragen_am: null, ...ueber,
});

function start(eintraege: NachweisEintrag[], ueber: Partial<NachweisMonat> = {}, pfad = '/n', status = 200) {
  const aufrufe = apiErsatz((a) => {
    if (a.pfad.startsWith('/nachweis')) {
      const m: NachweisMonat = { aktiv: true, monat: '2026-12', ziel: 10, frist: '2027-01-05', verschickt: eintraege.length, uebertragen: eintraege.filter((e) => e.zustand === 'uebertragen').length, eintraege, ungezaehlte: [], ...ueber };
      return json(200, m);
    }
    if (a.methode === 'PUT') {
      const e = eintraege.find((x) => a.pfad === `/jobs/${x.job_id}/nachweis/zustand`);
      if (e && status === 200) Object.assign(e, a.body);
      return status === 200 ? json(200, { ok: true }) : json(status, { fehler: 'Geht gerade nicht.' });
    }
    return undefined;
  });
  zeige({ '/n': <NachweisSeite uhr={() => new Date('2026-12-28T09:00:00Z')} /> }, pfad);
  return aufrufe;
}
const puts = (aufrufe: ReturnType<typeof start>) => aufrufe.filter((a) => a.methode === 'PUT').map((a) => [a.pfad, a.body]);

describe('Nachweis', () => {
  it('zeigt Zahlen, Frist und die erste offene Bewerbung mit allen Feldern, kopiert und hakt ab', async () => {
    const nutzer = userEvent.setup();
    const aufrufe = start([eintrag(1), eintrag(2, { zustand: 'fehlgeschlagen', grund: 'Seite nicht erreichbar' }), eintrag(3, { zustand: 'uebertragen' })]);
    expect(await screen.findByText('3 von 10 verschickt')).toBeInTheDocument();
    expect(screen.getByText(/1 im Job-Room, Frist 5\. Januar/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Firma 1 AG.*Offen/ })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('button', { name: /Firma 2 AG.*Fehlgeschlagen/ })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByRole('button', { name: /Firma 3 AG.*Übertragen/ })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Job-Room öffnen/ })).toHaveAttribute('href', 'https://www.job-room.ch');

    await nutzer.click(screen.getByRole('button', { name: 'Unternehmen kopieren' }));
    expect(await navigator.clipboard.readText()).toBe('Firma 1 AG');
    expect(await screen.findByText('Unternehmen kopiert')).toBeInTheDocument();

    await nutzer.click(screen.getByRole('button', { name: 'Im Job-Room eingetragen' }));
    expect(await screen.findByRole('heading', { name: '1 noch nicht im Job-Room' })).toHaveFocus();
    expect(screen.getByRole('button', { name: /Firma 2 AG/ })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Letzter Versuch: Seite nicht erreichbar')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(puts(aufrufe)).toEqual([['/jobs/1/nachweis/zustand', { zustand: 'uebertragen', grund: '' }], ['/jobs/1/nachweis/zustand', { zustand: 'offen', grund: '' }]]));
  });

  it('hakt mit einem Doppelklick nur eine Bewerbung ab', async () => {
    const nutzer = userEvent.setup();
    const aufrufe = start([eintrag(1), eintrag(2)]);
    await nutzer.dblClick(await screen.findByRole('button', { name: 'Im Job-Room eingetragen' }));
    expect(await screen.findByRole('heading', { name: '1 noch nicht im Job-Room' })).toBeInTheDocument();
    expect(puts(aufrufe)).toHaveLength(1);
  });

  it('sagt, was fehlt, und fragt danach statt zu raten', async () => {
    const nutzer = userEvent.setup();
    const aufrufe = start([eintrag(1, { strasse: '', zuweisung_rav: null, pensum: '', fehlt: ['strasse', 'zuweisung_rav', 'pensum'] })]);
    expect(await screen.findAllByText('Fehlt')).toHaveLength(3);
    await nutzer.click(screen.getByRole('button', { name: 'Angaben ergänzen' }));
    const d = within(screen.getByRole('dialog'));
    expect(d.getByRole('radio', { name: 'Nein' })).not.toBeChecked();
    await nutzer.click(d.getByRole('radio', { name: 'Nein' }));
    await nutzer.type(d.getByLabelText('Strasse und Nr.'), 'Testgasse 2');
    await nutzer.click(d.getByRole('button', { name: 'Angaben speichern' }));
    await waitFor(() => expect(puts(aufrufe)[0]?.[1]).toEqual({ zuweisung_rav: false, strasse: 'Testgasse 2' }));
  });

  it('schickt nur geänderte Angaben und sagt, woher der Ort kommt', async () => {
    const nutzer = userEvent.setup();
    const link = `https://muster.example/${'a'.repeat(300)}`;
    const aufrufe = start([eintrag(1, { strasse: '', email: '', link, kontaktperson: 'Erika\nMuster' })]);
    expect(await screen.findByText(/Arbeitsort aus dem Inserat/)).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Angaben ergänzen' }));
    const d = within(screen.getByRole('dialog'));
    expect(d.getByLabelText('PLZ und Ort')).toHaveAccessibleDescription(/Arbeitsort aus dem Inserat/);
    await nutzer.type(d.getByLabelText('Link zum Online-Formular'), 'b');
    await nutzer.clear(d.getByLabelText('PLZ und Ort'));
    await nutzer.click(d.getByRole('button', { name: 'Angaben speichern' }));
    await waitFor(() => expect(puts(aufrufe)[0]?.[1]).toEqual({ link: `${link}b`, plz_ort: '' }));
  });

  it('trägt von Hand nach, nie mit einem Tag in der Zukunft und nie ohne Form', async () => {
    const nutzer = userEvent.setup();
    const aufrufe = start([], { ungezaehlte: [{ job_id: 7, titel: 'Koch', firma: 'Rietwerk AG', datum: '2026-12-10' }] });
    await nutzer.click(await screen.findByRole('button', { name: 'Datum und Form für Rietwerk AG angeben' }));
    const d = within(screen.getByRole('dialog'));
    expect(d.getByLabelText('Verschickt am')).toHaveValue(''); // der Tag des Statuswechsels ist nicht der Tag des Versands
    await nutzer.type(d.getByLabelText('Verschickt am'), '29.12.2026');
    await nutzer.click(d.getByRole('button', { name: 'Bewerbung eintragen' }));
    expect(d.getByText('Dieser Tag liegt in der Zukunft.')).toBeInTheDocument();
    expect(d.getByText('Wähl eine Form.')).toBeInTheDocument();
    expect(puts(aufrufe)).toEqual([]);
    await nutzer.clear(d.getByLabelText('Verschickt am'));
    await nutzer.type(d.getByLabelText('Verschickt am'), '09.12.2026');
    await nutzer.click(d.getByRole('radio', { name: 'Brieflich' }));
    await nutzer.click(d.getByRole('button', { name: 'Bewerbung eintragen' }));
    await waitFor(() => expect(puts(aufrufe)).toEqual([['/jobs/7/nachweis/von-hand', { datum: '2026-12-09', form: 'brieflich' }]]));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Noch nichts verschickt' })).toHaveFocus());
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('behält bei einem Fehler Stand und Eingaben', async () => {
    const nutzer = userEvent.setup();
    start([eintrag(1)], {}, '/n', 409);
    await nutzer.click(await screen.findByRole('button', { name: 'Im Job-Room eingetragen' }));
    expect(await screen.findByText(/Nicht gespeichert.*Geht gerade nicht/)).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Hat nicht geklappt' }));
    const d = within(screen.getByRole('dialog'));
    await nutzer.type(d.getByRole('textbox'), 'Wartung');
    await nutzer.click(d.getByRole('button', { name: 'Als fehlgeschlagen merken' }));
    expect(await d.findByRole('alert')).toHaveTextContent('Geht gerade nicht.');
    expect(d.getByRole('textbox')).toHaveValue('Wartung');
  });

  it('kennt leer, ausgeschaltet und den Wechsel des Monats', async () => {
    const aufrufe = start([], { monat: '2026-11', frist: '2026-12-05' }, '/n?monat=2026-11');
    expect(await screen.findByRole('heading', { name: 'Noch nichts verschickt' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Nachweis November 2026');
    expect(screen.getByText(/Frist war am 5\. Dezember/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Dezember' })).toHaveAttribute('href', '/n?monat=2026-12');
    expect(aufrufe[0]?.pfad).toBe('/nachweis?monat=2026-11');
  });
  it('führt ausgeschaltet zu den Einstellungen', async () => {
    start([], { aktiv: false });
    expect(await screen.findByRole('link', { name: 'Einstellungen öffnen' })).toHaveAttribute('href', '/einstellungen');
    expect(screen.queryByRole('link', { name: 'Januar' })).not.toBeInTheDocument();
  });

  it('lässt leere Felder weg, die niemand verlangt', () => {
    expect(felder(eintrag(1)).map((f) => f.schluessel)).toEqual(['datum', 'form', 'firma', 'strasse', 'plz_ort', 'email', 'titel', 'zuweisung_rav', 'pensum', 'ergebnis']);
  });
});
