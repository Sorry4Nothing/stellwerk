import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from '../App';
import { einstellungen, karte } from '../pages/karte/testdaten';
import { animationErsetzen } from '../test/animation';
import { ToastProvider } from '../ui';

const antwort = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

let fetchMock: ReturnType<typeof vi.fn>;
let anim: ReturnType<typeof animationErsetzen>;
beforeEach(() => {
  anim = animationErsetzen();
  fetchMock = vi.fn(async (url: string) => (url.endsWith('/settings') ? antwort(einstellungen()) : url.endsWith('/map') ? antwort(karte()) : antwort([])));
  vi.stubGlobal('fetch', fetchMock);
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('min-width'), addEventListener: () => undefined, removeEventListener: () => undefined }));
});
afterEach(() => {
  anim.entfernen();
  vi.unstubAllGlobals();
});

function zeige(pfad: string) {
  return render(
    <MemoryRouter initialEntries={[pfad]}>
      <ToastProvider>
        <App />
      </ToastProvider>
    </MemoryRouter>,
  );
}

const mapAufrufe = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith('/map')).length;

describe('Seitenwechsel', () => {
  it('Karte bleibt dahinter bestehen, lädt nicht neu; das Panel fährt auf und beim Zurück zu', async () => {
    const user = userEvent.setup();
    const { container } = zeige('/karte');
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    const halter = container.querySelector('.karte-halter')!;
    const kartenpanel = container.querySelector('.karte-panel')!;
    expect(mapAufrufe()).toBe(1);
    expect(container.querySelector('.seiten-panel')).toBeNull();

    await user.click(screen.getByRole('link', { name: 'Stellen' }));
    const panel = container.querySelector('.seiten-panel')!;
    expect(await screen.findByRole('heading', { level: 1, name: 'Stellen' })).toBeInTheDocument();
    // Fokus sofort, Karte dahinter still gelegt (nicht erreichbar, nicht vorgelesen), aber noch da
    expect(screen.getByRole('main')).toHaveFocus();
    expect(halter).toHaveAttribute('inert');
    expect(halter).toHaveAttribute('aria-hidden', 'true');
    expect(container.querySelector('.karte-halter')).toBe(halter);
    expect(container.querySelector('.karte-panel')).toBe(kartenpanel);
    const auf = anim.laeufe.find((l) => l.el === panel && l.optionen.duration === 500)!;
    expect(auf.keyframes.at(-1)).toHaveProperty('clipPath', 'inset(0px 0px 0px 0px)');

    // zurück: Panel fährt in 0,45 s zu und bleibt bis dahin stehen, die Karte ist sofort wieder bedienbar
    await user.click(screen.getByRole('link', { name: 'Karte' }));
    expect(halter).not.toHaveAttribute('inert');
    expect(container.querySelector('.karte-halter')).toBe(halter);
    expect(panel).toHaveAttribute('inert');
    const zu = anim.laeufe.find((l) => l.el === panel && l.optionen.duration === 450 && l.keyframes[0]?.clipPath === 'inset(0px 0px 0px 0px)')!;
    expect(container.querySelector('.seiten-panel')).toBe(panel);
    await act(async () => zu.beenden());
    await waitFor(() => expect(container.querySelector('.seiten-panel')).toBeNull());
    expect(container.querySelector('.karte-panel')).toBe(kartenpanel);
    expect(mapAufrufe()).toBe(1); // nie neu geladen
  });

  it('lässt sich unterbrechen: Weiter zur nächsten Seite mitten im Zufahren bricht ab, das Panel bleibt', async () => {
    const user = userEvent.setup();
    const { container } = zeige('/karte');
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    await user.click(screen.getByRole('link', { name: 'Stellen' }));
    await screen.findByRole('heading', { level: 1, name: 'Stellen' });
    const panel = container.querySelector('.seiten-panel')!;
    await user.click(screen.getByRole('link', { name: 'Karte' }));
    const zu = anim.laeufe.find((l) => l.el === panel && l.keyframes[0]?.clipPath === 'inset(0px 0px 0px 0px)')!;
    await user.click(screen.getByRole('link', { name: 'Quellen' }));
    expect(zu.cancel).toHaveBeenCalled();
    await act(async () => zu.beenden()); // ein spätes Ende der abgebrochenen Fahrt darf das Panel nicht entfernen
    expect(container.querySelector('.seiten-panel')).toBe(panel);
    expect(await screen.findByRole('heading', { level: 1, name: 'Quellen' })).toBeInTheDocument();
  });

  it('Inhalte kommen gestaffelt mit 40 ms Abstand', async () => {
    const user = userEvent.setup();
    zeige('/karte');
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    await user.click(screen.getByRole('link', { name: 'Quellen' }));
    await screen.findByRole('heading', { level: 1, name: 'Quellen' });
    const verzoegerungen = anim.laeufe.filter((l) => l.optionen.fill === 'backwards').map((l) => l.optionen.delay as number);
    expect(verzoegerungen.length).toBeGreaterThan(1);
    expect(verzoegerungen[1]! - verzoegerungen[0]!).toBe(40);
  });

  it('Bewegung reduzieren: keine Animation, Endzustand sofort, Panel weg beim Zurück', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('min-width') || q.includes('reduce'), addEventListener: () => undefined, removeEventListener: () => undefined }));
    const user = userEvent.setup();
    const { container } = zeige('/karte');
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    await user.click(screen.getByRole('link', { name: 'Stellen' }));
    await screen.findByRole('heading', { level: 1, name: 'Stellen' });
    await user.click(screen.getByRole('link', { name: 'Karte' }));
    await waitFor(() => expect(container.querySelector('.seiten-panel')).toBeNull());
    expect(anim.aufgerufen()).toBe(0);
    expect(screen.getByRole('main')).toHaveFocus();
  });
});
