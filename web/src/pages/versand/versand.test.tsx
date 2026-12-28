import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { VersandDetail } from '../../api';
import { apiErsatz, detail, json, zeige, type Aufruf } from '../stellen/testdaten';
import VersandSeite from './index';
import { bereit, versand } from './testdaten';

const JETZT = new Date('2026-12-22T12:00:00Z');

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

type Vor = (a: Aufruf, s: { v: VersandDetail }) => Response | Promise<Response> | undefined;

/** Falscher Server nach dem Vertrag; `vor` antwortet zuerst. */
function start(v: VersandDetail, vor?: Vor, job = detail({ status: 'dossier_bereit' })) {
  const s = { v };
  const aufrufe = apiErsatz((a) => {
    const eigene = vor?.(a, s);
    if (eigene) return eigene;
    if (a.pfad === '/jobs/1') return json(200, job);
    if (a.pfad === '/jobs/1/beilagen') return json(200, { namen: ['Diplom.pdf'], herkunft: 'eigene' });
    if (a.pfad === '/jobs/1/versand' && a.methode === 'PUT') {
      s.v = bereit({ ...(a.body as object), modus: s.v.modus, eingerichtet: s.v.eingerichtet, weg: s.v.weg, pruefsumme: 'summe-neu' });
      return json(200, s.v);
    }
    if (a.pfad === '/jobs/1/versand') return json(200, s.v);
    if (a.pfad === '/versand/freigabe') {
      const b = a.body as { datum: string | null };
      s.v = b.datum ? { ...s.v, stand: 'geplant', zeitpunkt: '2026-12-30T07:00:00Z' } : { ...s.v, stand: 'laeuft' };
      return json(200, { ergebnisse: [{ job_id: 1, ok: true, fehler: '' }] });
    }
    if (a.pfad === '/jobs/1/versand/abbrechen') {
      s.v = { ...s.v, stand: 'bereit', zeitpunkt: null };
      return json(200, s.v);
    }
    if (a.pfad === '/jobs/1/versand/klaeren') {
      s.v = (a.body as { verschickt: boolean }).verschickt ? { ...s.v, stand: 'verschickt', verschickt_am: '2026-12-22T11:00:00Z' } : { ...s.v, stand: 'bereit' };
      return json(200, s.v);
    }
    return undefined;
  });
  zeige({ '/bewerbungen/:id/versand': <VersandSeite uhr={() => JETZT} />, '/bewerbungen': <p>Liste</p> }, '/bewerbungen/1/versand');
  return { aufrufe, s };
}

const schreibend = (a: Aufruf[]) => a.filter((x) => x.methode !== 'GET').map((x) => [x.methode, x.pfad, x.body]);
const knopf = (name: string | RegExp) => screen.findByRole('button', { name });

describe('Prüfen und freigeben', () => {
  it('führt zum Anschreiben, wenn es noch nicht freigegeben ist', async () => {
    start(versand(), (a) => (a.methode === 'PUT' ? json(409, { fehler: 'Gib das Anschreiben zuerst frei.' }) : undefined));
    await userEvent.click(await knopf('Als geprüft speichern'));
    expect(await screen.findByRole('link', { name: 'Anschreiben prüfen und freigeben' })).toHaveAttribute('href', '/freigabe/1');
  });

  it('führt vom Entwurf über «Als geprüft speichern» und die Rückfrage zum Versand', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(versand());
    expect(await screen.findByLabelText('Empfänger')).toHaveValue('jobs@tannrain.example');
    expect(screen.getByRole('link', { name: /tannrain\.example/ })).toHaveAttribute('href', 'https://tannrain.example/jobs/1');
    expect(screen.queryByRole('button', { name: 'Jetzt verschicken' })).not.toBeInTheDocument();
    expect(await screen.findByText('Diplom.pdf')).toBeInTheDocument();

    await nutzer.click(await knopf('Als geprüft speichern'));
    expect(await screen.findByRole('link', { name: /Bewerbung_Tannrain\.pdf/ })).toHaveAttribute('href', '/api/v1/jobs/1/versand/datei');
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Freigeben' })).toHaveFocus());
    expect(screen.queryByRole('button', { name: 'Als geprüft speichern' })).not.toBeInTheDocument();

    await nutzer.click(await knopf('Jetzt verschicken'));
    const dialog = screen.getByRole('dialog', { name: 'Bewerbung jetzt verschicken?' });
    expect(dialog).toHaveTextContent('Tannrain Software GmbH, jobs@tannrain.example');
    expect(schreibend(aufrufe)).toHaveLength(1); // die Rückfrage löst noch nichts aus
    await nutzer.click(within(dialog).getByRole('button', { name: 'Bewerbung verschicken' }));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Wird verschickt' })).toHaveFocus());
    expect(schreibend(aufrufe)).toEqual([
      ['PUT', '/jobs/1/versand', { empfaenger: 'jobs@tannrain.example', betreff: 'Bewerbung als Junior Softwareentwickler', text: 'Guten Tag\n\nAnbei meine Bewerbung.' }],
      ['POST', '/versand/freigabe', { eintraege: [{ job_id: 1, pruefsumme: 'summe-neu' }], datum: null, zeit: null }],
    ]);
  });

  it('ein Doppelklick löst weder Prüfen noch Freigabe doppelt aus', async () => {
    const { aufrufe } = start(versand());
    const pruefen = await knopf('Als geprüft speichern');
    fireEvent.click(pruefen);
    fireEvent.click(pruefen);
    fireEvent.click(await knopf('Jetzt verschicken'));
    const ja = await knopf('Bewerbung verschicken');
    act(() => {
      ja.click(); // beide Klicks vor dem nächsten Zeichnen
      ja.click();
    });
    await screen.findByRole('heading', { name: 'Wird verschickt' });
    expect(schreibend(aufrufe)).toHaveLength(2);
  });

  it('nach einer Änderung ist die Freigabe weg, bis neu geprüft oder verworfen ist', async () => {
    const nutzer = userEvent.setup();
    start(bereit());
    await knopf('Jetzt verschicken');
    await nutzer.type(screen.getByLabelText('Betreff'), ' EFZ');
    expect(screen.queryByRole('button', { name: 'Jetzt verschicken' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Bewerbung_Tannrain/ })).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Geändert, nochmals prüfen' })).toBeInTheDocument();
    await nutzer.click(await knopf('Änderungen verwerfen'));
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
  });

  it('verlangt für eine Adresse, die nicht aus dem Inserat ist, eine Bestätigung', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(versand({ empfaenger: 'info@tannrain.example', weg: { art: 'mail', adresse: 'info@tannrain.example', fundstelle: 'https://tannrain.example/kontakt', aus_inserat: false } }));
    expect(await screen.findByText('Diese Adresse stammt nicht aus dem Original-Inserat')).toBeInTheDocument();
    await nutzer.click(await knopf('Als geprüft speichern'));
    expect(screen.getByText('Bestätige die Adresse oder trag eine andere ein.')).toBeInTheDocument();
    const haken = screen.getByRole('checkbox', { name: /Ich habe die Adresse geprüft/ });
    expect(haken).toHaveFocus();
    expect(schreibend(aufrufe)).toEqual([]);
    await nutzer.click(haken);
    await nutzer.click(await knopf('Als geprüft speichern'));
    await knopf('Jetzt verschicken');
    expect(schreibend(aufrufe)).toHaveLength(1);
  });

  it('gibt ohne bestätigten Empfänger nichts frei', async () => {
    start(bereit({ weg_bestaetigt: false }));
    await knopf('Als geprüft speichern');
    expect(screen.queryByRole('button', { name: 'Jetzt verschicken' })).not.toBeInTheDocument();
  });

  it('nennt fehlende Angaben beim Feld und schickt nichts', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(versand({ stand: 'frage_offen', grund: 'Im Inserat steht keine Adresse.', empfaenger: '', weg: { art: '', adresse: '', fundstelle: '', aus_inserat: false } }));
    expect(await screen.findByText('Frage offen')).toBeInTheDocument();
    expect(screen.getByText('Im Inserat steht keine Adresse.')).toBeInTheDocument();
    await nutzer.click(await knopf('Als geprüft speichern'));
    expect(screen.getByLabelText('Empfänger')).toHaveFocus();
    expect(screen.getByLabelText('Empfänger')).toHaveAccessibleDescription(/Trag die Mail-Adresse der Firma ein/);
    expect(schreibend(aufrufe)).toEqual([]);
  });

  it('zeigt den Grund, wenn das Prüfen scheitert, und behält die Eingaben', async () => {
    const nutzer = userEvent.setup();
    start(versand(), (a) => (a.methode === 'PUT' ? json(422, { fehler: 'Eine Beilage fehlt in der Ablage.' }) : undefined));
    await nutzer.type(await screen.findByLabelText('Betreff'), ' EFZ');
    await nutzer.click(await knopf('Als geprüft speichern'));
    expect(await screen.findByRole('alert')).toHaveTextContent('Eine Beilage fehlt in der Ablage.');
    expect(screen.getByLabelText('Betreff')).toHaveValue('Bewerbung als Junior Softwareentwickler EFZ');
  });

  it('erzeugt ein fehlendes Dossier auf der Seite', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(versand({ dossier_version: 0 }), (a, s) => {
      if (a.pfad !== '/jobs/1/dossier') return undefined;
      s.v = versand({ dossier_version: 1 });
      return json(200, {});
    });
    await nutzer.click(await knopf('Word und PDF erzeugen'));
    expect(await knopf('Als geprüft speichern')).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([['POST', '/jobs/1/dossier', {}]]);
  });

  it('bietet nichts an, wenn die Stelle schon als beworben gilt', async () => {
    start(versand(), undefined, detail({ status: 'beworben' }));
    expect(await screen.findByText(/Diese Stelle steht auf «Beworben»/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /prüf|verschick/i })).not.toBeInTheDocument();
  });
});

describe('Freigabe: Fehler', () => {
  async function verschicken() {
    const nutzer = userEvent.setup();
    await nutzer.click(await knopf('Jetzt verschicken'));
    await nutzer.click(await knopf('Bewerbung verschicken'));
    return nutzer;
  }

  it('zeigt die Ablehnung und den neuen Stand', async () => {
    start(bereit(), (a, s) => {
      if (a.pfad !== '/versand/freigabe') return undefined;
      s.v = versand({ grund: 'Eine Beilage hat sich geändert.' });
      return json(200, { ergebnisse: [{ job_id: 1, ok: false, fehler: 'Die Bewerbung hat sich geändert. Prüf sie nochmals.' }] });
    });
    await verschicken();
    expect(await screen.findByRole('alert')).toHaveTextContent('Die Bewerbung hat sich geändert.');
    expect(screen.getByText('Eine Beilage hat sich geändert.')).toBeInTheDocument();
    expect(await knopf('Als geprüft speichern')).toBeInTheDocument();
  });

  it('bietet ohne Antwort kein zweites Verschicken an, bis der Stand neu geladen ist', async () => {
    let weg = false;
    start(bereit(), (a, s) => {
      if (a.pfad === '/versand/freigabe') {
        weg = true;
        s.v = { ...s.v, stand: 'laeuft' };
      }
      if (weg) throw new TypeError('offline');
      return undefined;
    });
    const nutzer = await verschicken();
    expect(await screen.findByRole('alert')).toHaveTextContent('Es ist nicht klar, ob der Auftrag angekommen ist.');
    expect(screen.queryByRole('button', { name: /verschicken|geprüft/i })).not.toBeInTheDocument();
    weg = false;
    await nutzer.click(await knopf('Stand neu laden'));
    expect(await screen.findByRole('heading', { name: 'Wird verschickt' })).toBeInTheDocument();
  });
});

describe('Planen', () => {
  it('prüft Datum und Uhrzeit und plant in Schweizer Zeit', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(bereit());
    await nutzer.click(await screen.findByRole('radio', { name: 'Später' }));
    await nutzer.click(await knopf('Versand planen'));
    expect(screen.getByText('Trag ein Datum ein.')).toBeInTheDocument();
    await nutzer.type(screen.getByLabelText('Datum'), '30.12.2026');
    await nutzer.type(screen.getByLabelText('Uhrzeit'), '0800');
    await nutzer.click(await knopf('Versand planen'));
    expect(await screen.findByText('Geplant: 30.12.2026, 08:00')).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([['POST', '/versand/freigabe', { eintraege: [{ job_id: 1, pruefsumme: 'summe-1' }], datum: '2026-12-30', zeit: '08:00' }]]);
  });

  const geplant = () => bereit({ stand: 'geplant', zeitpunkt: '2026-12-30T07:00:00Z' });

  it('bricht die Planung ab', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(geplant());
    await nutzer.click(await knopf('Planung abbrechen'));
    expect(await screen.findByText('Die Planung ist abgebrochen. Es wird nichts verschickt.')).toBeInTheDocument();
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([['POST', '/jobs/1/versand/abbrechen', {}]]);
  });

  it('ändert den Zeitpunkt mit derselben Prüfsumme', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(geplant());
    await nutzer.click(await knopf('Zeitpunkt ändern'));
    expect(screen.getByLabelText('Datum')).toHaveValue('30.12.2026');
    const uhrzeit = screen.getByLabelText('Uhrzeit');
    await nutzer.clear(uhrzeit);
    await nutzer.type(uhrzeit, '0930');
    await nutzer.click(await knopf('Neuen Zeitpunkt speichern'));
    await knopf('Zeitpunkt ändern');
    expect(schreibend(aufrufe)).toEqual([
      ['POST', '/versand/freigabe', { eintraege: [{ job_id: 1, pruefsumme: 'summe-1' }], datum: '2026-12-30', zeit: '09:30' }],
    ]);
  });

  it('zeigt beim Umplanen, was der Server ablehnt', async () => {
    const nutzer = userEvent.setup();
    start(geplant(), (a) => (a.pfad === '/versand/freigabe' ? json(200, { ergebnisse: [{ job_id: 1, ok: false, fehler: 'Die Bewerbung hat sich geändert.' }] }) : undefined));
    await nutzer.click(await knopf('Zeitpunkt ändern'));
    await nutzer.click(await knopf('Neuen Zeitpunkt speichern'));
    expect(await screen.findByRole('alert')).toHaveTextContent('Die Bewerbung hat sich geändert.');
  });
});

describe('Modus', () => {
  it('aus: Prüfen geht, Freigeben nicht, mit dem Weg zum Einschalten', async () => {
    const nutzer = userEvent.setup();
    start(versand({ modus: 'aus' }));
    expect(await screen.findByText(/STELLWERK_VERSAND/)).toBeInTheDocument();
    await nutzer.click(await knopf('Als geprüft speichern'));
    expect(await screen.findByRole('link', { name: /Bewerbung_Tannrain/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /verschicken|planen/ })).not.toBeInTheDocument();
  });

  it('ohne Zugangsdaten gibt es keine Freigabe', async () => {
    start(bereit({ eingerichtet: false }));
    expect(await screen.findByText(/Zugangsdaten für den Mail-Server fehlen/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /verschicken|planen/ })).not.toBeInTheDocument();
  });

  it('test: sagt überall, dass nichts an die Firma geht', async () => {
    const nutzer = userEvent.setup();
    start(bereit({ modus: 'test', test_am: '2026-12-21T09:00:00Z' }));
    expect(await screen.findByText(/nur an deine eigene Adresse\. Die Firma bekommt nichts/)).toBeInTheDocument();
    expect(screen.getByText('Letzte Testmail an deine eigene Adresse: 21.12.2026, 10:00.')).toBeInTheDocument();
    await nutzer.click(await knopf('Testmail jetzt verschicken'));
    expect(screen.getByRole('dialog', { name: 'Testmail jetzt verschicken?' })).toHaveTextContent('bekommt nichts');
  });
});

describe('Stände', () => {
  it('unklar: der Nutzer entscheidet, mit dem Hinweis auf «Gesendet»', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(bereit({ stand: 'unklar', grund: 'Die Verbindung brach beim Senden ab.' }));
    expect(await screen.findByText(/Ordner «Gesendet»/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Jetzt verschicken/ })).not.toBeInTheDocument();
    await nutzer.click(await knopf('Ist verschickt'));
    expect(await screen.findByText('Verschickt: 22.12.2026, 12:00')).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([['POST', '/jobs/1/versand/klaeren', { verschickt: true }]]);
  });

  it('von Hand: Grund, Inserat und Dateien', async () => {
    start(bereit({ stand: 'von_hand', grund: 'Die Firma nimmt nur ihr Formular.' }));
    expect(await screen.findByText('Die Firma nimmt nur ihr Formular.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Inserat öffnen/ })).toHaveAttribute('rel', 'noopener noreferrer');
    expect(screen.getByRole('link', { name: /Bewerbung als PDF öffnen/ })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zu Stelle und Dateien' })).toHaveAttribute('href', '/stellen/1');
  });

  it('macht aus fremden Adressen nur http(s)-Links', async () => {
    start(versand({ stand: 'von_hand', link: 'javascript:alert(1)', weg: { art: 'mail', adresse: 'jobs@tannrain.example', fundstelle: 'javascript:alert(2)', aus_inserat: true } }));
    await screen.findByText('Von Hand nötig');
    expect(document.querySelector('a[href^="javascript"]')).toBeNull();
  });

  it.each([
    ['fehlgeschlagen', 'Fehlgeschlagen'],
    ['verpasst', 'Verpasst'],
  ] as const)('%s: Grund und neue Freigabe', async (stand, name) => {
    start(bereit({ stand, grund: 'Der Mail-Server hat abgelehnt.' }));
    expect(await screen.findByText(name)).toBeInTheDocument();
    expect(screen.getByText('Der Mail-Server hat abgelehnt.')).toBeInTheDocument();
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
  });

  it('verschickt: Zeit und Beleg, nichts mehr zu ändern', async () => {
    start(bereit({ stand: 'verschickt', verschickt_am: '2026-12-22T11:00:00Z' }));
    expect(await screen.findByText('Verschickt: 22.12.2026, 12:00')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Bewerbung_Tannrain/ })).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('läuft: lädt alle paar Sekunden nach und sagt es, wenn der Server schweigt', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let weg = false;
    const { s } = start(bereit({ stand: 'laeuft' }), () => {
      if (weg) throw new TypeError('offline');
      return undefined;
    });
    await screen.findByRole('heading', { name: 'Wird verschickt' });
    weg = true;
    await act(() => vi.advanceTimersByTimeAsync(3100));
    expect(screen.getByText(/Dieser Stand kann veraltet sein/)).toBeInTheDocument();
    weg = false;
    s.v = bereit({ stand: 'verschickt', verschickt_am: '2026-12-22T11:00:00Z' });
    await act(() => vi.advanceTimersByTimeAsync(3100));
    expect(screen.getByText('Verschickt: 22.12.2026, 12:00')).toBeInTheDocument();
    expect(screen.queryByText(/veraltet/)).not.toBeInTheDocument();
  });
});

describe('Laden', () => {
  it('zeigt Platzhalter', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => undefined)));
    zeige({ '/bewerbungen/:id/versand': <VersandSeite /> }, '/bewerbungen/1/versand');
    expect(screen.getByText('Wird geladen')).toBeInTheDocument();
  });

  it('meldet einen Fehler und lädt auf Wunsch neu', async () => {
    const nutzer = userEvent.setup();
    let weg = true;
    start(versand(), () => {
      if (weg) throw new TypeError('offline');
      return undefined;
    });
    expect(await screen.findByRole('alert')).toHaveTextContent('Versand nicht geladen');
    weg = false;
    await nutzer.click(await knopf('Nochmals versuchen'));
    expect(await screen.findByLabelText('Empfänger')).toBeInTheDocument();
  });

  it('404: führt zurück zu den Bewerbungen', async () => {
    start(versand(), () => json(404, { fehler: 'Nicht gefunden' }));
    expect(await screen.findByRole('heading', { name: 'Hier gibt es nichts zu verschicken' })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('link', { name: 'Zu den Bewerbungen' })).toHaveAttribute('href', '/bewerbungen'));
  });
});
