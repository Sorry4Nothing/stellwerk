import { render, screen, waitFor, within } from '@testing-library/react';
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

const stufe = (name: string) => screen.getByRole('button', { name: new RegExp(`^${name} \\d`) });
const liste = (name: string) => screen.getByRole('region', { name: new RegExp(`^${name} \\d`) });
const titel = (name: string) => within(liste(name)).getAllByRole('heading', { level: 3 }).map((h) => h.textContent);

describe('Ablauf', () => {
  it('zeigt jede Stufe mit Anzahl und darunter alle Stellen, das Dringende zuerst', async () => {
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    const knoepfe = within(screen.getByRole('group', { name: 'Ablauf der Bewerbungen' })).getAllByRole('button');
    expect(knoepfe.map((k) => k.textContent)).toEqual([
      'Alle Stellen 5 Stellen',
      'Beworben 3 Stellen',
      'Gespräch 1 Stelle, aus «Beworben»',
      'Läuft noch 1 Stelle, aus «Gespräch»',
      'Wartet auf Antwort 1 Stelle, aus «Beworben»',
      'Absage 1 Stelle, aus «Beworben»',
      'Dossier bereit 1 Stelle',
      'Vorgemerkt 1 Stelle',
    ]);
    expect(stufe('Alle Stellen')).toHaveAttribute('aria-pressed', 'true');
    expect(titel('Alle Stellen')).toEqual([
      'ICT Supporter/-in', 'Full-Stack-Entwickler/-in', 'Junior Softwareentwickler/-in', 'ICT-Techniker/-in', 'IT-Allrounder/-in',
    ]);
    expect(within(liste('Alle Stellen')).getByText('12 Tage ohne Antwort')).toBeInTheDocument();
    expect(within(liste('Alle Stellen')).getByText(/^Mo 28\.12\., \d\d:\d\d$/)).toBeInTheDocument();
  });

  it('ein Klick auf eine Stufe zeigt nur ihre Stellen, «Alle Stellen» wieder alle', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    await user.click(stufe('Beworben'));
    expect(stufe('Beworben')).toHaveAttribute('aria-pressed', 'true');
    expect(titel('Beworben')).toEqual(['ICT Supporter/-in', 'Full-Stack-Entwickler/-in', 'IT-Allrounder/-in']);
    await user.click(stufe('Alle Stellen'));
    expect(titel('Alle Stellen')).toHaveLength(5);
  });

  it('ein Klick auf den Strom tut dasselbe wie die Stufe', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    await user.click(document.querySelector('path.bw-stufe-absage')!);
    expect(titel('Absage')).toEqual(['IT-Allrounder/-in']);
    expect(document.querySelector('path.bw-stufe-absage')).not.toHaveAttribute('data-blass');
    expect(document.querySelector('path.bw-stufe-gespraech')).toHaveAttribute('data-blass');
  });

  it('trennt die Absage nach einem Gespräch von der direkten', async () => {
    daten.push(bewerbung(6, { titel: 'Applikationsentwickler/-in', status: 'absage', gespraech_gehabt: true }));
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    await user.click(stufe('Absage nach Gespräch'));
    expect(titel('Absage nach Gespräch')).toEqual(['Applikationsentwickler/-in']);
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

  it('wechselt den Status per Knopf, meldet es und nimmt es auf Wunsch zurück', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    expect(patches()).toEqual([['/api/v1/jobs/2', { status: 'beworben' }]]);
    expect(await screen.findByText('Tannrain Software GmbH ist jetzt bei «Beworben».')).toBeInTheDocument();
    await waitFor(() => expect(stufe('Beworben')).toHaveTextContent('Beworben 4'));

    await user.click(screen.getByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(stufe('Dossier bereit')).toHaveTextContent('Dossier bereit 1'));
    expect(patches()[1]).toEqual(['/api/v1/jobs/2', { status: 'dossier_bereit', status_notiz: 'Rückgängig gemacht' }]);
  });

  it('behält den Fokus in der Liste, auch wenn die Karte aus der gewählten Stufe verschwindet', async () => {
    daten.push(bewerbung(6, { titel: 'Applikationsentwickler/-in', status: 'dossier_bereit', beworben_am: null }));
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    await user.click(stufe('Dossier bereit'));
    screen.getByRole('button', { name: /^Als beworben markieren: Junior/ }).focus();
    await user.keyboard('{Enter}');
    await waitFor(() => expect(titel('Dossier bereit')).toEqual(['Applikationsentwickler/-in']));
    expect(screen.getByRole('heading', { level: 2, name: /^Dossier bereit/ })).toHaveFocus();
  });

  it('zeigt wieder alle Stellen, wenn die gewählte Stufe leer wird', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('group', { name: 'Ablauf der Bewerbungen' });
    await user.click(stufe('Dossier bereit'));
    await user.click(screen.getByRole('button', { name: /^Als beworben markieren/ }));
    await waitFor(() => expect(titel('Alle Stellen')).toHaveLength(5));
    expect(screen.queryByRole('button', { name: /^Dossier bereit/ })).not.toBeInTheDocument();
  });

  it('meldet einen Fehler beim Statuswechsel, und der alte Status gilt wieder', async () => {
    api({ patchFehler: { status: 500, fehler: 'Da ist etwas kaputtgegangen' } });
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    expect(await screen.findByText(/konnte nicht verschoben werden\. Da ist etwas kaputtgegangen/)).toBeInTheDocument();
    expect(stufe('Dossier bereit')).toHaveTextContent('Dossier bereit 1');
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

  it('«Status ändern» geht in jede Stufe', async () => {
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
    expect(screen.queryByRole('group', { name: 'Ablauf der Bewerbungen' })).not.toBeInTheDocument();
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
