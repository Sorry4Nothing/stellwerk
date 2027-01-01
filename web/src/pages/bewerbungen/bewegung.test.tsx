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

/** jsdom hat keine Web Animations: sie werden nachgebildet. */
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

const station = (i: number) => document.querySelector(`[data-station="${i}"]`)!;

beforeEach(() => {
  daten = [
    bewerbung(1, { titel: 'ICT Supporter/-in', firma: 'Seewarte Energie AG' }),
    bewerbung(2, { titel: 'Junior Softwareentwickler/-in', status: 'dossier_bereit', beworben_am: null }),
    bewerbung(3, { titel: 'Full-Stack-Entwickler/-in', firma: 'Kornfeld Logistik AG', status: 'gespraech', antwort_am: '2026-12-17T12:00:00Z', gespraech_am: '2026-12-28T13:00:00Z' }),
    bewerbung(4, { titel: 'IT-Allrounder/-in', firma: 'Marchwerk AG', status: 'absage', antwort_am: '2026-12-19T12:00:00Z' }),
    bewerbung(5, { titel: 'IT-Support/-in', firma: 'Birkenau Handels AG', beworben_am: '2026-12-20T12:00:00Z' }),
  ];
  api();
  bewegungAn();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  delete (Element.prototype as { animate?: unknown }).animate;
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
    await waitFor(() => expect(screen.getByRole('button', { name: /^Zusage 2/ })).toBeInTheDocument());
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
