import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { KartenFlaeche } from './KartenFlaeche';
import { ZUHAUSE, treffer } from './testdaten';
import { zoomFuerRing, geometrie } from './logik';

// Das echte Kartenbild braucht WebGL, das es in jsdom nicht gibt. Die Attrappe meldet, was der Test vorgibt.
const bildMeldung = vi.hoisted(() => ({ zustand: 'da' as 'da' | 'fehlt', zuletzt: null as null | { zoom: number; mitte: { lat: number; lon: number } } }));
vi.mock('./KartenBild', async () => {
  const { useEffect } = await import('react');
  return {
    default: function KartenBildAttrappe({ zoom, mitte, onZustand }: { zoom: number; mitte: { lat: number; lon: number }; onZustand: (z: 'da' | 'fehlt') => void }) {
      bildMeldung.zuletzt = { zoom, mitte };
      useEffect(() => onZustand(bildMeldung.zustand), [onZustand]);
      return <div data-testid="bild" />;
    },
  };
});

function mitWebgl() {
  vi.stubGlobal('WebGL2RenderingContext', class {});
}

afterEach(() => {
  vi.unstubAllGlobals();
  bildMeldung.zustand = 'da';
  bildMeldung.zuletzt = null;
});

describe('KartenFlaeche mit Kartenbild', () => {
  it('zeigt die Quelle und blendet das Raster aus, sobald das Bild da ist', async () => {
    mitWebgl();
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[treffer(1, { distanz_km: 5 })]} />);
    expect(await screen.findByText('© swisstopo')).toBeInTheDocument();
    expect(container.querySelector('svg.kf-mit-bild')).not.toBeNull();
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('führt Mitte und Zoom der Karte aus der Zeichnung nach', async () => {
    mitWebgl();
    render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} />);
    await screen.findByTestId('bild');
    const g = geometrie(1000, 700); // Vorgabegrösse, solange nichts gemessen ist
    expect(bildMeldung.zuletzt?.mitte).toEqual({ lat: ZUHAUSE.lat, lon: ZUHAUSE.lon, name: ZUHAUSE.name });
    expect(bildMeldung.zuletzt?.zoom).toBeCloseTo(zoomFuerRing(ZUHAUSE.lat, g.ring, 21), 10);
  });

  it('ein kleinerer Umkreis zoomt näher heran', async () => {
    mitWebgl();
    const { rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={100} treffer={[]} />);
    await screen.findByTestId('bild');
    const weit = bildMeldung.zuletzt!.zoom;
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={5} treffer={[]} />);
    await waitFor(() => expect(bildMeldung.zuletzt!.zoom).toBeGreaterThan(weit + 3));
  });

  it('Ausfall des Bildes: Raster bleibt, kurzer Hinweis, ohne Quelle', async () => {
    mitWebgl();
    bildMeldung.zustand = 'fehlt';
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} />);
    expect(await screen.findByRole('status')).toHaveTextContent('Kartenbild nicht verfügbar');
    expect(screen.queryByText('© swisstopo')).toBeNull();
    expect(container.querySelector('svg.kf-mit-bild')).toBeNull();
    expect(container.querySelector('.kf-raster')).not.toBeNull();
    expect(screen.queryByTestId('bild')).toBeNull();
  });

  it('ohne WebGL wird das Bild gar nicht erst geladen', () => {
    render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} />);
    expect(screen.queryByTestId('bild')).toBeNull();
    expect(screen.getByRole('status')).toHaveTextContent('Kartenbild nicht verfügbar');
  });

  it('ohne Zuhause gibt es weder Bild noch Hinweis', () => {
    mitWebgl();
    render(<KartenFlaeche zuhause={null} umkreisKm={21} treffer={[]} />);
    expect(screen.queryByTestId('bild')).toBeNull();
    expect(screen.queryByRole('status')).toBeNull();
  });
});
