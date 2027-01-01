import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Bewerbung, VersandKurz, VersandUebersicht } from '../../api';
import { apiErsatz, detail, json, zeige, type Aufruf } from '../stellen/testdaten';
import { kurz, uebersicht } from '../versand/testdaten';
import BewerbungenSeite from './index';
import { JETZT, bewerbung } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

const mit = (id: number, firma: string, versand: Partial<VersandKurz>, ueber: Partial<Bewerbung> = {}) =>
  bewerbung(id, { firma, titel: `Stelle ${id}`, status: 'dossier_bereit', beworben_am: null, versand: kurz(versand), ...ueber });
const geprueft = (id: number, firma: string) => mit(id, firma, { stand: 'bereit', empfaenger: `jobs@f${id}.example`, pruefsumme: `summe-${id}` });

function start(daten: Bewerbung[], u: VersandUebersicht | null = uebersicht(), freigabe?: (a: Aufruf) => Response) {
  const aufrufe = apiErsatz((a) => {
    if (a.pfad === '/applications') return json(200, daten);
    if (a.pfad === '/versand') return u ? json(200, u) : json(500, { fehler: 'kaputt' });
    if (a.pfad === '/versand/freigabe') return freigabe?.(a);
    if (/^\/jobs\/\d+$/.test(a.pfad)) return json(200, detail());
    return undefined;
  });
  zeige({ '/bewerbungen': <BewerbungenSeite uhr={() => JETZT} /> }, '/bewerbungen');
  return aufrufe;
}

describe('Stand auf «Bewerbungen»', () => {
  it('nennt bei «Jetzt dran», was wartet, das Dringende zuerst, und lässt Ruhiges weg', async () => {
    start([
      geprueft(1, 'Tannrain GmbH'),
      mit(2, 'Kornfeld AG', { stand: 'unklar' }),
      mit(3, 'Marchwerk AG', { stand: 'geplant', zeitpunkt: '2026-12-30T07:00:00Z' }),
      mit(4, 'Rietwerk AG', { stand: 'von_hand' }),
      mit(5, 'Lindenhof AG', { stand: 'entwurf' }),
    ]);
    const dran = within(await screen.findByRole('region', { name: 'Jetzt dran' }));
    expect(dran.getAllByRole('link').map((l) => l.getAttribute('aria-label'))).toEqual([
      'Kornfeld AG, Unklar. Zum Versand',
      'Rietwerk AG, Von Hand nötig. Zum Versand',
      'Tannrain GmbH, Bereit zur Freigabe. Zum Versand',
      'Lindenhof AG, noch nicht geprüft. Zum Versand',
    ]);
    expect(dran.getAllByRole('link')[0]).toHaveAttribute('href', '/bewerbungen/2/versand');
    const liste = within(screen.getByRole('region', { name: /^Alle Stellen/ }));
    expect(liste.getByText('Geplant: 30.12.2026, 08:00')).toBeInTheDocument();
    expect(liste.queryByText('Bereit zum Abschicken')).not.toBeInTheDocument();
  });

  it('zeigt im Panel Stand, Grund und den Weg zum Versand', async () => {
    const nutzer = userEvent.setup();
    start([mit(1, 'Tannrain GmbH', { stand: 'fehlgeschlagen', grund: 'Der Mail-Server hat abgelehnt.' })]);
    await nutzer.click(await screen.findByRole('button', { name: 'Stelle 1' }));
    const panel = within(await screen.findByRole('complementary'));
    expect(panel.getByRole('heading', { name: 'Fehlgeschlagen' })).toBeInTheDocument();
    expect(panel.getByText('Der Mail-Server hat abgelehnt.')).toBeInTheDocument();
    expect(panel.getByRole('link', { name: 'Versand ansehen' })).toHaveAttribute('href', '/bewerbungen/1/versand');
    expect(panel.getByRole('button', { name: 'Als beworben markieren' })).toBeInTheDocument();
  });

  it('zeigt nach dem Versand den Beleg neben «Wartet auf Antwort»', async () => {
    start([mit(1, 'Tannrain GmbH', { stand: 'verschickt', verschickt_am: '2026-12-21T11:00:00Z' }, { status: 'beworben', beworben_am: '2026-12-21T11:00:00Z' })]);
    expect(within(await screen.findByRole('region', { name: /^Alle Stellen/ })).getByText('Wartet auf Antwort')).toBeInTheDocument();
    expect(screen.getByText('Verschickt: 21.12.2026, 12:00')).toBeInTheDocument();
  });
});

describe('Monatsstand', () => {
  it('zeigt die Zahl mit Ziel', async () => {
    start([geprueft(1, 'A')]);
    expect(await screen.findByText('7 von 10 verschickt')).toBeInTheDocument();
  });
  it('nennt mit eingeschaltetem Nachweis Job-Room und Frist, auch für den Vormonat', async () => {
    start([geprueft(1, 'A')], uebersicht({ nachweis: { monat: '2026-12', verschickt: 7, uebertragen: 5, frist: '2027-01-05' }, vormonat: { monat: '2026-11', verschickt: 8, uebertragen: 6, frist: '2026-12-05' } }));
    expect((await screen.findByText('7 von 10 verschickt')).parentElement).toHaveTextContent('Dezember: 7 von 10 verschickt, 5 im Job-Room, Frist 5. Januar');
    expect(screen.getByText('2 noch nicht im Job-Room').parentElement).toHaveTextContent('November: 2 noch nicht im Job-Room, Frist 5. Dezember');
    expect(screen.getByRole('link', { name: 'November nachweisen' })).toHaveAttribute('href', '/bewerbungen/nachweis?monat=2026-11');
  });
  it('bietet das Nachtragen nur bei offenen Bewerbungen und eingeschaltetem Nachweis an', async () => {
    const nutzer = userEvent.setup();
    start([geprueft(1, 'A'), mit(2, 'B', { stand: 'geplant', zeitpunkt: '2026-12-30T07:00:00Z' })], uebersicht({ nachweis: { monat: '2026-12', verschickt: 7, uebertragen: 5, frist: '2027-01-05' } }));
    await nutzer.click(await screen.findByRole('button', { name: 'Stelle 2' }));
    expect(screen.queryByRole('button', { name: 'Selbst verschickt eintragen' })).not.toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Stelle 1' }));
    await nutzer.click(await screen.findByRole('button', { name: 'Selbst verschickt eintragen' }));
    expect(screen.getByRole('dialog', { name: 'Selbst verschickte Bewerbung' })).toBeInTheDocument();
  });
  it('führt ohne Ziel zur Einstellung', async () => {
    start([], uebersicht({ ziel: 0 }));
    expect(await screen.findByText('7 verschickt')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Monatsziel setzen' })).toHaveAttribute('href', '/einstellungen');
  });
  it('ein Fehler lässt die Bewerbungen stehen', async () => {
    start([geprueft(1, 'A')], null);
    expect(await screen.findByRole('button', { name: 'Monatsstand neu laden' })).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Stelle 1' })).toBeInTheDocument();
  });
});

describe('Zusammen freigeben', () => {
  const zwei = () => [geprueft(1, 'Tannrain GmbH'), geprueft(2, 'Kornfeld AG'), mit(3, 'Marchwerk AG', { stand: 'entwurf' })];

  it('listet Firma und Empfänger, sendet nur die Auswahl und zeigt Teilergebnisse', async () => {
    const nutzer = userEvent.setup();
    const aufrufe = start(zwei(), uebersicht(), () =>
      json(200, { ergebnisse: [{ job_id: 1, ok: true, fehler: '' }, { job_id: 2, ok: false, fehler: 'Eine Beilage hat sich geändert.' }] }),
    );
    await nutzer.click(await screen.findByRole('button', { name: 'Zusammen freigeben' }));
    const dialog = within(screen.getByRole('dialog'));
    expect(dialog.getByRole('checkbox', { name: /Tannrain GmbH.*jobs@f1\.example/ })).not.toBeChecked();
    expect(dialog.queryByText('Marchwerk AG')).not.toBeInTheDocument();
    await nutzer.click(dialog.getByRole('button', { name: '0 Bewerbungen jetzt verschicken' }));
    expect(dialog.getByRole('alert')).toHaveTextContent('Wähl mindestens eine Bewerbung aus.');
    await nutzer.click(dialog.getByRole('checkbox', { name: 'Alle auswählen' }));
    await nutzer.dblClick(dialog.getByRole('button', { name: '2 Bewerbungen jetzt verschicken' }));
    await waitFor(() => expect(screen.getByText('1 von 2 freigegeben.')).toHaveFocus());
    expect(screen.getByText('Nicht freigegeben: Eine Beilage hat sich geändert.')).toBeInTheDocument();
    const post = aufrufe.filter((a) => a.methode === 'POST');
    expect(post.map((a) => a.body)).toEqual([
      { eintraege: [{ job_id: 1, pruefsumme: 'summe-1' }, { job_id: 2, pruefsumme: 'summe-2' }], datum: null, zeit: null },
    ]);
    await waitFor(() => expect(aufrufe.filter((a) => a.pfad === '/applications')).toHaveLength(2)); // neu geladen
  });

  it('bietet nach einer unklaren Antwort keine zweite Freigabe an', async () => {
    const nutzer = userEvent.setup();
    start(zwei(), uebersicht(), () => {
      throw new TypeError('offline');
    });
    await nutzer.click(await screen.findByRole('button', { name: 'Zusammen freigeben' }));
    await nutzer.click(screen.getByRole('checkbox', { name: /Tannrain/ }));
    await nutzer.click(screen.getByRole('button', { name: '1 Bewerbung jetzt verschicken' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Ergebnis der Freigabe' }));
    expect(dialog.getByText(/Es ist nicht sicher, welche/)).toBeInTheDocument();
    expect(dialog.getAllByRole('button')).toHaveLength(1);
  });

  it('eine Bewerbung ohne Empfänger lässt sich nicht wählen', async () => {
    const nutzer = userEvent.setup();
    start([...zwei(), mit(4, 'Rietwerk AG', { stand: 'bereit' })]);
    await nutzer.click(await screen.findByRole('button', { name: 'Zusammen freigeben' }));
    expect(screen.getByRole('checkbox', { name: /Rietwerk AG.*Kein bestätigter Empfänger/ })).toBeDisabled();
  });

  it('aus: kein Knopf, dafür der Weg zum Einschalten', async () => {
    start(zwei(), uebersicht({ modus: 'aus' }));
    expect(await screen.findByText(/STELLWERK_VERSAND/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Zusammen freigeben' })).not.toBeInTheDocument();
  });

  it('test: Seite und Dialog sagen, dass nichts an die Firma geht', async () => {
    const nutzer = userEvent.setup();
    start(zwei(), uebersicht({ modus: 'test' }));
    await nutzer.click(await screen.findByRole('button', { name: 'Zusammen freigeben' }));
    expect(screen.getAllByText(/Keine Firma bekommt eine Bewerbung/)).toHaveLength(2);
    expect(within(screen.getByRole('dialog')).getByRole('button', { name: '0 Testmails jetzt verschicken' })).toBeInTheDocument();
  });

  it('Formular: zeigt den Host mit der vollen Adresse als Titel und spricht im Test von Tests', async () => {
    const nutzer = userEvent.setup();
    const adresse = 'https://karriere.kornfeld.example/stelle/2?quelle=web';
    start([geprueft(1, 'Tannrain GmbH'), mit(2, 'Kornfeld AG', { stand: 'bereit', empfaenger: adresse, pruefsumme: 'summe-2' })], uebersicht({ modus: 'test' }));
    await nutzer.click(await screen.findByRole('button', { name: 'Zusammen freigeben' }));
    expect(screen.getByText('Online-Formular auf karriere.kornfeld.example')).toHaveAttribute('title', adresse);
    await nutzer.click(screen.getByRole('checkbox', { name: /Tannrain/ }));
    expect(screen.getByRole('button', { name: '1 Testmail jetzt verschicken' })).toBeInTheDocument();
    await nutzer.click(screen.getByRole('checkbox', { name: /Kornfeld/ }));
    expect(screen.getByRole('button', { name: '2 Tests jetzt starten' })).toBeInTheDocument();
  });
});
