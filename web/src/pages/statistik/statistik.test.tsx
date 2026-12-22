import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Statistik } from '../../api';
import { animateSpion, reduziert } from '../../test/bewegung';
import { ToastProvider } from '../../ui';
import StatistikSeite from './index';
import { keineBewerbung, statistikDaten, wenigeDaten } from './testdaten';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

let fetchMock: ReturnType<typeof vi.fn>;
let antwort: (zeitraum: string) => Response | Promise<Response>;

beforeEach(() => {
  reduziert(true); // die Bewegung hat weiter unten ihre eigenen Tests
  antwort = (z) => json(200, statistikDaten({ zeitraum: z as Statistik['zeitraum'] }));
  fetchMock = vi.fn(async (url: string) => antwort(new URL(url, 'http://x').searchParams.get('zeitraum') ?? ''));
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

function zeige() {
  return render(
    <MemoryRouter>
      <ToastProvider>
        <StatistikSeite uhr={() => new Date(2026, 11, 22)} />
      </ToastProvider>
    </MemoryRouter>,
  );
}

const nbsp = (s: string) => s.replace(' %', '\u00a0%');

describe('Statistik', () => {
  it('zeigt Quoten immer mit Anzahl neben dem Prozentwert', async () => {
    zeige();
    expect(await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' })).toBeInTheDocument();
    expect(screen.getByText('214 Stellen gefunden, 26 Dossiers geschrieben, 24 abgeschickt.')).toBeInTheDocument();
    const zeilen = within(screen.getByRole('region', { name: 'Von der Bewerbung zur Zusage' })).getAllByRole('listitem');
    expect(zeilen.map((z) => z.textContent)).toEqual([
      `Beworben24 abgeschickt${nbsp('100 %')}`,
      `Antwort14 von 24${nbsp('58 %')}`,
      `Gespräch6 von 24${nbsp('25 %')}`,
      `Zusage1 von 24${nbsp('4 %')}`,
    ]);
    expect(screen.queryByText(/Verlässlich werden die Quoten/)).toBeNull();
    expect(fetchMock.mock.calls[0]![0]).toBe('/api/v1/stats?zeitraum=monat');
  });

  it('zeigt Stand, Antwortdauer, Match-Bänder und Quellen mit Anzahl', async () => {
    zeige();
    const stand = await screen.findByRole('region', { name: 'Wo alle gerade stehen' });
    expect(within(stand).getByText('24 Bewerbungen')).toBeInTheDocument();
    expect(within(stand).getByText('Wartet auf Antwort').parentElement).toHaveTextContent('10');
    expect(within(stand).queryByText('Antwort erhalten')).toBeNull(); // leere Stände fehlen in der Legende
    expect(within(stand).getByText('7 Tagen')).toBeInTheDocument();
    expect(within(stand).getByText('Antwort kommt nach')).toBeInTheDocument();
    expect(within(stand).getByText('zwischen 2 und 16 Tagen')).toBeInTheDocument();

    const match = screen.getByRole('region', { name: 'Bringt ein hoher Match mehr?' });
    const bands = within(match).getAllByRole('listitem').map((li) => li.textContent);
    expect(bands).toEqual([
      `80 und mehr4 von 9${nbsp('44 %')}`,
      `70 bis 792 von 10${nbsp('20 %')}`,
      'Unter 70keine–', // keine Bewerbung im Band: kein erfundener Wert
      `Noch nicht bewertet0 von 5${nbsp('0 %')}`, // ohne Match steht es hier, nie in einem Band
    ]);
    const quellen = screen.getByRole('region', { name: 'Welche Quelle bringt Gespräche?' });
    expect(within(quellen).getByText('Firmen in deiner Nähe').parentElement).toHaveTextContent('3 von 6');
  });

  it('hat für die Wochen eine Tabelle als Textalternative und blendet das Bild für Screenreader aus', async () => {
    zeige();
    const karte = await screen.findByRole('region', { name: 'Bewerbungen pro Woche' });
    expect(within(karte).getByText('24 im Dezember, Ziel 8 im Monat')).toBeInTheDocument();
    const tabelle = within(karte).getByRole('table', { name: 'Bewerbungen pro Woche' });
    const zeilen = within(tabelle).getAllByRole('row').slice(1).map((r) => r.textContent);
    expect(zeilen).toEqual(['30.11.4', '7.12.7', '14.12.8', '21.12. (laufend)5']);
    expect(karte.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
  });

  it('bietet den laufenden Monat und «Alles» an, wechselt und lädt neu; «Alles» zeigt Monate mit Ziel', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' });
    expect(screen.getAllByRole('radio').map((r) => (r as HTMLInputElement).labels?.[0]?.textContent)).toEqual(['Dezember', 'Alles']);
    expect(screen.getByRole('radio', { name: 'Dezember' })).toBeChecked();
    await user.click(screen.getByRole('radio', { name: 'Alles' }));
    const karte = await screen.findByRole('region', { name: 'Bewerbungen pro Monat' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/v1/stats?zeitraum=alle', expect.anything());
    expect(within(karte).getByText('Seit Oktober 2026, Ziel 8 im Monat')).toBeInTheDocument();
    expect(within(karte).getAllByText('Ziel 8').length).toBeGreaterThan(0);
  });

  it('zeigt unter 10 Bewerbungen den Hinweis, dass die Quoten noch wenig sagen', async () => {
    antwort = () => json(200, wenigeDaten(3));
    zeige();
    expect(await screen.findByText('Erst 3 Bewerbungen. Verlässlich werden die Quoten ab etwa 10.')).toBeInTheDocument();
    // Die Quoten stehen trotzdem da, mit Anzahl: nichts wird versteckt oder gerundet.
    expect(screen.getByText('1 von 3')).toBeInTheDocument();
    expect(screen.getByText('bisher eine Antwort')).toBeInTheDocument();
  });

  it('sagt bei einer einzigen Bewerbung «Bewerbung» in der Einzahl', async () => {
    antwort = () => json(200, wenigeDaten(1));
    zeige();
    expect(await screen.findByText('Erst 1 Bewerbung. Verlässlich werden die Quoten ab etwa 10.')).toBeInTheDocument();
  });

  it('klappt die Gespräche auf und führt zur Stelle', async () => {
    const user = userEvent.setup();
    zeige();
    const knopf = await screen.findByRole('button', { name: 'Gespräch' });
    expect(knopf).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('heading', { name: 'Diese 2 Gespräche' })).toBeNull();
    await user.click(knopf);
    expect(knopf).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('heading', { name: 'Diese 2 Gespräche' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Kornfeld Logistik AG' })).toHaveAttribute('href', '/stellen/7');
    expect(screen.queryByRole('region', { name: 'Wo alle gerade stehen' })).toBeNull();
    await user.click(knopf);
    expect(screen.getByRole('region', { name: 'Wo alle gerade stehen' })).toBeInTheDocument();
  });

  it('hat keinen Gesprächsknopf, solange es kein Gespräch gibt', async () => {
    antwort = () => json(200, wenigeDaten(3));
    zeige();
    await screen.findByText(/Erst 3 Bewerbungen/);
    expect(screen.queryByRole('button', { name: 'Gespräch' })).toBeNull();
  });

  it('zeigt ohne Bewerbungen «Noch nichts zu zählen» mit nächstem Schritt', async () => {
    antwort = () => json(200, keineBewerbung());
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('radio', { name: 'Alles' }));
    expect(await screen.findByRole('heading', { name: 'Noch nichts zu zählen' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Matches ansehen' })).toHaveAttribute('href', '/stellen');
    expect(screen.queryByText(/\d+\u00a0%/)).toBeNull(); // keine erfundene Quote
  });

  it('bietet bei leerem Zeitraum den längeren Zeitraum an', async () => {
    antwort = (z) => json(200, z === 'alle' ? statistikDaten({ zeitraum: 'alle' }) : keineBewerbung());
    const user = userEvent.setup();
    zeige();
    expect(await screen.findByRole('heading', { name: 'In diesem Monat noch keine Bewerbung' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Alles anzeigen' }));
    expect(await screen.findByRole('heading', { name: 'Bewerbungen pro Monat' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Alles' })).toBeChecked();
  });

  it('zeigt beim Laden Platzhalter und beim Fehler «Statistik nicht geladen» mit Nochmals', async () => {
    let los: (r: Response) => void = () => {};
    antwort = () => new Promise<Response>((res) => (los = res));
    zeige();
    expect(await screen.findByText('Wird geladen')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Statistik' })).toBeInTheDocument();
    los(json(500, { fehler: 'Datenbank nicht erreichbar' }));
    const alarm = await screen.findByRole('alert');
    expect(within(alarm).getByText('Statistik nicht geladen')).toBeInTheDocument();
    expect(within(alarm).getByText('Datenbank nicht erreichbar')).toBeInTheDocument();

    antwort = () => json(200, statistikDaten());
    await userEvent.setup().click(within(alarm).getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' })).toBeInTheDocument();
  });

  it('sagt bei fehlender Antwort, dass nichts verloren ist', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'));
    zeige();
    expect(await screen.findByText('Der Server hat nicht geantwortet. Es ist nichts verloren.')).toBeInTheDocument();
  });
});

describe('Statistik: Bewegung', () => {
  let a: ReturnType<typeof animateSpion>;
  let bilder: FrameRequestCallback[] = [];
  beforeEach(() => {
    reduziert(false);
    a = animateSpion();
    bilder = [];
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => bilder.push(f));
    vi.stubGlobal('cancelAnimationFrame', () => undefined);
  });
  afterEach(() => {
    a.entfernen();
    vi.useRealTimers();
  });
  /** Lässt die Zähler bis ans Ende laufen. */
  const zuEnde = () => {
    for (const t of [1, 5000]) {
      const fs = bilder.splice(0);
      act(() => fs.forEach((f) => f(t)));
    }
  };
  const wachsend = () => a.spion.mock.calls.filter(([k]) => JSON.stringify(k).includes('scale'));
  const quoten = () => within(screen.getByRole('region', { name: 'Von der Bewerbung zur Zusage' })).getAllByRole('listitem').map((li) => li.textContent);

  it('lässt beim Öffnen die Balken nacheinander wachsen und die Prozente mitzählen', async () => {
    zeige();
    await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' });
    const ver = wachsend().map(([, o]) => (o as KeyframeAnimationOptions).delay);
    expect(ver).toEqual(expect.arrayContaining([200, 310, 420, 530])); // Quoten: 110 ms Abstand
    expect(wachsend().every(([, o]) => (o as KeyframeAnimationOptions).duration === 800)).toBe(true);
    // Zu Beginn steht 0 da, Screenreader hören aber schon den Endwert.
    expect(screen.getAllByText('0 %').length).toBeGreaterThan(0);
    expect(screen.getAllByText('58 %')[0]).toHaveClass('nur-screenreader');
    zuEnde();
    expect(quoten()).toEqual([
      `Beworben24 abgeschickt${nbsp('100 %')}`,
      `Antwort14 von 24${nbsp('58 %')}`,
      `Gespräch6 von 24${nbsp('25 %')}`,
      `Zusage1 von 24${nbsp('4 %')}`,
    ]);
  });

  it('bewegt bei «Bewegung reduzieren» nichts und zeigt die Endwerte sofort', async () => {
    reduziert(true);
    zeige();
    await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' });
    expect(a.spion).not.toHaveBeenCalled();
    expect(quoten()[1]).toBe(`Antwort14 von 24${nbsp('58 %')}`);
    expect(bilder).toHaveLength(0);
  });

  it('bewegt beim Wechsel des Zeitraums wieder', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' });
    zuEnde();
    const vorher = wachsend().length;
    await user.click(screen.getByRole('radio', { name: 'Alles' }));
    await screen.findByRole('region', { name: 'Bewerbungen pro Monat' });
    expect(wachsend().length).toBeGreaterThan(vorher);
  });

  it('bewegt beim stillen Nachladen nichts: neue Werte stehen sofort da', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] });
    zeige();
    await act(() => vi.advanceTimersByTimeAsync(0));
    zuEnde();
    const vorher = a.spion.mock.calls.length;
    antwort = (z) => json(200, statistikDaten({ zeitraum: z as Statistik['zeitraum'], antwort: { anzahl: 15, von: 24, prozent: 63 } }));
    await act(() => vi.advanceTimersByTimeAsync(300_000));
    expect(quoten()[1]).toBe(`Antwort15 von 24${nbsp('63 %')}`); // ohne Zwischenwerte
    expect(a.spion.mock.calls.length).toBe(vorher);
    expect(bilder).toHaveLength(0);
  });

  it('bricht die Bewegung ab, wenn man die Seite verlässt', async () => {
    const { unmount } = zeige();
    await screen.findByRole('heading', { name: 'Von der Bewerbung zur Zusage' });
    expect(a.abgebrochen()).toBe(0);
    unmount();
    expect(a.abgebrochen()).toBeGreaterThan(0);
  });
});
