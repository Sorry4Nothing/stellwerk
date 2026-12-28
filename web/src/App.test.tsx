import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { einstellungen, karte } from './pages/karte/testdaten';
import { ToastProvider } from './ui';

const antwort = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

// Die Karte ist die Startseite und braucht Einstellungen und Kartendaten; alles andere bekommt eine leere Liste.
const standard = async (url: string) =>
  url.endsWith('/settings') ? antwort(200, einstellungen()) : url.endsWith('/map') ? antwort(200, karte()) : antwort(200, []);

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

function zeige(pfad: string) {
  return render(
    <MemoryRouter initialEntries={[pfad]}>
      <ToastProvider>
        <App />
      </ToastProvider>
    </MemoryRouter>,
  );
}

describe('ohne Anmeldung', () => {
  it('startet direkt auf der Karte, ohne Token und ohne Speicher im Browser', async () => {
    fetchMock.mockImplementation(standard);
    zeige('/');
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ })).toBeInTheDocument();
    expect(screen.queryByLabelText('Zugangstoken')).toBeNull();
    expect(screen.queryByRole('button', { name: /Abmelden/ })).toBeNull();
    await waitFor(() => expect(fetchMock.mock.calls.some(([url]) => String(url).startsWith('/api/v1'))).toBe(true));
    const apiAufruf = fetchMock.mock.calls.find(([url]) => String(url).startsWith('/api/v1'))!;
    expect(apiAufruf[1].headers).not.toHaveProperty('Authorization');
    expect(sessionStorage.length).toBe(0);
  });
});

function matchMediaStub(breit: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('min-width') ? breit : false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}

describe('nur für den Computer', () => {
  it('zeigt unter 1024 px «Fenster zu schmal» statt der App und lädt nichts', () => {
    matchMediaStub(false);
    zeige('/stellen');
    expect(screen.getByRole('heading', { name: 'Das Fenster ist zu schmal' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe('Fenster wird schmal', () => {
  it('behält ungespeicherte Eingaben, bis es wieder breit ist', async () => {
    let bei = () => undefined as void;
    const mq = { matches: true, addEventListener: (_: string, f: () => void) => (bei = f), removeEventListener: () => undefined };
    vi.stubGlobal('matchMedia', (q: string) => (q === '(min-width: 64rem)' ? mq : { ...mq, matches: false, addEventListener: () => undefined }));
    fetchMock.mockImplementation(standard);
    zeige('/stellen');
    const suche = await screen.findByRole('searchbox');
    fireEvent.change(suche, { target: { value: 'Go' } });
    act(() => {
      mq.matches = false;
      bei();
    });
    expect(screen.getByRole('heading', { name: 'Das Fenster ist zu schmal' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).toBeNull();
    act(() => {
      mq.matches = true;
      bei();
    });
    expect(screen.getByRole('searchbox')).toBe(suche);
    expect(suche).toHaveValue('Go');
  });
});

describe('Navigation', () => {
  beforeEach(() => {
    fetchMock.mockImplementation(standard);
  });

  it('zählt «Zur Freigabe» zu den Bewerbungen', async () => {
    zeige('/freigabe');
    expect(await screen.findByRole('link', { name: 'Bewerbungen' })).toHaveAttribute('aria-current', 'page');
  });

  it('leitet / auf /karte weiter und hat Skip-Link, Navigation und Inhalt', async () => {
    zeige('/');
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zum Inhalt springen' })).toHaveAttribute('href', '#inhalt');
    const nav = screen.getByRole('navigation', { name: 'Hauptnavigation' });
    expect(nav).toHaveTextContent('Karte');
    expect(nav).toHaveTextContent('Stellen');
    expect(nav).toHaveTextContent('Bewerbungen');
    expect(nav).toHaveTextContent('Quellen');
    expect(nav).toHaveTextContent('Einstellungen');
    expect(screen.getByRole('main')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Karte' })).toHaveAttribute('aria-current', 'page');
  });

  it.each([
    ['/bewerbungen', 'Bewerbungen'],
    ['/quellen', 'Quellen'],
    ['/stellen', 'Stellen'],
    ['/einstellungen', 'Einstellungen'],
  ])('lädt %s', async (pfad, titel) => {
    zeige(pfad);
    // Ladezustand und fertige Seite haben je eine eigene Überschrift: erst prüfen, wenn sie im Dokument steht.
    await waitFor(() => expect(screen.getByRole('heading', { level: 1, name: titel })).toBeInTheDocument());
  });

  it('zeigt die 404-Seite für unbekannte Pfade', async () => {
    zeige('/gibt-es-nicht');
    expect(await screen.findByRole('heading', { name: 'Diese Seite gibt es nicht' })).toBeInTheDocument();
  });

  it('zeigt «Stelle nicht mehr da» bei 404 der API', async () => {
    fetchMock.mockResolvedValue(antwort(404, { fehler: 'Stelle unbekannt' }));
    zeige('/stellen/99');
    expect(await screen.findByRole('heading', { name: 'Diese Stelle ist nicht mehr da' })).toBeInTheDocument();
  });

  it('507 der API zeigt «Der Speicher ist voll» mit Knopf, der neu lädt', async () => {
    let voll = true;
    fetchMock.mockImplementation(async (url: string) =>
      String(url).startsWith('/api/') && voll ? antwort(507, { fehler: 'Fehler 507' }) : antwort(200, []),
    );
    const user = userEvent.setup();
    zeige('/quellen');
    expect(await screen.findByRole('heading', { name: 'Der Speicher ist voll' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: 'Quellen' })).toBeInTheDocument();
    voll = false;
    await user.click(screen.getByRole('button', { name: 'Neu laden' }));
    await waitFor(() => expect(screen.getByText('Noch keine Quelle')).toBeInTheDocument());
  });

  it('Serverfehler zeigt «Nochmals versuchen» und lädt neu', async () => {
    let api = 0; // /health (StartPruefung) bleibt ok, nur der erste Aufruf der Quellenliste scheitert
    fetchMock.mockImplementation(async (url: string) => {
      if (String(url).startsWith('/api/v1/sources') && ++api === 1) throw new TypeError('x');
      return antwort(200, []);
    });
    const user = userEvent.setup();
    zeige('/quellen');
    await user.click(await screen.findByRole('button', { name: 'Nochmals versuchen' }));
    await waitFor(() => expect(screen.getByText('Noch keine Quelle')).toBeInTheDocument());
  });
});
