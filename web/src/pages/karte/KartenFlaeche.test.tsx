import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { KartenFlaeche } from './KartenFlaeche';
import { ZUHAUSE, treffer } from './testdaten';
import { geometrie, kmText, massstab, projiziere, ruheKamera, stellenKamera, verschiebe, zoomFuerRing, type Kamera } from './logik';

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

describe('KartenFlaeche: Bedienung', () => {
  const g = geometrie(1000, 700);
  const ruhe = ruheKamera(g, ZUHAUSE, 21);
  const stelle = treffer(1, { lat: 47.3, lon: 8.8 });
  const RECT = { left: 0, top: 0, width: 1000, height: 700, right: 1000, bottom: 700, x: 0, y: 0, toJSON: () => ({}) };
  const letzte = () => bildMeldung.gesetzt.at(-1)!;
  const nahe = (a: Kamera, b: Kamera) => {
    expect(a.lat).toBeCloseTo(b.lat, 8);
    expect(a.lon).toBeCloseTo(b.lon, 8);
    expect(a.zoom).toBeCloseTo(b.zoom, 8);
  };
  const zeiger = (id: number, x: number, y: number) => ({ pointerId: id, pointerType: 'mouse', button: 0, clientX: x, clientY: y });
  const flaeche = (c: HTMLElement) => {
    const svg = c.querySelector<SVGSVGElement>('svg.kf')!;
    svg.getBoundingClientRect = () => RECT;
    return svg;
  };
  /** Zeichnet die Karte, wartet auf das Bild und liefert die Fläche. */
  async function zeige(props: Partial<React.ComponentProps<typeof KartenFlaeche>> = {}) {
    mitWebgl();
    const r = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} {...props} />);
    await screen.findByTestId('bild');
    return { ...r, svg: flaeche(r.container) };
  }
  const zuhauseBild = (c: HTMLElement) => {
    const [x, y] = /translate\(([-\d.e]+) ([-\d.e]+)\)/.exec(c.querySelector('.kf-zuhause')!.getAttribute('transform')!)!.slice(1).map(Number) as [number, number];
    return { x, y };
  };

  it('Ziehen verschiebt die Karte erst ab 4 Bildpunkten; Bild und Zeichnung bekommen dieselbe Kamera', async () => {
    reduziert(false);
    const tick = uhr();
    const { container, svg } = await zeige();
    const n = bildMeldung.gesetzt.length;
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    fireEvent.pointerMove(svg, zeiger(1, 503, 350));
    tick(16);
    expect(bildMeldung.gesetzt).toHaveLength(n); // 3 Bildpunkte sind noch kein Ziehen
    expect(svg.classList.contains('kf-zieht')).toBe(false);
    fireEvent.pointerMove(svg, zeiger(1, 560, 350));
    tick(16);
    expect(letzte()).toEqual(verschiebe(ruhe, 60, 0));
    expect(svg.classList.contains('kf-zieht')).toBe(true); // Cursor «grabbing»
    expect(zuhauseBild(container).x).toBeCloseTo(560, 3); // die Zeichnung ist mitgewandert
    fireEvent.pointerUp(svg, zeiger(1, 560, 350));
    expect(svg.classList.contains('kf-zieht')).toBe(false);
  });

  it('mehrere Bewegungen in einem Bild ergeben einen Schritt (kein Zeichnen je Mausbewegung)', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige();
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    const n = bildMeldung.gesetzt.length;
    for (const x of [520, 540, 560, 580]) fireEvent.pointerMove(svg, zeiger(1, x, 350));
    tick(16);
    expect(bildMeldung.gesetzt).toHaveLength(n + 1);
    expect(letzte()).toEqual(verschiebe(ruhe, 80, 0));
  });

  it('nach dem Ziehen löst der Klick keinen Punkt aus; ein Klick ohne Ziehen schon', async () => {
    reduziert(false);
    const tick = uhr();
    const onWaehlen = vi.fn();
    const { container } = await zeige({ onWaehlen });
    const punkt = container.querySelector('.kf-punkt')!;
    // fast still: bleibt ein Klick
    fireEvent.pointerDown(punkt, zeiger(1, 700, 200));
    fireEvent.pointerMove(punkt, zeiger(1, 702, 201));
    fireEvent.pointerUp(punkt, zeiger(1, 702, 201));
    fireEvent.click(punkt);
    expect(onWaehlen).toHaveBeenCalledTimes(1);
    // vom Punkt aus ziehen: kein Klick
    fireEvent.pointerDown(punkt, zeiger(2, 700, 200));
    fireEvent.pointerMove(punkt, zeiger(2, 740, 230));
    tick(16);
    fireEvent.pointerUp(punkt, zeiger(2, 740, 230));
    fireEvent.click(punkt);
    expect(onWaehlen).toHaveBeenCalledTimes(1);
    // der nächste Klick geht wieder durch
    fireEvent.pointerDown(punkt, zeiger(3, 700, 200));
    fireEvent.pointerUp(punkt, zeiger(3, 700, 200));
    fireEvent.click(punkt);
    expect(onWaehlen).toHaveBeenCalledTimes(2);
  });

  it('das Rad zoomt stufenlos auf die Stelle unter dem Zeiger und hält die Seite an', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige();
    const unter = projiziere(g, ruhe, 47.3, 8.8); // dieser Ort liegt unter dem Zeiger
    const nichtAngehalten = fireEvent.wheel(svg, { deltaY: -150, clientX: unter.x, clientY: unter.y });
    expect(nichtAngehalten).toBe(false); // preventDefault: die Seite scrollt nicht
    tick(16);
    const k = letzte();
    expect(k.zoom).toBeCloseTo(ruhe.zoom + 0.5, 8); // 150 Bildpunkte Rad sind eine halbe Stufe
    const danach = projiziere(g, k, 47.3, 8.8);
    expect(danach.x).toBeCloseTo(unter.x, 3);
    expect(danach.y).toBeCloseTo(unter.y, 3);
  });

  it('mehrere Radschritte in einem Bild ergeben einen Schritt; Zeilen und Seiten werden umgerechnet', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige();
    const n = bildMeldung.gesetzt.length;
    fireEvent.wheel(svg, { deltaY: -100, clientX: 500, clientY: 350 });
    fireEvent.wheel(svg, { deltaY: -3, deltaMode: 1, clientX: 500, clientY: 350 }); // 3 Zeilen = 99 Bildpunkte
    tick(16);
    expect(bildMeldung.gesetzt).toHaveLength(n + 1);
    expect(letzte().zoom).toBeCloseTo(ruhe.zoom + 199 / 300, 8);
  });

  it('Pinch am Trackpad (Rad mit Strg) zoomt schneller', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige();
    const nichtAngehalten = fireEvent.wheel(svg, { deltaY: -50, ctrlKey: true, clientX: 500, clientY: 350 });
    expect(nichtAngehalten).toBe(false); // sonst zoomt der Browser die ganze Seite
    tick(16);
    expect(letzte().zoom).toBeCloseTo(ruhe.zoom + 0.5, 8);
  });

  it('Einstellungsseite: das Rad scrollt die Seite, nur mit Strg oder Cmd zoomt es', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige({ radNurMitStrg: true });
    const n = bildMeldung.gesetzt.length;
    expect(fireEvent.wheel(svg, { deltaY: -100, clientX: 500, clientY: 350 })).toBe(true); // nicht angehalten
    tick(16);
    expect(bildMeldung.gesetzt).toHaveLength(n);
    expect(fireEvent.wheel(svg, { deltaY: -100, metaKey: true, clientX: 500, clientY: 350 })).toBe(false);
    tick(16);
    expect(letzte().zoom).toBeGreaterThan(ruhe.zoom);
  });

  it('zwei Finger zoomen um ihren Mittelpunkt und ziehen mit', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg, container } = await zeige();
    fireEvent.pointerDown(svg, { ...zeiger(1, 400, 350), pointerType: 'touch' });
    fireEvent.pointerDown(svg, { ...zeiger(2, 600, 350), pointerType: 'touch' });
    fireEvent.pointerMove(svg, { ...zeiger(2, 800, 350), pointerType: 'touch' }); // Abstand 200 -> 400, Mitte 500 -> 600
    tick(16);
    const k = letzte();
    expect(k.zoom).toBeCloseTo(ruhe.zoom + 1, 8);
    // Der Ort unter der alten Mitte (hier das Zuhause) steht jetzt unter der neuen.
    const heim = projiziere(g, k, ZUHAUSE.lat, ZUHAUSE.lon);
    expect(heim.x).toBeCloseTo(600, 3);
    expect(heim.y).toBeCloseTo(350, 3);
    fireEvent.pointerUp(svg, { ...zeiger(2, 800, 350), pointerType: 'touch' });
    // der übrige Finger zieht weiter, ohne erneute Schwelle
    fireEvent.pointerMove(svg, { ...zeiger(1, 410, 350), pointerType: 'touch' });
    tick(16);
    expect(zuhauseBild(container).x).toBeCloseTo(610, 3);
    fireEvent.pointerUp(svg, { ...zeiger(1, 410, 350), pointerType: 'touch' });
    expect(svg.classList.contains('kf-zieht')).toBe(false);
  });

  it('Doppelklick zoomt eine Stufe hinein, mit Umschalt hinaus; auf einem Punkt nicht', async () => {
    reduziert(true); // springt ohne Bewegung
    const { svg, container } = await zeige({ onWaehlen: () => undefined });
    await act(async () => void fireEvent.dblClick(svg, { clientX: 500, clientY: 350 }));
    nahe(letzte(), { ...ruhe, zoom: ruhe.zoom + 1 });
    await act(async () => void fireEvent.dblClick(svg, { clientX: 500, clientY: 350, shiftKey: true }));
    nahe(letzte(), ruhe);
    const n = bildMeldung.gesetzt.length;
    await act(async () => void fireEvent.dblClick(container.querySelector('.kf-punkt')!));
    expect(bildMeldung.gesetzt).toHaveLength(n);
  });

  it('der Doppelklick läuft als Bewegung, wenn sie erlaubt ist', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg } = await zeige();
    await act(async () => void fireEvent.dblClick(svg, { clientX: 500, clientY: 350 }));
    tick(1);
    tick(150);
    const mitte = letzte().zoom;
    expect(mitte).toBeGreaterThan(ruhe.zoom);
    expect(mitte).toBeLessThan(ruhe.zoom + 1);
    tick(400);
    expect(letzte().zoom).toBeCloseTo(ruhe.zoom + 1, 8);
  });

  it('Knöpfe: Vergrössern, Verkleinern und Zentrieren; am Zoom-Limit ist der Knopf gesperrt', async () => {
    reduziert(true);
    const { svg } = await zeige();
    const plus = screen.getByRole('button', { name: 'Vergrössern' });
    const minus = screen.getByRole('button', { name: 'Verkleinern' });
    const mitte = screen.getByRole('button', { name: 'Auf Zuhause zentrieren' });
    expect(plus).toBeEnabled();
    await act(async () => void fireEvent.click(plus));
    nahe(letzte(), { ...ruhe, zoom: ruhe.zoom + 1 });
    for (let i = 0; i < 8; i++) await act(async () => void fireEvent.click(plus));
    expect(letzte().zoom).toBe(16);
    expect(plus).toBeDisabled();
    expect(minus).toBeEnabled();
    for (let i = 0; i < 12; i++) await act(async () => void fireEvent.click(minus));
    expect(letzte().zoom).toBe(7);
    expect(minus).toBeDisabled();
    expect(plus).toBeEnabled();
    // verschieben, dann zentrieren: der Ruhestand ist wieder da
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    fireEvent.pointerMove(svg, zeiger(1, 600, 350));
    fireEvent.pointerUp(svg, zeiger(1, 600, 350));
    await act(async () => void fireEvent.click(mitte));
    nahe(letzte(), ruhe);
  });

  it('Tastatur: Pfeile verschieben, Plus und Minus zoomen, 0 zentriert; mit Strg bleibt es dem Browser', async () => {
    reduziert(true);
    const { svg } = await zeige();
    svg.focus();
    expect(document.activeElement).toBe(svg);
    expect(svg.getAttribute('tabindex')).toBe('0');
    await act(async () => void fireEvent.keyDown(svg, { key: 'ArrowRight' }));
    nahe(letzte(), verschiebe(ruhe, -100, 0)); // die Ansicht geht nach rechts, der Inhalt nach links
    await act(async () => void fireEvent.keyDown(svg, { key: 'ArrowUp' }));
    nahe(letzte(), verschiebe(verschiebe(ruhe, -100, 0), 0, 100));
    await act(async () => void fireEvent.keyDown(svg, { key: '+' }));
    expect(letzte().zoom).toBeCloseTo(ruhe.zoom + 1, 8);
    await act(async () => void fireEvent.keyDown(svg, { key: '-' }));
    expect(letzte().zoom).toBeCloseTo(ruhe.zoom, 8);
    await act(async () => void fireEvent.keyDown(svg, { key: '0' }));
    nahe(letzte(), ruhe);
    const n = bildMeldung.gesetzt.length;
    await act(async () => void fireEvent.keyDown(svg, { key: '+', ctrlKey: true }));
    expect(bildMeldung.gesetzt).toHaveLength(n);
  });

  it('Tastatur: der Umkreis-Griff behält seine Pfeiltasten, Punkte ihre Tasten, die Karte bleibt still', async () => {
    reduziert(true);
    const onUmkreis = vi.fn();
    const onWaehlen = vi.fn();
    const { container } = await zeige({ onUmkreis, onWaehlen });
    const n = bildMeldung.gesetzt.length;
    fireEvent.keyDown(screen.getByRole('slider', { name: 'Umkreis auf der Karte' }), { key: 'ArrowRight' });
    expect(onUmkreis).toHaveBeenCalledWith(22);
    fireEvent.keyDown(screen.getByRole('slider', { name: 'Umkreis auf der Karte' }), { key: '+' });
    const punkt = container.querySelector('.kf-punkt')!;
    fireEvent.keyDown(punkt, { key: 'Enter' });
    fireEvent.keyDown(punkt, { key: ' ' });
    fireEvent.keyDown(punkt, { key: 'ArrowLeft' });
    expect(onWaehlen).toHaveBeenCalledTimes(2);
    expect(bildMeldung.gesetzt).toHaveLength(n);
  });

  it('eine Geste bricht den Flug zur Stelle sofort ab', async () => {
    reduziert(false);
    const tick = uhr();
    const { rerender, svg } = await zeige();
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={1} />);
    tick(1);
    tick(400);
    const unterwegs = letzte();
    fireEvent.wheel(svg, { deltaY: -100, clientX: 500, clientY: 350 });
    tick(16);
    const geste = letzte();
    expect(geste.zoom).toBeCloseTo(unterwegs.zoom + 1 / 3, 6);
    tick(2000);
    expect(letzte()).toBe(geste); // der Flug läuft nicht weiter
  });

  it('Ausschnitt bleibt bei neuen Daten, anderem Umkreis und neuer Fenstergrösse; nur der Ring ändert sich', async () => {
    reduziert(false);
    const tick = uhr();
    const messer: (() => void)[] = [];
    vi.stubGlobal('ResizeObserver', class { constructor(f: () => void) { messer.push(f); } observe() {} disconnect() {} });
    const { svg, container, rerender } = await zeige();
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    fireEvent.pointerMove(svg, zeiger(1, 620, 380));
    tick(16);
    fireEvent.pointerUp(svg, zeiger(1, 620, 380));
    const mein = letzte();
    const n = bildMeldung.gesetzt.length;
    const ringR = () => Number(container.querySelector('.kf-ring')!.getAttribute('r'));
    expect(ringR()).toBeCloseTo(g.ring, 3);
    // neue Daten (andere Liste, neue Stelle) und ein anderer Umkreis
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={5} treffer={[stelle, treffer(2, { lat: 47.31, lon: 8.81 })]} />);
    expect(bildMeldung.gesetzt).toHaveLength(n);
    expect(letzte()).toBe(mein);
    expect(ringR()).toBeCloseTo(g.ring * 2 ** (mein.zoom - zoomFuerRing(ZUHAUSE.lat, g.ring, 5)), 3); // der Ring wächst auf 21/5 der Grösse
    expect(zuhauseBild(container).x).toBeCloseTo(620, 3); // das Zuhause bleibt, wo es war
    // neue Fenstergrösse: die Mitte bleibt dieselbe
    svg.getBoundingClientRect = () => ({ ...RECT, width: 800, height: 600, right: 800, bottom: 600 });
    act(() => messer.forEach((f) => f()));
    expect(bildMeldung.gesetzt).toHaveLength(n);
    expect(letzte()).toBe(mein);
    // «Auf Zuhause zentrieren» stellt den Ruhestand her; danach gilt wieder das gewohnte Verhalten
    tick(1);
    await act(async () => void fireEvent.click(screen.getByRole('button', { name: 'Auf Zuhause zentrieren' })));
    tick(1);
    tick(1100);
    nahe(letzte(), ruheKamera(geometrie(800, 600), ZUHAUSE, 5));
    rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={50} treffer={[stelle]} />);
    nahe(letzte(), ruheKamera(geometrie(800, 600), ZUHAUSE, 50));
  });

  it('Umkreis-Griff bei verschobener Karte: der Abstand zählt vom Zuhause, der Umkreis springt nicht', async () => {
    reduziert(false);
    const tick = uhr();
    const onUmkreis = vi.fn();
    const { svg } = await zeige({ onUmkreis });
    fireEvent.pointerDown(svg, zeiger(1, 300, 300));
    fireEvent.pointerMove(svg, zeiger(1, 400, 300)); // 100 nach rechts
    tick(16);
    fireEvent.pointerUp(svg, zeiger(1, 400, 300));
    const griff = screen.getByRole('slider', { name: 'Umkreis auf der Karte' });
    // Zuhause liegt jetzt bei (600, 350), der Ring hat 260 Halbmesser: der Griff steht bei (860, 350).
    fireEvent.pointerDown(griff, zeiger(5, 860, 350));
    fireEvent.pointerMove(griff, zeiger(5, 860, 350));
    expect(onUmkreis).toHaveBeenLastCalledWith(21); // am Griff selbst ändert sich nichts
    fireEvent.pointerMove(griff, zeiger(5, 1050, 350)); // 450 vom Zuhause: 21 · 450 / 260
    expect(onUmkreis).toHaveBeenLastCalledWith(36);
    fireEvent.pointerUp(griff, zeiger(5, 1050, 350));
    expect(letzte().lon).toBeLessThan(ruhe.lon); // das Ziehen am Griff hat die Karte nicht bewegt
  });

  it('Haufen werden nach der Bewegung für die neue Zoomstufe verteilt, nicht währenddessen', async () => {
    reduziert(false);
    const tick = uhr();
    const paar = [treffer(1, { lat: 47.3, lon: 8.8 }), treffer(2, { lat: 47.3, lon: 8.804 })]; // gut 300 m
    const { svg, container } = await zeige({ treffer: paar });
    const versatz = () => [...container.querySelectorAll('.kf-punkt')].map((p) => Math.hypot(Number(p.getAttribute('data-dx')), Number(p.getAttribute('data-dy'))));
    expect(Math.max(...versatz())).toBeGreaterThan(10); // im Ruhestand ein Haufen
    const unter = projiziere(g, ruhe, 47.3, 8.802);
    for (let i = 0; i < 4; i++) fireEvent.wheel(svg, { deltaY: -300, clientX: unter.x, clientY: unter.y });
    tick(16);
    expect(Math.max(...versatz())).toBeGreaterThan(10); // mitten in der Geste noch nicht neu verteilt
    await waitFor(() => expect(Math.max(...versatz())).toBeLessThan(1)); // danach liegt jede Stelle an ihrem Ort
  });

  it('Auswahl aufheben: zurück zum eigenen Ausschnitt, ausser man hat seither bewegt', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg, rerender } = await zeige();
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    fireEvent.pointerMove(svg, zeiger(1, 440, 330));
    tick(16);
    fireEvent.pointerUp(svg, zeiger(1, 440, 330));
    const mein = letzte();
    const waehlen = (gew: number | null) => rerender(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} gewaehlt={gew} />);
    waehlen(1);
    tick(1);
    tick(1200);
    nahe(letzte(), stellenKamera(g, ZUHAUSE, 21, { lat: 47.3, lon: 8.8 })); // fliegt vom eigenen Ausschnitt zur Stelle
    waehlen(null);
    tick(1);
    tick(1100);
    nahe(letzte(), mein);
    // nochmals wählen, diesmal in der Auswahl bewegen: beim Abwählen bleibt alles, wie es ist
    waehlen(1);
    tick(1);
    tick(1200);
    fireEvent.wheel(svg, { deltaY: -100, clientX: 500, clientY: 350 });
    tick(16);
    const dann = letzte();
    waehlen(null);
    tick(1);
    tick(1500);
    expect(letzte()).toBe(dann);
  });

  it('ohne Kartenbild (kein WebGL) gehen alle Gesten, das Raster füllt die ganze Fläche', async () => {
    reduziert(false);
    const tick = uhr();
    const { container } = render(<KartenFlaeche zuhause={ZUHAUSE} umkreisKm={21} treffer={[stelle]} />);
    const svg = flaeche(container);
    const raster = () => container.querySelector('.kf-raster')!.getAttribute('d')!;
    const senkrecht = () => [...raster().matchAll(/M([-\d.]+) 0V700/g)].map((m) => Number(m[1]));
    const vorher = raster();
    fireEvent.pointerDown(svg, zeiger(1, 500, 350));
    fireEvent.pointerMove(svg, zeiger(1, 537, 350));
    tick(16);
    fireEvent.pointerUp(svg, zeiger(1, 537, 350));
    expect(raster()).not.toBe(vorher);
    const schritt = massstab(verschiebe(ruhe, 37, 0)).px;
    expect(Math.min(...senkrecht())).toBeLessThan(schritt);
    expect(Math.max(...senkrecht())).toBeGreaterThan(1000 - schritt);
    // weit hinaus gezoomt: noch immer die ganze Fläche
    for (let i = 0; i < 4; i++) fireEvent.wheel(svg, { deltaY: 300, clientX: 500, clientY: 350 });
    tick(16);
    expect(Math.max(...senkrecht())).toBeGreaterThan(900);
    expect(Math.min(...senkrecht())).toBeLessThan(140);
  });

  it('der Massstab zeigt bei jedem Zoom die richtige Strecke', async () => {
    reduziert(false);
    const tick = uhr();
    const { svg, container } = await zeige();
    const massstabText = () => container.querySelector('.kf-massstab text')!.textContent;
    const massstabPfad = () => container.querySelector('.kf-massstab path')!.getAttribute('d')!;
    expect(container.querySelector('.kf-massstab')!.hasAttribute('opacity')).toBe(false);
    const m0 = massstab(ruhe);
    expect(massstabText()).toBe(kmText(m0.km));
    expect(massstabPfad()).toBe(`M${-m0.px} -8V0H0V-8`);
    for (let i = 0; i < 3; i++) fireEvent.wheel(svg, { deltaY: -300, clientX: 500, clientY: 350 });
    tick(16);
    const k = letzte();
    const m = massstab(k);
    expect(m.km).toBeLessThan(m0.km);
    expect(massstabText()).toBe(kmText(m.km));
    expect(massstabPfad()).toBe(`M${-m.px} -8V0H0V-8`);
  });
});
