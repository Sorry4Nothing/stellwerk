import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { tokenSpeicher } from './api';
import { AuthProvider } from './auth/Auth';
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
      <AuthProvider>
        <ToastProvider>
          <App />
        </ToastProvider>
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('Anmeldung', () => {
  it('zeigt ohne Token die Anmeldung und ruft die API nicht', () => {
    zeige('/stellen');
    expect(screen.getByRole('heading', { name: 'Anmelden' })).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('prüft das Token mit GET /sources, speichert es in sessionStorage und zeigt die Stellen', async () => {
    fetchMock.mockImplementation(async (url: string) => antwort(200, url.includes('/sources') ? [] : []));
    const user = userEvent.setup();
    zeige('/stellen');
    await user.type(screen.getByLabelText('Zugangstoken'), 'lokal-test-token-0123456789');
    await user.click(screen.getByRole('button', { name: 'Anmelden' }));
    expect(await screen.findByRole('heading', { name: 'Stellen' })).toBeInTheDocument();
    expect(fetchMock.mock.calls[0]![0]).toBe('/api/v1/sources');
    expect(sessionStorage.getItem('stellwerk.token')).toBe('lokal-test-token-0123456789');
    expect(localStorage.length).toBe(0);
  });

  it('zeigt bei falschem Token einen Fehler und speichert nichts', async () => {
    fetchMock.mockResolvedValue(antwort(401, { fehler: 'Nicht angemeldet' }));
    const user = userEvent.setup();
    zeige('/stellen');
    await user.type(screen.getByLabelText('Zugangstoken'), 'falsch');
    await user.click(screen.getByRole('button', { name: 'Anmelden' }));
    expect(await screen.findByText(/Das Token stimmt nicht/)).toBeInTheDocument();
    expect(tokenSpeicher.lesen()).toBeNull();
  });
});

describe('Navigation', () => {
  beforeEach(() => {
    tokenSpeicher.setzen('t');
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

  it('Abmelden löscht das Token und zeigt die Anmeldung', async () => {
    const user = userEvent.setup();
    zeige('/stellen');
    await user.click(await screen.findByRole('button', { name: /Abmelden/ }));
    expect(screen.getByRole('heading', { name: 'Anmelden' })).toBeInTheDocument();
    expect(tokenSpeicher.lesen()).toBeNull();
  });

  it('Design-Schalter merkt sich die Wahl in localStorage', async () => {
    const user = userEvent.setup();
    zeige('/stellen');
    await user.click(await screen.findByRole('button', { name: /Hell|Dunkel/ }));
    expect(['hell', 'dunkel']).toContain(localStorage.getItem('stellwerk.design'));
    expect(document.documentElement.dataset.theme).toBe(localStorage.getItem('stellwerk.design'));
  });
});
