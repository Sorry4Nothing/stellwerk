import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Bewerbung } from '../../api';
import { waehle } from '../../test/auswahl';
import { ToastProvider } from '../../ui';
import BewerbungenSeite from './index';
import { JETZT, bewerbung } from './testdaten';
import { erreichteStationen } from './Zusage';

const uhr = () => JETZT;
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

interface Spiel {
  ziel: Element;
  keyframes: Keyframe[];
  opt: KeyframeAnimationOptions;
  cancel: ReturnType<typeof vi.fn>;
  ende: () => void;
}

let daten: Bewerbung[];
let spiele: Spiel[];

/** jsdom hat weder Web Animations noch ein Layout: beides wird nachgebildet. */
function bewegungAn() {
  spiele = [];
  Object.defineProperty(Element.prototype, 'animate', {
    configurable: true,
    value(this: Element, keyframes: Keyframe[], opt: KeyframeAnimationOptions) {
      let ende!: () => void;
      const finished = new Promise<void>((r) => (ende = r));
      const cancel = vi.fn(() => ende());
      spiele.push({ ziel: this, keyframes, opt, cancel, ende });
      return { cancel, finished, playState: 'running' };
    },
  });
  // Platz einer Karte: Spalte mal 200, Zeile mal 100.
  Object.defineProperty(HTMLElement.prototype, 'offsetLeft', {
    configurable: true,
    get(this: HTMLElement) {
      const s = this.closest('.bw-spalte');
      return s ? [...s.parentElement!.children].indexOf(s) * 200 : 0;
    },
  });
  Object.defineProperty(HTMLElement.prototype, 'offsetTop', {
    configurable: true,
    get(this: HTMLElement) {
      return this.matches('li.bw-karte') ? 50 + [...this.parentElement!.children].indexOf(this) * 100 : 0;
    },
  });
}

function reduziert() {
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('reduce'),
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

function api(opt: { patchFehler?: boolean } = {}) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      const m = /^\/api\/v1\/(applications|jobs\/(\d+))$/.exec(url);
      if (!m) return json(404, { fehler: 'Nicht gefunden' });
      if (m[1] === 'applications') return json(200, daten);
      const b = daten.find((x) => x.id === Number(m[2]));
      if (!b) return json(404, { fehler: 'Nicht gefunden' });
      if (init?.method === 'PATCH') {
        if (opt.patchFehler) return json(500, { fehler: 'Kaputt' });
        Object.assign(b, JSON.parse(String(init.body)) as Partial<Bewerbung>);
      }
      return json(200, { ...b, verlauf: [], dossiers: [] });
    }),
  );
}

function zeige() {
  return render(
    <MemoryRouter>
      <ToastProvider>
        <BewerbungenSeite uhr={uhr} />
      </ToastProvider>
    </MemoryRouter>,
  );
}

const spalte = (name: string) => screen.getByRole('region', { name: new RegExp(`^${name}`) });
const karte = (titel: string) => screen.getByRole('button', { name: titel }).closest('li')!;
const gehoben = () => spiele.filter((s) => s.keyframes.some((k) => String(k.transform).includes('scale(1.05)')));
const zaehlerSprung = () => spiele.filter((s) => s.ziel.classList.contains('bw-anzahl'));
const station = (i: number) => document.querySelector(`[data-station="${i}"]`)!;

beforeEach(() => {
  daten = [
    bewerbung(1, { titel: 'ICT Supporter/-in', firma: 'Seewarte Energie AG' }),
    bewerbung(2, { titel: 'Junior Softwareentwickler/-in', status: 'dossier_bereit', beworben_am: null }),
    bewerbung(3, { titel: 'Full-Stack-Entwickler/-in', firma: 'Kornfeld Logistik AG', status: 'gespraech', antwort_am: '2026-12-17T12:00:00Z', gespraech_am: '2026-12-28T13:00:00Z' }),
    bewerbung(4, { titel: 'IT-Allrounder/-in', firma: 'Marchwerk AG', status: 'absage', antwort_am: '2026-12-19T12:00:00Z' }),
    bewerbung(5, { titel: 'IT-Support/-in', firma: 'Birkenau Handels AG', beworben_am: '2026-12-20T12:00:00Z' }), // steht unter Karte 1
  ];
  api();
  bewegungAn();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  delete (Element.prototype as { animate?: unknown }).animate;
  delete (HTMLElement.prototype as { offsetLeft?: unknown }).offsetLeft;
  delete (HTMLElement.prototype as { offsetTop?: unknown }).offsetTop;
});

describe('Karte verschieben', () => {
  it('hebt die Karte ab, gleitet sie an den Platz, lässt die anderen nachrücken und lässt die Zähler orange springen', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als Gespräch markieren: ICT Supporter/ }));
    await waitFor(() => expect(within(spalte('Gespräch')).getByRole('button', { name: 'ICT Supporter/-in' })).toBeInTheDocument());

    const heben = gehoben();
    expect(heben).toHaveLength(1);
    expect(heben[0]!.ziel).toBe(karte('ICT Supporter/-in'));
    expect(heben[0]!.opt.duration).toBe(550); // abheben 0,2 s + gleiten 0,35 s
    expect(heben[0]!.keyframes[1]).toMatchObject({ transform: expect.stringContaining('rotate(-1.5deg)'), offset: 200 / 550 });
    // Die Karte unter der abgehobenen rückt nach oben, die in «Gespräch» macht Platz; beide ohne Anheben.
    const nachrueck = spiele.filter((s) => s.opt.duration === 380);
    expect(nachrueck.map((s) => s.ziel)).toEqual([karte('IT-Support/-in'), karte('Full-Stack-Entwickler/-in')]);
    expect(nachrueck[0]!.keyframes[0]).toMatchObject({ transform: 'translate(0px, 100px)' });
    // Beide betroffenen Spalten: Zähler springen (nicht hochzählen: der Text ist sofort der neue).
    expect(zaehlerSprung()).toHaveLength(2);
    expect(zaehlerSprung()[0]!.keyframes[0]).toMatchObject({ transform: 'translateY(-8px)', color: 'var(--akzent-text)' });
    expect(within(spalte('Gespräch')).getByLabelText('2 Stellen')).toHaveTextContent('2');
  });

  it('bewegt sich auch beim Statuswechsel über das Menü im Seitenpanel', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary');
    await waehle(user, 'Status ändern', 'Dossier bereit', within(panel));
    await waitFor(() => expect(gehoben()).toHaveLength(1));
  });

  it('lässt beim stillen Nachladen alles stehen, auch wenn sich ein Status geändert hat', async () => {
    zeige();
    await screen.findByRole('button', { name: 'ICT Supporter/-in' });
    daten[0]!.status = 'gespraech'; // von aussen geändert
    vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 120_000 });
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    vi.useRealTimers();
    await waitFor(() => expect(within(spalte('Gespräch')).getByRole('button', { name: 'ICT Supporter/-in' })).toBeInTheDocument());
    expect(spiele.filter((s) => !s.ziel.closest('.bw-zusage'))).toHaveLength(0);
  });

  it('gleitet die Karte zurück und meldet es, wenn das Speichern scheitert; der Status bleibt', async () => {
    api({ patchFehler: true });
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    expect(await screen.findByText(/konnte nicht verschoben werden\. Kaputt/)).toBeInTheDocument();
    expect(within(spalte('Dossier bereit')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument();
    expect(daten[1]!.status).toBe('dossier_bereit');
    // einmal hin, einmal zurück
    await waitFor(() => expect(gehoben()).toHaveLength(2));
    expect(gehoben()[0]!.ziel).not.toBe(gehoben()[1]!.ziel); // jedes Mal eine frische Karte in der anderen Spalte
    expect(screen.queryByRole('status', { name: /Zusage/ })).not.toBeInTheDocument();
  });

  it('zeigt bei «Bewegung reduzieren» den Endzustand sofort, ohne Animation', async () => {
    reduziert();
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als beworben markieren/ }));
    await waitFor(() => expect(within(spalte('Beworben')).getByRole('button', { name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument());
    expect(spiele).toHaveLength(0);
    expect(karte('Junior Softwareentwickler/-in').style.zIndex).toBe('');
  });
});

describe('Zusage', () => {
  const zusageSetzen = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(await screen.findByRole('button', { name: /^Als Zusage markieren/ }));
    return screen.findByText('Zusage eingetragen');
  };

  it('läuft einmal beim Setzen: Meldung sofort, Linie fährt, nur erreichte Stationen leuchten', async () => {
    const user = userEvent.setup();
    zeige();
    expect(screen.queryByText('Zusage eingetragen')).not.toBeInTheDocument();
    expect(spiele).toHaveLength(0);
    const text = await zusageSetzen(user);
    expect(text.closest('[role="status"]')).toHaveTextContent('Full-Stack-Entwickler/-in bei Kornfeld Logistik AG');
    expect(daten[2]!.status).toBe('zusage'); // erst nach dem Speichern
    const linie = spiele.find((s) => s.ziel.classList.contains('bw-zusage-linie'))!;
    expect(linie.opt).toMatchObject({ duration: 2300 });
    // Stationen leuchten nacheinander auf: je später auf der Strecke, desto später.
    const delays = [0, 1, 2, 3].map((i) => spiele.find((s) => s.ziel === station(i))!.opt.delay as number);
    expect(delays[0]).toBe(0);
    expect(delays[1]).toBeGreaterThan(delays[0]!);
    expect(delays[2]).toBeGreaterThan(delays[1]!);
    expect(delays[3]).toBe(2300);
    expect(spiele.some((s) => s.ziel.classList.contains('bw-zusage-puls'))).toBe(true);
    for (let i = 0; i < 4; i++) expect(station(i)).toHaveAttribute('data-erreicht');
  });

  it('blockiert keine Eingabe: Klicks gehen durch und überspringen nur', async () => {
    const user = userEvent.setup();
    zeige();
    await zusageSetzen(user);
    const card = document.querySelector('.bw-zusage-karte')!;
    expect(card).toHaveAttribute('data-phase', 'fahrt');
    await user.click(screen.getByRole('button', { name: 'ICT Supporter/-in' })); // Eingabe dahinter geht
    expect(await screen.findByRole('complementary')).toBeInTheDocument();
    await waitFor(() => expect(card).toHaveAttribute('data-phase', 'steht'));
  });

  it('Escape überspringt: alles abgebrochen, Endzustand steht, Panel bleibt; ein zweites Escape schliesst die Meldung', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    const panel = await screen.findByRole('complementary');
    await waehle(user, 'Status ändern', 'Zusage', within(panel));
    await screen.findByText('Zusage eingetragen');
    const laufend = spiele.filter((s) => s.ziel.closest('.bw-zusage'));
    expect(laufend.length).toBeGreaterThan(3);

    await user.keyboard('{Escape}');
    laufend.forEach((s) => expect(s.cancel).toHaveBeenCalled());
    expect(screen.getByRole('complementary')).toBeInTheDocument(); // erstes Escape gehört der Meldung
    // Karte 1 war nur «Beworben»: Antwort und Gespräch bleiben grau, auch im Endzustand.
    expect(station(0)).toHaveAttribute('data-erreicht');
    expect(station(1)).not.toHaveAttribute('data-erreicht');
    expect(station(2)).not.toHaveAttribute('data-erreicht');
    expect(station(3)).toHaveAttribute('data-erreicht');

    await user.keyboard('{Escape}');
    const raus = spiele.at(-1)!; // Austritt: weich los, schnell weg
    expect(raus.opt).toMatchObject({ easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'forwards' });
    act(() => raus.ende());
    await waitFor(() => expect(screen.queryByText('Zusage eingetragen')).not.toBeInTheDocument());
  });

  it('lässt unerreichte Stationen auch während der Fahrt unberührt', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: 'ICT Supporter/-in' }));
    await waehle(user, 'Status ändern', 'Zusage', within(await screen.findByRole('complementary')));
    await screen.findByText('Zusage eingetragen');
    expect(spiele.some((s) => s.ziel === station(1) || s.ziel === station(2))).toBe(false);
    expect(spiele.some((s) => s.ziel === station(0)) && spiele.some((s) => s.ziel === station(3))).toBe(true);
  });

  it('ein Klick irgendwo überspringt, ohne die Eingabe zu fressen', async () => {
    const user = userEvent.setup();
    zeige();
    await zusageSetzen(user);
    const knopf = screen.getByRole('button', { name: 'ICT Supporter/-in' });
    const druck = vi.fn();
    knopf.addEventListener('pointerdown', druck);
    await user.click(knopf);
    expect(druck).toHaveBeenCalled();
    expect(spiele.filter((s) => s.ziel.closest('.bw-zusage')).every((s) => s.cancel.mock.calls.length > 0)).toBe(true);
  });

  it('bei «Bewegung reduzieren» steht der Endzustand sofort, ohne Animation', async () => {
    reduziert();
    const user = userEvent.setup();
    zeige();
    await zusageSetzen(user);
    expect(spiele).toHaveLength(0);
    for (let i = 0; i < 4; i++) expect(station(i)).toHaveAttribute('data-erreicht');
    await waitFor(() => expect(document.querySelector('.bw-zusage-karte')).toHaveAttribute('data-phase', 'steht'));
  });

  it('läuft nie beim Laden: weder bei bestehender Zusage noch beim stillen Nachladen', async () => {
    daten.push(bewerbung(9, { titel: 'Support-Mitarbeiter/-in', firma: 'Birkenau Handels AG', status: 'zusage' }));
    zeige();
    await screen.findByRole('button', { name: 'Support-Mitarbeiter/-in' });
    daten[0]!.status = 'zusage'; // von aussen gesetzt
    vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 120_000 });
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    vi.useRealTimers();
    await waitFor(() => expect(within(spalte('Entschieden')).getByRole('button', { name: 'ICT Supporter/-in' })).toBeInTheDocument());
    expect(screen.queryByText('Zusage eingetragen')).not.toBeInTheDocument();
    expect(spiele).toHaveLength(0);
  });

  it('läuft nicht, wenn das Speichern scheitert', async () => {
    api({ patchFehler: true });
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als Zusage markieren/ }));
    await screen.findByText(/konnte nicht verschoben werden/);
    expect(screen.queryByText('Zusage eingetragen')).not.toBeInTheDocument();
    expect(daten[2]!.status).toBe('gespraech');
  });

  it('meldet bei anderen Status keine Zusage', async () => {
    const user = userEvent.setup();
    zeige();
    await user.click(await screen.findByRole('button', { name: /^Als Gespräch markieren: ICT Supporter/ }));
    await screen.findByText(/ist jetzt bei «Gespräch»/);
    expect(screen.queryByText('Zusage eingetragen')).not.toBeInTheDocument();
  });
});

describe('erreichteStationen', () => {
  it('zählt nur, was die Bewerbung durchlaufen hat', () => {
    const b = bewerbung(1, { beworben_am: '2026-12-10T12:00:00Z' });
    expect(erreichteStationen(b, 'beworben')).toEqual([true, false, false, true]);
    expect(erreichteStationen(bewerbung(1, { antwort_am: '2026-12-12T12:00:00Z' }), 'antwort')).toEqual([true, true, false, true]);
    expect(erreichteStationen(b, 'gespraech')).toEqual([true, true, true, true]);
    expect(erreichteStationen(bewerbung(1, { beworben_am: null }), 'dossier_bereit')).toEqual([false, false, false, true]);
  });
});
