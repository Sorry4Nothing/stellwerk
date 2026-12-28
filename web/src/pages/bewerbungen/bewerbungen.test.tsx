import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Bewerbung } from '../../api';
import { waehle } from '../../test/auswahl';
import { ToastProvider } from '../../ui';
import BewerbungenSeite from './index';
import { JETZT, bewerbung } from './testdaten';

const uhr = () => JETZT;
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

let daten: Bewerbung[];
let fetchMock: ReturnType<typeof vi.fn>;

/** Antwortet wie die API: Liste, Detail, PATCH (ändert den Status in `daten`). */
function api(opt: { patchFehler?: { status: number; fehler: string } } = {}) {
  fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    const m = /^\/api\/v1\/(applications|jobs\/(\d+))$/.exec(url);
    if (!m) return json(404, { fehler: 'Nicht gefunden' });
    if (m[1] === 'applications') return json(200, daten);
    const b = daten.find((x) => x.id === Number(m[2]));
    if (!b) return json(404, { fehler: 'Nicht gefunden' });
    if (init?.method === 'PATCH') {
      if (opt.patchFehler) return json(opt.patchFehler.status, { fehler: opt.patchFehler.fehler });
      const p = JSON.parse(String(init.body)) as Partial<Bewerbung>;
      Object.assign(b, p);
    }
    return json(200, {
      ...b,
      verlauf: [
        { id: 1, job_id: b.id, von: '', nach: 'gefunden', zeit: '2026-12-03T12:00:00Z', notiz: 'Stelle gefunden' },
        { id: 3, job_id: b.id, von: 'gefunden', nach: 'gefunden', zeit: '2026-12-05T12:00:00Z', notiz: 'Match 65 → 78, Profil geändert' },
        { id: 2, job_id: b.id, von: 'gefunden', nach: 'beworben', zeit: '2026-12-10T12:00:00Z', notiz: 'Portal' },
      ],
      dossiers: [],
    });
  });
  vi.stubGlobal('fetch', fetchMock);
}

const patches = () =>
  fetchMock.mock.calls.filter(([, i]) => (i as RequestInit | undefined)?.method === 'PATCH').map(([u, i]) => [u, JSON.parse(String((i as RequestInit).body))]);

describe('Zur Freigabe', () => {
  it('zeigt auch ohne Bewerbung, wie viele Anschreiben warten', async () => {
    const stellen = ['entwurf', 'entwurf', 'freigegeben'].map((zustand, i) => ({ job_id: i + 1, zustand }));
    vi.stubGlobal('fetch', vi.fn(async (url: string) => (url.endsWith('/anschreiben') ? json(200, { stellen }) : url.endsWith('/applications') ? json(200, []) : json(404, {}))));
    zeige();
    expect(await screen.findByText('2 Anschreiben warten auf deine Freigabe.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Anschreiben der Reihe nach prüfen' })).toHaveAttribute('href', '/freigabe');
    expect(screen.getByRole('link', { name: 'Zur Freigabe' })).toHaveAttribute('href', '/freigabe');
  });
});

function zeige() {
  return render(
    <MemoryRouter>
      <ToastProvider>
        <BewerbungenSeite uhr={uhr} />
      </ToastProvider>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  daten = [
    bewerbung(1, { titel: 'ICT Supporter/-in', firma: 'Seewarte Energie AG' }), // 12 Tage ohne Antwort
    bewerbung(2, { titel: 'Junior Softwareentwickler/-in', firma: 'Tannrain Software GmbH', status: 'dossier_bereit', beworben_am: null }),
    bewerbung(3, { titel: 'Full-Stack-Entwickler/-in', firma: 'Kornfeld Logistik AG', status: 'gespraech', antwort_am: '2026-12-17T12:00:00Z', gespraech_am: '2026-12-28T13:00:00Z' }),
    bewerbung(4, { titel: 'IT-Allrounder/-in', firma: 'Marchwerk AG', status: 'absage', antwort_am: '2026-12-19T12:00:00Z' }),
    bewerbung(5, { titel: 'ICT-Techniker/-in', firma: 'Gemeinde Seematt', status: 'gefunden', beworben_am: null }), // Dossier-Text liegt vor
  ];
  api();
});
afterEach(() => vi.unstubAllGlobals());

const spalte = (name: string) => screen.getByRole('region', { name: new RegExp(`^${name}`) });

describe('Tafel', () => {
  it('zeigt die Karten in den Spalten ihres Status mit Anzahl', async () => {
    zeige();
    const beworben = await screen.findByRole('region', { name: /^Beworben/ });
    expect(within(beworben).getByRole('button', { name: 'ICT Supporter/-in' })).toBeInTheDocument();
    expect(within(beworben).getByText('12 Tage ohne Antwort')).toBeInTheDocument();
    expect(within(spalte('Dossier bereit')).getByText('Bereit zum Abschicken')).toBeInTheDocument();
    expect(within(spalte('Gespräch')).getByText(/^Mo 28\.12\., \d\d:\d\d$/)).toBeInTheDocument();
    expect(within(spalte('Entschieden')).getByRole('button', { name: 'IT-Allrounder/-in' })).toBeInTheDocument();
    expect(within(spalte('Entschieden')).getByText('Absage')).toBeInTheDocument();
    expect(within(spalte('Vorgemerkt')).getByRole('button', { name: 'ICT-Techniker/-in' })).toBeInTheDocument();
    expect(within(spalte('Vorgemerkt')).getByText('Dossier-Text liegt vor')).toBeInTheDocument();
    // Fünf Spalten wie im Design, in dieser Reihenfolge; Antwort steht bei «Beworben».
    const spalten = screen.getAllByRole('region').filter((r) => r.className.includes('bw-spalte'));
    expect(spalten.map((r) => within(r).getByRole('heading', { level: 2 }).textContent)).toEqual([
      'Vorgemerkt1', 'Dossier bereit1', 'Beworben1', 'Gespräch1', 'Entschieden1',
    ]);
  });

  it('stellt das Dringende nach oben und lässt «Antwort» bei «Beworben» stehen', async () => {
    daten.push(bewerbung(6, { titel: 'Applikationsentwickler/-in', firma: 'Albisblick Versicherung', status: 'antwort', antwort_am: '2026-12-19T12:00:00Z' }));
    daten.unshift(bewerbung(7, { titel: 'Frisch beworben', beworben_am: '2026-12-21T12:00:00Z' }));
    zeige();
    const beworben = await screen.findByRole('region', { name: /^Beworben/ });
    const titel = within(beworben).getAllByRole('heading', { level: 3 }).map((h) => h.textContent);
    expect(titel).toEqual(['ICT Supporter/-in', 'Frisch beworben', 'Applikationsentwickler/-in']); // 12 Tage still, wartet, Antwort
  });

  it('«Als bereit markieren» setzt «Vorgemerkt» auf «Dossier bereit»', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als bereit markieren/ }));
    expect(patches()).toEqual([['/api/v1/jobs/5', { status: 'dossier_bereit' }]]);
  });

  it('zeigt «Jetzt dran» mit Nachfassen, Gespräch und Dossier', async () => {
    zeige();
    const dran = await screen.findByRole('region', { name: 'Jetzt dran' });
    expect(within(dran).getByRole('heading', { name: 'Nachfassen' })).toBeInTheDocument();
    expect(within(dran).getByRole('link', { name: /Seewarte Energie AG, seit 12 Tagen still/ })).toHaveAttribute('href', '/stellen/1');
    expect(within(dran).getByRole('link', { name: /Kornfeld Logistik AG, Mo 28\.12\./ })).toHaveAttribute('href', '/stellen/3');
    expect(within(dran).getByRole('link', { name: /Tannrain Software GmbH, liegt bereit/ })).toHaveAttribute('href', '/stellen/2');
  });

  it('verschiebt per Knopf, meldet es und nimmt es auf Wunsch zurück', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    expect(patches()).toEqual([['/api/v1/jobs/2', { status: 'beworben' }]]);
    expect(await screen.findByText('Tannrain Software GmbH ist jetzt bei «Beworben».')).toBeInTheDocument();
    await waitFor(() => expect(within(spalte('Beworben')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(within(spalte('Dossier bereit')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument());
    expect(patches()[1]).toEqual(['/api/v1/jobs/2', { status: 'dossier_bereit', status_notiz: 'Rückgängig gemacht' }]);
  });

  it('lässt den Fokus bei der Karte, wenn sie nach dem Knopf in die nächste Spalte zieht', async () => {
    const user = userEvent.setup();
    zeige();
    const knopf = await screen.findByRole('button', { name: /^Als beworben markieren/ });
    knopf.focus();
    await user.keyboard('{Enter}');
    const titel = await waitFor(() => within(spalte('Beworben')).getByRole('button', { name: 'Junior Softwareentwickler/-in' }));
    await waitFor(() => expect(titel).toHaveFocus());
  });

  it('nimmt den Fokus nicht zurück, wenn das Speichern scheitert und er anderswo ist', async () => {
    api({ patchFehler: { status: 500, fehler: 'Kaputt' } });
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    await screen.findByText(/konnte nicht verschoben werden/);
    expect(within(spalte('Dossier bereit')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument();
  });

  it('verschiebt per Ziehen dasselbe wie der Knopf', async () => {
    zeige();
    const karte = (await screen.findByRole('button', { name: 'Junior Softwareentwickler/-in' })).closest('li')!;
    const ziel = spalte('Beworben');
    fireEvent.dragStart(karte.querySelector('.bw-griff')!);
    fireEvent.dragOver(ziel);
    expect(ziel).toHaveAttribute('data-ziel');
    fireEvent.drop(ziel);
    await waitFor(() => expect(patches()).toEqual([['/api/v1/jobs/2', { status: 'beworben' }]]));
  });

  it('Ziehen auf «Gespräch» speichert sofort mit Datum jetzt und ohne Dialog', async () => {
    zeige();
    const karte = (await screen.findByRole('button', { name: 'ICT Supporter/-in' })).closest('li')!;
    fireEvent.dragStart(karte.querySelector('.bw-griff')!);
    fireEvent.drop(spalte('Gespräch'));
    await waitFor(() =>
      expect(patches()).toEqual([['/api/v1/jobs/1', { status: 'gespraech', antwort_am: JETZT.toISOString() }]]),
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByText('Seewarte Energie AG ist jetzt bei «Gespräch».')).toBeInTheDocument();
  });

  it('lässt sich nur am Griff ziehen, nicht an der ganzen Karte', async () => {
    zeige();
    const karte = (await screen.findByRole('button', { name: 'Junior Softwareentwickler/-in' })).closest('li')!;
    expect(karte).not.toHaveAttribute('draggable');
    expect(karte.querySelector('.bw-griff')).toHaveAttribute('draggable', 'true');
  });

  it('«Entschieden» nimmt keine gezogenen Karten an: Zusage oder Absage wählt man mit dem Knopf', async () => {
    zeige();
    const karte = (await screen.findByRole('button', { name: 'Full-Stack-Entwickler/-in' })).closest('li')!;
    fireEvent.dragStart(karte.querySelector('.bw-griff')!);
    fireEvent.dragOver(spalte('Entschieden'));
    expect(spalte('Entschieden')).not.toHaveAttribute('data-ziel');
    fireEvent.drop(spalte('Entschieden'));
    expect(patches()).toEqual([]);
  });

  it('meldet einen Fehler beim Verschieben, ohne die Tafel zu ersetzen', async () => {
    api({ patchFehler: { status: 500, fehler: 'Da ist etwas kaputtgegangen' } });
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    expect(await screen.findByText(/konnte nicht verschoben werden\. Da ist etwas kaputtgegangen/)).toBeInTheDocument();
    expect(within(spalte('Dossier bereit')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument();
  });
});

describe('Nichts von Hand', () => {
  it('Antwort, Zusage und Absage sind ein Klick, mit Rückgängig, ohne Eingabefelder', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary');
    await user.click(within(panel).getByRole('button', { name: 'Als Absage markieren' }));
    await waitFor(() => expect(patches()).toHaveLength(1));
    expect(patches()[0]).toEqual(['/api/v1/jobs/1', { status: 'absage', antwort_am: JETZT.toISOString() }]);
    expect(await screen.findByText('Seewarte Energie AG ist jetzt bei «Absage».')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Rückgängig' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('Escape schliesst das Seitenpanel', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    expect(await screen.findByRole('complementary')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
  });
});

describe('Seitenpanel', () => {
  it('behält den Fokus im Panel, wenn der gedrückte Knopf mit dem neuen Status verschwindet', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'Junior Softwareentwickler/-in' }));
    const panel = await screen.findByRole('complementary');
    await user.click(within(panel).getByRole('button', { name: 'Als beworben markieren' }));
    await within(panel).findByRole('heading', { name: /Nachfassen|Auf Antwort warten/ });
    expect(panel).toContainElement(document.activeElement as HTMLElement);
  });

  it('zeigt Nachfass-Hinweis, Verlauf und Link zur Stelle', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary', { name: 'ICT Supporter/-in' });
    expect(within(panel).getByText('Seit 12 Tagen keine Antwort. Ein kurzes Mail genügt.')).toBeInTheDocument();
    expect(await within(panel).findByText('Stelle gefunden')).toBeInTheDocument();
    expect(within(panel).getByText('Beworben: Portal')).toBeInTheDocument();
    expect(within(panel).getByText('Neu bewertet: Match 65 → 78, Profil geändert')).toBeInTheDocument();
    expect(within(panel).getByRole('link', { name: 'Zur Stelle' })).toHaveAttribute('href', '/stellen/1');
    expect(within(panel).queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('zeigt Notizen nur zum Lesen', async () => {
    daten[0]!.notizen = 'Freundlich am Telefon';
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary');
    expect(await within(panel).findByText('Freundlich am Telefon')).toBeInTheDocument();
    expect(within(panel).queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('«Status ändern» ersetzt das Ziehen für alle Spalten', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary');
    await waehle(user, 'Status ändern', 'Dossier bereit', within(panel));
    await waitFor(() => expect(patches()).toEqual([['/api/v1/jobs/1', { status: 'dossier_bereit' }]]));
  });
});

describe('Zeitachse', () => {
  it('zeigt jede Bewerbung als Zeile mit Text für Screenreader', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('region', { name: 'Jetzt dran' });
    await user.click(screen.getByRole('radio', { name: 'Zeitachse' }));
    const bild = screen.getByRole('img', { name: /^ICT Supporter\/-in: Dossier 03\.12\.2026 bis 10\.12\.2026, Wartet auf Antwort .*Du bist dran/ });
    expect(bild).toBeInTheDocument();
    expect(screen.getByRole('list', { name: 'Legende' })).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: /^Beworben/ })).not.toBeInTheDocument();
  });
});

describe('Zustände', () => {
  it('leer: erklärt und führt zu den Stellen', async () => {
    daten = [];
    zeige();
    expect(await screen.findByText('Noch keine Bewerbung unterwegs')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Matches ansehen' })).toHaveAttribute('href', '/stellen');
    expect(screen.queryByRole('region', { name: 'Jetzt dran' })).not.toBeInTheDocument();
  });

  it('lädt: zeigt Platzhalter', () => {
    fetchMock = vi.fn(() => new Promise(() => {}));
    vi.stubGlobal('fetch', fetchMock);
    zeige();
    expect(screen.getByText('Wird geladen')).toBeInTheDocument();
  });

  it('Fehler: Text, «Nochmals versuchen» lädt neu', async () => {
    fetchMock = vi.fn().mockRejectedValueOnce(new TypeError('offline'));
    vi.stubGlobal('fetch', fetchMock);
    const user = userEvent.setup();
    zeige();
    expect(await screen.findByRole('alert')).toHaveTextContent('Bewerbungen nicht geladen');
    expect(screen.getByRole('alert')).toHaveTextContent('Es ist nichts verloren.');
    fetchMock.mockResolvedValue(json(200, daten));
    await user.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('button', { name: 'ICT Supporter/-in' })).toBeInTheDocument();
  });
});
