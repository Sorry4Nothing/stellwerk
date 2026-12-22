import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { FirmenFortschritt, Quelle } from '../../api';
import { ToastProvider } from '../../ui';
import QuellenSeite from './index';
import { zeilenText, zeitText } from './logik';

// Feste Uhr: 22.12.2026, 12:00 Uhr (UTC).
const JETZT = new Date('2026-12-22T12:00:00Z');
const uhr = () => JETZT;
const lokal = (h: number, m: number, tage = 0) => new Date(2026, 11, 22 - tage, h, m).toISOString();

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

function quelle(id: number, ueber: Partial<Quelle> = {}): Quelle {
  return {
    id,
    name: `Quelle ${id}`,
    art: 'firma',
    adresse: `https://quelle${id}.example/jobs`,
    aktiv: true,
    zustand: 'ok',
    zustand_grund: '',
    letzter_lauf: lokal(6, 10),
    letzte_anzahl: 3,
    ...ueber,
  };
}

let daten: Quelle[];
let fetchMock: ReturnType<typeof vi.fn>;
let fortschritt: FirmenFortschritt | null;
let aufrufe: [string, string, unknown][];

const FORTSCHRITT: FirmenFortschritt = {
  firmen: { gesamt: 1380, geprueft: 412, offen: 968, mit_stellen: 57, keine: 340, nicht_gelesen: 15, stellen: 130, passend: 12 },
  quellen: [
    { art: 'adzuna', name: 'Adzuna', eingerichtet: true, letzter_lauf: lokal(6, 10), letzte_anzahl: 4 },
  ],
};

beforeEach(() => {
  fortschritt = FORTSCHRITT;
  aufrufe = [];
  daten = [
    quelle(1, { name: 'Tannrain Software GmbH', adresse: 'https://tannrain.example/jobs', letzte_anzahl: 9 }),
    quelle(2, { name: 'Seewarte Energie AG', zustand: 'angehalten', zustand_grund: 'Die Seite antwortet mit 429', letzte_anzahl: 0 }),
    quelle(3, { name: 'Kornfeld Logistik AG', zustand: 'fehler', zustand_grund: '24 von 26 Seiten gelesen' }),
    quelle(4, { name: 'Marchwerk AG', letzter_lauf: null, letzte_anzahl: 0 }),
    quelle(5, { name: 'Albisblick Versicherung', aktiv: false }),
  ];
  fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    const methode = init?.method ?? 'GET';
    const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
    aufrufe.push([methode, url, body]);
    if (url === '/api/v1/sources' && methode === 'GET') return json(200, daten);
    const m = /^\/api\/v1\/sources\/(\d+)(\/resume|\/runs\?limit=5)?$/.exec(url);
    if (m) {
      const q = daten.find((x) => x.id === Number(m[1]));
      if (!q) return json(404, { fehler: 'Nicht gefunden' });
      if (m[2] === '/resume') return json(200, Object.assign(q, { zustand: 'ok', zustand_grund: '' }));
      if (m[2]) {
        return json(200, [
          { id: 7, quelle_id: q.id, start: lokal(6, 10), ende: lokal(6, 11), gefunden: 9, neu: 2, fehler: '' },
          { id: 6, quelle_id: q.id, start: lokal(6, 10, 1), ende: null, gefunden: 0, neu: 0, fehler: 'HTTP 429' },
        ]);
      }
      if (methode === 'PATCH') return json(200, Object.assign(q, body));
    }
    if (url === '/api/v1/runs') return json(202, { status: 'gestartet' });
    if (url === '/api/v1/firmen/fortschritt') return fortschritt ? json(200, fortschritt) : json(500, { fehler: 'kaputt' });
    return json(404, { fehler: 'Nicht gefunden' });
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

const zeige = () =>
  render(
    <ToastProvider>
      <QuellenSeite uhr={uhr} />
    </ToastProvider>,
  );
const zeile = (name: string) => screen.getByRole('heading', { name }).closest('li')!;
const schreibend = () => aufrufe.filter(([m]) => m !== 'GET');

describe('Liste', () => {
  it('zeigt jede Quelle mit Zustand und Anzahl, auch angehalten, Fehler, nie gelaufen und aus', async () => {
    zeige();
    await screen.findByRole('heading', { name: 'Tannrain Software GmbH' });
    expect(within(zeile('Tannrain Software GmbH')).getByText('Heute 06:10, alles gut')).toBeInTheDocument();
    expect(within(zeile('Tannrain Software GmbH')).getByLabelText('9 Stellen beim letzten Lauf')).toBeInTheDocument();
    expect(within(zeile('Seewarte Energie AG')).getByText('Angehalten: Die Seite antwortet mit 429. Stellwerk umgeht keine Sperren, warte besser eine Weile.')).toBeInTheDocument();
    expect(within(zeile('Kornfeld Logistik AG')).getByText('Fehler beim letzten Lauf: 24 von 26 Seiten gelesen.')).toBeInTheDocument();
    expect(within(zeile('Marchwerk AG')).getByText('Noch nie gelaufen')).toBeInTheDocument();
    expect(within(zeile('Marchwerk AG')).getByLabelText('Noch keine Stellen')).toBeInTheDocument();
    expect(within(zeile('Albisblick Versicherung')).getByText('Ausgeschaltet')).toBeInTheDocument();
  });

  it('Fortsetzen steht nur bei der angehaltenen Quelle und ruft nur /resume', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('heading', { name: 'Seewarte Energie AG' });
    expect(screen.getAllByRole('button', { name: /^Fortsetzen/ })).toHaveLength(1);
    await user.click(screen.getByRole('button', { name: 'Fortsetzen: Seewarte Energie AG' }));
    await waitFor(() => expect(schreibend()).toEqual([['POST', '/api/v1/sources/2/resume', undefined]]));
    expect(await screen.findByText(/«Seewarte Energie AG» ist fortgesetzt/)).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('button', { name: /^Fortsetzen/ })).not.toBeInTheDocument());
  });

  it('Schalter schaltet aus und ein, per Tastatur', async () => {
    const user = userEvent.setup();
    zeige();
    const schalter = await screen.findByRole('switch', { name: 'Tannrain Software GmbH' });
    expect(schalter).toHaveAttribute('aria-checked', 'true');
    schalter.focus();
    await user.keyboard(' ');
    await waitFor(() => expect(schreibend()).toEqual([['PATCH', '/api/v1/sources/1', { aktiv: false }]]));
    await waitFor(() => expect(screen.getByRole('switch', { name: 'Tannrain Software GmbH' })).toHaveAttribute('aria-checked', 'false'));
  });

  it('meldet, wenn das Umschalten nicht klappt, und lässt die Liste stehen', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('heading', { name: 'Tannrain Software GmbH' });
    fetchMock.mockImplementationOnce(async () => json(500, { fehler: 'Da ist etwas kaputtgegangen' }));
    await user.click(screen.getByRole('switch', { name: 'Tannrain Software GmbH' }));
    expect(await screen.findByText(/konnte nicht ausgeschaltet werden\. Da ist etwas kaputtgegangen/)).toBeInTheDocument();
    expect(screen.getByRole('switch', { name: 'Tannrain Software GmbH' })).toHaveAttribute('aria-checked', 'true');
  });

  it('zeigt die letzten Läufe einer Quelle', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('heading', { name: 'Tannrain Software GmbH' });
    const knopf = screen.getByRole('button', { name: 'Letzte Läufe von Tannrain Software GmbH' });
    expect(knopf).toHaveAttribute('aria-expanded', 'false');
    await user.click(knopf);
    expect(knopf).toHaveAttribute('aria-expanded', 'true');
    expect(await within(zeile('Tannrain Software GmbH')).findByText('9 gefunden, 2 neu')).toBeInTheDocument();
    expect(within(zeile('Tannrain Software GmbH')).getByText(/läuft noch/)).toBeInTheDocument();
    expect(within(zeile('Tannrain Software GmbH')).getByText(/Fehler: HTTP 429/)).toBeInTheDocument();
  });

  it('«Nochmals suchen» bei Fehler startet nur diese Quelle', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'Nochmals suchen: Kornfeld Logistik AG' }));
    await waitFor(() => expect(schreibend()).toEqual([['POST', '/api/v1/runs', { quelle_id: 3 }]]));
  });
});

describe('Jetzt suchen', () => {
  it('startet alle aktiven Quellen', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'Jetzt suchen' }));
    await waitFor(() => expect(schreibend()).toEqual([['POST', '/api/v1/runs', {}]]));
    expect(await screen.findByText(/Die Suche läuft/)).toBeInTheDocument();
  });

  it('meldet «nicht eingerichtet» mit dem Text der API', async () => {
    const user = userEvent.setup();
    zeige();
    const knopf = await screen.findByRole('button', { name: 'Jetzt suchen' });
    fetchMock.mockImplementationOnce(async () => json(501, { fehler: 'Suche ist nicht eingerichtet' }));
    await user.click(knopf);
    expect(await screen.findByText('Die Suche konnte nicht starten. Suche ist nicht eingerichtet')).toBeInTheDocument();
  });

  it('ist gesperrt, wenn alle Quellen aus sind, und sagt es', async () => {
    daten = daten.map((q) => ({ ...q, aktiv: false }));
    zeige();
    expect(await screen.findByText('Alle Quellen sind ausgeschaltet')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Jetzt suchen' })).toBeDisabled();
  });
});

describe('Nichts von Hand', () => {
  it('bietet kein Formular zum Hinzufügen und keine Texteingabe an', async () => {
    zeige();
    await screen.findByRole('heading', { name: 'Tannrain Software GmbH' });
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Quelle hinzufügen' })).not.toBeInTheDocument();
  });
});

describe('Zustände', () => {
  it('leer: sagt, woher Quellen kommen, und verlangt nichts', async () => {
    daten = [];
    zeige();
    expect(await screen.findByText('Noch keine Quelle')).toBeInTheDocument();
    expect(screen.getByText(/Quellen kommen aus der Firmenliste auf dem Server/)).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Jetzt suchen' })).not.toBeInTheDocument();
  });

  it('lädt: Platzhalter statt Liste', () => {
    fetchMock.mockImplementation(() => new Promise(() => {}));
    zeige();
    expect(screen.getAllByText('Wird geladen').length).toBeGreaterThan(0);
  });

  it('Fehler: Text und «Nochmals versuchen»', async () => {
    // Nur der erste Abruf der Quellenliste scheitert; der Fortschritt lädt unabhängig davon.
    const normal = fetchMock.getMockImplementation() as (url: string, init?: RequestInit) => Promise<Response>;
    let erster = true;
    fetchMock.mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/v1/sources' && erster) {
        erster = false;
        return Promise.reject(new TypeError('offline'));
      }
      return normal(url, init);
    });
    const user = userEvent.setup();
    zeige();
    expect(await screen.findByRole('alert')).toHaveTextContent('Quellen nicht geladen');
    await user.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { name: 'Tannrain Software GmbH' })).toBeInTheDocument();
  });
});

describe('Logik', () => {
  it('Zeitangabe: heute, gestern, sonst Datum', () => {
    expect(zeitText(lokal(6, 10), JETZT)).toBe('Heute 06:10');
    expect(zeitText(lokal(6, 10, 1), JETZT)).toBe('Gestern 06:10');
    expect(zeitText(lokal(6, 10, 5), JETZT)).toBe('17.12.2026, 06:10');
  });

  it('Angehalten geht vor Ausgeschaltet', () => {
    expect(zeilenText(quelle(1, { aktiv: false, zustand: 'angehalten' }), JETZT).ton).toBe('warn');
  });
});

describe('Quellen: Firmen im Umkreis', () => {
  it('zeigt geprüft von gesamt, Stellen und passende Stellen', async () => {
    zeige();
    const block = await screen.findByRole('region', { name: 'Firmen im Umkreis' });
    expect(within(block).getByText(/von 1.380 Firmen geprüft, 968 warten noch/)).toBeInTheDocument();
    const balken = within(block).getByRole('progressbar', { name: 'Firmen geprüft' });
    expect(balken).toHaveAttribute('aria-valuenow', '412');
    expect(balken).toHaveAttribute('aria-valuemax', '1380');
    expect(within(block).getByText('Mit Stellen').nextSibling).toHaveTextContent('57');
    expect(within(block).getByText('Davon passend').nextSibling).toHaveTextContent('12');
    expect(within(block).getByText(/15 Firmen nicht gelesen/)).toBeInTheDocument();
  });

  it('zeigt Adzuna: der letzte Lauf, und «nicht eingerichtet» ohne Schlüssel', async () => {
    const { unmount } = zeige();
    const block = await screen.findByRole('region', { name: 'Firmen im Umkreis' });
    const liste = within(block).getByRole('list', { name: 'Quellen mit Schlüssel' });
    expect(within(liste).getByText(/letzter Lauf Heute 06:10, 4 Stellen/)).toBeInTheDocument();
    unmount();

    fortschritt = { ...FORTSCHRITT, quellen: [{ art: 'adzuna', name: 'Adzuna', eingerichtet: false, letzter_lauf: null, letzte_anzahl: 0 }] };
    zeige();
    const liste2 = within(await screen.findByRole('region', { name: 'Firmen im Umkreis' })).getByRole('list', { name: 'Quellen mit Schlüssel' });
    expect(within(liste2).getByText('nicht eingerichtet')).toBeInTheDocument();
  });

  it('ohne Firmen: erklärt, was fehlt, statt einer leeren Zahl', async () => {
    fortschritt = { ...FORTSCHRITT, firmen: { ...FORTSCHRITT.firmen, gesamt: 0, geprueft: 0, offen: 0, mit_stellen: 0, keine: 0, nicht_gelesen: 0, stellen: 0, passend: 0 } };
    zeige();
    const block = await screen.findByRole('region', { name: 'Firmen im Umkreis' });
    expect(within(block).getByText(/Noch keine Firmen geladen/)).toBeInTheDocument();
    expect(within(block).queryByRole('progressbar')).not.toBeInTheDocument();
  });

  it('Fehler beim Laden stört die Quellenliste nicht', async () => {
    fortschritt = null;
    zeige();
    expect(await screen.findByText(/Fortschritt der Firmensuche ist gerade nicht lesbar/)).toBeInTheDocument();
    expect(await screen.findByText('Tannrain Software GmbH')).toBeInTheDocument();
  });
});
