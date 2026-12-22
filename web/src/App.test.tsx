import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { ToastProvider } from './ui';

const antwort = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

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
  it('startet direkt auf /stellen, ohne Token und ohne Speicher im Browser', async () => {
    fetchMock.mockImplementation(async () => antwort(200, []));
    zeige('/');
    expect(await screen.findByRole('heading', { name: 'Stellen' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Zugangstoken')).toBeNull();
    expect(screen.queryByRole('button', { name: /Abmelden/ })).toBeNull();
    expect(fetchMock.mock.calls[0]![1].headers).not.toHaveProperty('Authorization');
    expect(sessionStorage.length).toBe(0);
  });
});

function matchMediaStub(breit: boolean, hell = false) {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('min-width') ? breit : hell,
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

  it('Dunkel ist der Standard, auch wenn der Browser hell meldet', async () => {
    matchMediaStub(true, true);
    fetchMock.mockImplementation(async () => antwort(200, []));
    zeige('/stellen');
    expect(await screen.findByRole('button', { name: /Hell/ })).toBeInTheDocument();
  });
});

describe('Navigation', () => {
  beforeEach(() => {
    fetchMock.mockImplementation(async () => antwort(200, []));
  });

  it('leitet / auf /stellen weiter und hat Skip-Link, Navigation und Inhalt', async () => {
    zeige('/');
    expect(await screen.findByRole('heading', { name: 'Stellen' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zum Inhalt springen' })).toHaveAttribute('href', '#inhalt');
    const nav = screen.getByRole('navigation', { name: 'Hauptnavigation' });
    expect(nav).toHaveTextContent('Stellen');
    expect(nav).toHaveTextContent('Bewerbungen');
    expect(nav).toHaveTextContent('Quellen');
    expect(nav).not.toHaveTextContent('Karte');
    expect(screen.getByRole('main')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Stellen' })).toHaveAttribute('aria-current', 'page');
  });

  it.each([
    ['/bewerbungen', 'Bewerbungen'],
    ['/quellen', 'Quellen'],
  ])('lädt %s', async (pfad, titel) => {
    zeige(pfad);
    expect(await screen.findByRole('heading', { level: 1, name: titel })).toBeInTheDocument();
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

  it('Serverfehler zeigt «Nochmals versuchen» und lädt neu', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('x')).mockResolvedValue(antwort(200, []));
    const user = userEvent.setup();
    zeige('/quellen');
    await user.click(await screen.findByRole('button', { name: 'Nochmals versuchen' }));
    await waitFor(() => expect(screen.getByText('Noch keine Quelle')).toBeInTheDocument());
  });

  it('Design-Schalter merkt sich die Wahl in localStorage', async () => {
    const user = userEvent.setup();
    zeige('/stellen');
    await user.click(await screen.findByRole('button', { name: /Hell|Dunkel/ }));
    expect(['hell', 'dunkel']).toContain(localStorage.getItem('stellwerk.design'));
    expect(document.documentElement.dataset.theme).toBe(localStorage.getItem('stellwerk.design'));
  });
});
