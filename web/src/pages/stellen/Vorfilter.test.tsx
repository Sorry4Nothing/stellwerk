import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { VorfilterStand } from '../../api';
import StellenSeite from './index';
import { SAMMLUNG, apiErsatz, json, zeige } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

const routen = { '/stellen': <StellenSeite />, '/stellen/:id': <p>Detailseite</p> };

const STAND: VorfilterStand = {
  ok: 14,
  vorbehalt: 0,
  aus: 12,
  gruende: [
    { art: 'ort', anzahl: 6 },
    { art: 'titel', anzahl: 3 },
    { art: 'pensum', anzahl: 2 },
    { art: 'stichwort', anzahl: 1 },
  ],
  vorbehalt_gruende: [],
};

/** Liste und Vorfilter-Zahlen; `vorfilter` darf eine fertige Antwort oder eine Funktion sein. */
function server(vorfilter: (() => Response) | unknown) {
  return apiErsatz((a) => {
    if (a.pfad.startsWith('/jobs?')) return json(200, SAMMLUNG);
    if (a.pfad === '/jobs/vorfilter') return typeof vorfilter === 'function' ? (vorfilter as () => Response)() : json(200, vorfilter);
    return undefined;
  });
}
const block = () => screen.findByRole('region', { name: 'Vorfilter' });

describe('Stellen: Vorfilter', () => {
  it('zeigt, wie viele Stellen aussortiert sind, und klappt die Gründe nach Häufigkeit auf', async () => {
    server(STAND);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    expect(within(b).getByText(/von 26 Stellen aussortiert/)).toHaveTextContent('12 von 26 Stellen aussortiert');
    const knopf = within(b).getByRole('button', { name: 'Gründe zeigen' });
    expect(knopf).toHaveAttribute('aria-expanded', 'false');
    await nutzer.click(knopf);
    expect(knopf).toHaveAttribute('aria-expanded', 'true');
    expect(knopf).toHaveTextContent('Gründe ausblenden');
    const zeilen = within(within(b).getByRole('list', { name: 'Gründe des Vorfilters' })).getAllByRole('listitem');
    expect(zeilen.map((z) => z.textContent)).toEqual([
      'Ort ausserhalb der Region6',
      'Ausschlusswort im Titel3',
      'Pensum zu tief2',
      'Kein Stichwort aus dem Suchprofil im Inserat1',
    ]);
  });

  it('der Knopf schaltet «Aussortierte zeigen» in der Liste, auch zurück', async () => {
    server(STAND);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    await nutzer.click(within(b).getByRole('button', { name: 'Aussortierte in der Liste zeigen' }));
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen?aussortierte=1');
    expect(screen.getByText('4 von 6 Stellen')).toBeInTheDocument();
    await nutzer.click(within(b).getByRole('button', { name: 'Aussortierte ausblenden' }));
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen');
    expect(screen.getByTestId('ort')).not.toHaveTextContent('aussortierte');
  });

  it('unbekannte Art heisst «Anderer Grund»', async () => {
    server({ ok: 1, aus: 2, gruende: [{ art: 'etwas-neues', anzahl: 2 }] });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    expect(within(b).getByText('Anderer Grund')).toBeInTheDocument();
  });

  it('nichts aussortiert: ein ruhiger Satz ohne Knöpfe', async () => {
    server({ ok: 9, aus: 0, gruende: [] });
    zeige(routen, '/stellen');
    expect(await screen.findByText('Der Vorfilter hat keine der 9 Stellen aussortiert.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Gründe zeigen' })).not.toBeInTheDocument();
  });

  it('noch nichts geprüft', async () => {
    server({ ok: 0, aus: 0, gruende: [] });
    zeige(routen, '/stellen');
    expect(await screen.findByText('Der Vorfilter hat noch keine Stelle geprüft.')).toBeInTheDocument();
  });

  it('Ladefehler: kurzer Satz, «Nochmals versuchen» holt es nach, die Liste bleibt', async () => {
    let n = 0;
    server(() => (++n === 1 ? json(500, { fehler: 'kaputt' }) : json(200, STAND)));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByText('Die Zahlen des Vorfilters sind gerade nicht lesbar.')).toBeInTheDocument();
    expect(screen.getByText('3 von 6 Stellen')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByText(/von 26 Stellen aussortiert/)).toBeInTheDocument();
  });

  it('eine unerwartete Antwortform wird wie ein Ladefehler behandelt', async () => {
    server({ irgendwas: 1 });
    zeige(routen, '/stellen');
    expect(await screen.findByText('Die Zahlen des Vorfilters sind gerade nicht lesbar.')).toBeInTheDocument();
  });

  it('ohne «gruende» bricht nichts', async () => {
    server({ ok: 1, aus: 3 });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    expect(within(b).queryAllByRole('listitem')).toHaveLength(0);
  });

  it('lädt: Platzhalter in Zeilenhöhe', async () => {
    server(() => new Promise<Response>(() => {}) as unknown as Response);
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    expect(screen.getAllByText('Wird geladen').length).toBeGreaterThan(0);
  });
});
