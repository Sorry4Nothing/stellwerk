import { act, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { KartenFlaeche } from './KartenFlaeche';
import { ZUHAUSE, treffer } from './testdaten';
import { geometrie, ruheKamera, stellenKamera, zoomFuerRing } from './logik';

// Das echte Kartenbild braucht WebGL, das es in jsdom nicht gibt. Die Attrappe meldet, was der Test vorgibt,
// und merkt sich jede Kamera, die ihr die Zeichnung setzt.
const bildMeldung = vi.hoisted(() => ({
  zustand: 'da' as 'da' | 'fehlt',
  start: null as null | { lat: number; lon: number; zoom: number },
  gesetzt: [] as { lat: number; lon: number; zoom: number }[],
}));
vi.mock('./KartenBild', async () => {
  const { useEffect, useImperativeHandle } = await import('react');
  return {
    default: function KartenBildAttrappe({ getKamera, onZustand, ref }: { getKamera: () => { lat: number; lon: number; zoom: number }; onZustand: (z: 'da' | 'fehlt') => void; ref?: React.Ref<{ setzen: (k: { lat: number; lon: number; zoom: number }) => void }> }) {
      useImperativeHandle(ref, () => ({ setzen: (k) => void bildMeldung.gesetzt.push(k) }), []);
      useEffect(() => {
        bildMeldung.start = getKamera();
        onZustand(bildMeldung.zustand);
        // nur beim Aufbau, wie das echte Kartenbild
        // eslint-disable-next-line react-hooks/exhaustive-deps
      }, []);
      return <div data-testid="bild" />;
    },
  };
});

function mitWebgl() {
  vi.stubGlobal('WebGL2RenderingContext', class {});
}

/** Steuert die Uhr der Bewegung von Hand: `tick(ms)` zeichnet ein Bild nach ms. */
function uhr() {
  let zeit = 0;
  let nr = 0;
  const bilder = new Map<number, FrameRequestCallback>();
  vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => {
    bilder.set(++nr, f);
    return nr;
  });
  vi.stubGlobal('cancelAnimationFrame', (id: number) => bilder.delete(id));
  return (ms: number) => {
    zeit += ms;
    const fs = [...bilder.values()];
    bilder.clear();
    act(() => fs.forEach((f) => f(zeit)));
  };
}

function reduziert(an: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: an && q.includes('reduce'), addEventListener: () => undefined, removeEventListener: () => undefined }));
}

afterEach(() => {
  vi.unstubAllGlobals();
  bildMeldung.zustand = 'da';
  bildMeldung.start = null;
  bildMeldung.gesetzt = [];
});

describe('KartenFlaeche mit Kartenbild', () => {
  it('zeigt die Quelle und blendet das Raster aus, sobald das Bild da ist', async () => {
    mitWebgl();
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[treffer(1, { distanz_km: 5 })]} />);
    expect(await screen.findByText('© swisstopo')).toBeInTheDocument();
    expect(container.querySelector('svg.kf-mit-bild')).not.toBeNull();
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('startet das Bild mit Mitte und Zoom des Ruhestands', async () => {
    mitWebgl();
    render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} />);
    await screen.findByTestId('bild');
    const g = geometrie(1000, 700); // Vorgabegrösse, solange nichts gemessen ist
    expect(bildMeldung.start).toEqual({ lat: ZUHAUSE.lat, lon: ZUHAUSE.lon, zoom: zoomFuerRing(ZUHAUSE.lat, g.ring, 21) });
  });

  it('ein kleinerer Umkreis zoomt sofort näher heran (ohne Verzögerung beim Ziehen)', async () => {
    mitWebgl();
    const { rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={100} treffer={[]} />);
    await screen.findByTestId('bild');
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={5} treffer={[]} />);
    const weit = zoomFuerRing(ZUHAUSE.lat, geometrie(1000, 700).ring, 100);
    expect(bildMeldung.gesetzt.at(-1)!.zoom).toBeGreaterThan(weit + 3);
    expect(bildMeldung.gesetzt).toHaveLength(2); // je einmal beim Aufbau und beim Ändern, kein Tween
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

describe('KartenFlaeche: Kamera bei Auswahl', () => {
  const g = geometrie(1000, 700);
  const stelle = treffer(1, { lat: 47.3, lon: 8.8 });
  const ruhe = ruheKamera(g, ZUHAUSE, 21);
  const nah = stellenKamera(g, ZUHAUSE, 21, { lat: 47.3, lon: 8.8 });
  const markeTransform = (c: HTMLElement) => c.querySelector('.kf-punkt')?.getAttribute('transform');

  it('die Kamera fliegt zur Stelle, Bild und Zeichnung bekommen in jedem Bild dieselbe Kamera', async () => {
    mitWebgl();
    reduziert(false);
    const tick = uhr();
    const { container, rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} />);
    await screen.findByTestId('bild');
    const davor = markeTransform(container);
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={1} />);
    tick(1);
    tick(550); // halbe Flugzeit
    const mitte = bildMeldung.gesetzt.at(-1)!;
    expect(mitte.zoom).toBeGreaterThan(ruhe.zoom);
    expect(mitte.zoom).toBeLessThan(nah.zoom);
    expect(markeTransform(container)).not.toBe(davor); // die Zeichnung ist mitgewandert
    tick(700);
    expect(bildMeldung.gesetzt.at(-1)).toEqual(nah);
    expect(container.querySelector('.kf-weg')).not.toBeNull();
    expect(container.querySelector('svg')!.getAttribute('class')).toContain('kf-auswahl');
  });

  it('ein Klick mitten im Flug lenkt direkt um, vom aktuellen Stand aus', async () => {
    mitWebgl();
    reduziert(false);
    const tick = uhr();
    const zweite = treffer(2, { lat: 47.17, lon: 8.66 });
    const { rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle, zweite]} />);
    await screen.findByTestId('bild');
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle, zweite]} gewaehlt={1} />);
    tick(1);
    tick(400);
    const unterwegs = bildMeldung.gesetzt.at(-1)!;
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle, zweite]} gewaehlt={2} />);
    expect(bildMeldung.gesetzt.at(-1)).toEqual(unterwegs); // kein Sprung beim Umlenken
    tick(1);
    tick(1200);
    expect(bildMeldung.gesetzt.at(-1)).toEqual(stellenKamera(g, ZUHAUSE, 21, { lat: 47.17, lon: 8.66 }));
  });

  it('Abwählen fliegt zurück in den Ruhestand', async () => {
    mitWebgl();
    reduziert(false);
    const tick = uhr();
    const { rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={1} />);
    await screen.findByTestId('bild');
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={null} />);
    tick(1);
    tick(1100);
    expect(bildMeldung.gesetzt.at(-1)).toEqual(ruhe);
  });

  it('«Bewegung reduzieren»: die Kamera springt sofort, ohne Zwischenbilder', async () => {
    mitWebgl();
    reduziert(true);
    const { rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} />);
    await screen.findByTestId('bild');
    const n = bildMeldung.gesetzt.length;
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={1} />);
    expect(bildMeldung.gesetzt.length).toBe(n + 1);
    expect(bildMeldung.gesetzt.at(-1)).toEqual(nah);
  });
});

describe('KartenFlaeche: Suche', () => {
  const warten = [
    { id: 7, lat: 47.3, lon: 8.8 }, // Nordost vom Zuhause
    { id: 8, lat: 47.17, lon: 8.66 }, // Südwest
  ];
  const strahl = (c: HTMLElement) => c.querySelector('.kf-strahl')!;

  it('der Strahl zeigt jede wartende Stelle, wenn er sie überstreicht, und blendet nach dem Lauf aus', () => {
    reduziert(false);
    const tick = uhr();
    const gemeldet: number[][] = [];
    const suche = (laeuft: boolean) => ({ laeuft, wartend: warten.filter((w) => !gemeldet.flat().includes(w.id)), onUeberstrichen: (ids: number[]) => void gemeldet.push(ids) });
    const { container, rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} suche={suche(true)} />);
    expect(strahl(container).getAttribute('class')).toContain('kf-strahl-an');
    tick(1);
    for (let i = 0; i < 25; i++) {
      tick(100);
      rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} suche={suche(true)} />);
    }
    expect(gemeldet.flat().sort()).toEqual([7, 8]); // beide überstrichen, jede genau einmal
    expect(gemeldet.length).toBe(2); // nicht im selben Bild: der Strahl braucht Zeit dazwischen
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} suche={suche(false)} />);
    expect(strahl(container).getAttribute('class')).not.toContain('kf-strahl-an');
  });

  it('Suche ohne Treffer: der Strahl dreht sich, es erscheint nichts, nichts wird gemeldet', () => {
    reduziert(false);
    const tick = uhr();
    const melden = vi.fn();
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} suche={{ laeuft: true, wartend: [], onUeberstrichen: melden }} />);
    tick(1);
    tick(1000);
    expect(strahl(container).getAttribute('class')).toContain('kf-strahl-an');
    expect(strahl(container).querySelector('g')!.getAttribute('transform')).toMatch(/^rotate\(/);
    expect(melden).not.toHaveBeenCalled();
    expect(container.querySelectorAll('.kf-punkt')).toHaveLength(0);
  });

  it('«Bewegung reduzieren»: kein Strahl, kein Drehen', () => {
    reduziert(true);
    const tick = uhr();
    const melden = vi.fn();
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[]} suche={{ laeuft: true, wartend: warten, onUeberstrichen: melden }} />);
    tick(1);
    tick(3000);
    expect(strahl(container).getAttribute('class')).not.toContain('kf-strahl-an');
    expect(melden).not.toHaveBeenCalled();
  });
});

describe('KartenFlaeche: Stellen kommen und gehen', () => {
  it('eine Stelle, die der Umkreis dazunimmt, blendet ein; eine, die er verliert, blendet aus und verschwindet', () => {
    vi.useFakeTimers();
    reduziert(false);
    const a = treffer(1);
    const b = treffer(2, { lat: 47.31, lon: 8.81 });
    const { container, rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a]} />);
    expect(container.querySelectorAll('.kf-punkt-ein')).toHaveLength(0); // beim ersten Zeichnen steht alles still
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a, b]} />);
    expect(container.querySelectorAll('.kf-punkt-ein')).toHaveLength(1);
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a]} />);
    expect(container.querySelectorAll('.kf-punkt')).toHaveLength(2);
    expect(container.querySelectorAll('.kf-punkt-geht')).toHaveLength(1);
    act(() => void vi.advanceTimersByTime(400));
    expect(container.querySelectorAll('.kf-punkt')).toHaveLength(1);
    vi.useRealTimers();
  });

  it('«Bewegung reduzieren»: die Stelle ist sofort weg', () => {
    reduziert(true);
    const a = treffer(1);
    const b = treffer(2, { lat: 47.31, lon: 8.81 });
    const { container, rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a, b]} />);
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a]} />);
    expect(container.querySelectorAll('.kf-punkt')).toHaveLength(1);
  });

  it('eine vom Strahl gezeigte Stelle ploppt mit Ring auf', () => {
    reduziert(false);
    const a = treffer(1);
    const b = treffer(2, { lat: 47.31, lon: 8.81 });
    const { container, rerender } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a]} ueberstrichen={new Set()} />);
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[a, b]} ueberstrichen={new Set([2])} />);
    expect(container.querySelectorAll('.kf-punkt-neu')).toHaveLength(1);
    expect(container.querySelectorAll('.kf-welle')).toHaveLength(1);
  });
});
