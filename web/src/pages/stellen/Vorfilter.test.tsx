import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { VorfilterStand } from '../../api';
import StellenSeite from './index';
import { SAMMLUNG, json, stellenServer, zeige } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

const routen = { '/stellen': <StellenSeite />, '/stellen/:id': <p>Detailseite</p> };

const STAND: VorfilterStand = {
  ok: 14,
  vorbehalt: 0,
  vorbehalt_gruende: [],
  aus: 12,
  gruende: [
    { art: 'ort', anzahl: 6 },
    { art: 'titel', anzahl: 3 },
    { art: 'pensum', anzahl: 2 },
    { art: 'stichwort', anzahl: 1 },
  ],
};

/** Liste und Vorfilter-Zahlen; `vorfilter` darf eine fertige Antwort oder eine Funktion sein. */
function server(vorfilter: (() => Response) | unknown) {
  return stellenServer(SAMMLUNG, {
    vor: (a) => (a.pfad === '/jobs/vorfilter' ? (typeof vorfilter === 'function' ? (vorfilter as () => Response)() : json(200, vorfilter)) : undefined),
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
    expect(await screen.findByText('3 Stellen')).toBeInTheDocument();
    await nutzer.click(within(b).getByRole('button', { name: 'Aussortierte ausblenden' }));
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen');
    expect(screen.getByTestId('ort')).not.toHaveTextContent('aussortierte');
  });

  it('zählt Stellen mit Vorbehalt dazu und nennt ihre Gründe lesbar', async () => {
    server({ ...STAND, ok: 14, vorbehalt: 5, aus: 12, vorbehalt_gruende: [{ art: 'it_ohne_stichwort', anzahl: 3 }, { art: 'pensum', anzahl: 2 }] });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    expect(within(b).getByText(/von 31 Stellen aussortiert/)).toHaveTextContent('12 von 31 Stellen aussortiert, 5 mit Vorbehalt');
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    const zeilen = within(within(b).getByRole('list', { name: 'Gründe für Vorbehalte' })).getAllByRole('listitem');
    expect(zeilen.map((z) => z.textContent)).toEqual(['IT, aber kein Stichwort3', 'Pensum zu tief2']);
  });

  it('der Knopf schaltet den Filter «nur Stellen mit Vorbehalt», auch zurück', async () => {
    server({ ...STAND, vorbehalt: 5, vorbehalt_gruende: [{ art: 'pensum', anzahl: 5 }] });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    await nutzer.click(within(b).getByRole('button', { name: 'Nur Stellen mit Vorbehalt zeigen' }));
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen?vorbehalt=nur');
    await nutzer.click(within(b).getByRole('button', { name: 'Alle Stellen zeigen' }));
    expect(screen.getByTestId('ort')).not.toHaveTextContent('vorbehalt');
  });

  it('nichts aussortiert, aber Vorbehalte: der Satz nennt sie, es gibt keinen Knopf für Aussortierte', async () => {
    server({ ok: 9, vorbehalt: 2, aus: 0, gruende: [], vorbehalt_gruende: [{ art: 'it_ohne_stichwort', anzahl: 2 }] });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    expect(within(b).getByText(/von 11 Stellen aussortiert/)).toHaveTextContent('0 von 11 Stellen aussortiert, 2 mit Vorbehalt');
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    expect(within(b).queryByRole('button', { name: 'Aussortierte in der Liste zeigen' })).not.toBeInTheDocument();
    expect(within(b).queryByRole('list', { name: 'Gründe des Vorfilters' })).not.toBeInTheDocument();
  });

  it('nennt die Gründe «Titel passt nicht» und «keine Stelle» beim Namen', async () => {
    server({ ok: 1, vorbehalt: 0, aus: 5, gruende: [{ art: 'titel_profil', anzahl: 3 }, { art: 'keine_stelle', anzahl: 2 }] });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    const b = await block();
    await nutzer.click(within(b).getByRole('button', { name: 'Gründe zeigen' }));
    expect(within(b).getAllByRole('listitem').map((x) => x.textContent)).toEqual(['Titel passt nicht zum Suchprofil3', 'Keine ausgeschriebene Stelle2']);
  });

  it('unbekannte Art heisst «Anderer Grund»', async () => {
    server({ ok: 1, vorbehalt: 0, aus: 2, gruende: [{ art: 'etwas-neues', anzahl: 2 }] });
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
    expect(await screen.findByText('2 Stellen')).toBeInTheDocument();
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
    await screen.findByText('2 Stellen');
    expect(screen.getAllByText('Wird geladen').length).toBeGreaterThan(0);
  });
});
