import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Component, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiFehler } from '../api/client';
import { ErrorBoundary } from '../shell/ErrorBoundary';
import { animateSpion, reduziert } from '../test/bewegung';
import { StartPruefung } from '../shell/StartPruefung';
import {
  FEHLERARTEN,
  FehlerAnsicht,
  FehlerZustand,
  Fehlerseite,
  artAusStatus,
  fehlerArt,
  fehlerMeldung,
  type FehlerArt,
} from './index';

const offline = (aus: boolean) => vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(!aus);
const antwort = (status: number) => new Response('{}', { status });

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('Zuordnung Status zu Fehlerseite', () => {
  it.each([
    [403, '403'],
    [503, '503'],
    [502, '504'],
    [504, '504'],
    [507, '507'],
    [500, '500'],
    [501, '500'],
    [599, '500'],
    [400, undefined],
    [401, undefined],
    [404, undefined],
    [422, undefined],
  ])('Status %i ergibt %s', (status, art) => {
    expect(artAusStatus(status)).toBe(art);
    expect(fehlerArt(new ApiFehler(status, 'x'))).toBe(art);
  });

  it('keine Antwort ohne Netz: «kein Netz»; mit Netz: keine eigene Seite (Server oder Leitung unklar)', () => {
    expect(fehlerArt(new ApiFehler(0, 'x'), false)).toBe('keinNetz');
    expect(fehlerArt(new ApiFehler(0, 'x'), true)).toBeUndefined();
  });

  it('liest navigator.onLine, wenn nichts angegeben ist', () => {
    offline(true);
    expect(fehlerArt(new ApiFehler(0, 'x'))).toBe('keinNetz');
  });

  it('andere Fehler (kein ApiFehler) haben keine Seite', () => {
    expect(fehlerArt(new Error('x'))).toBeUndefined();
    expect(fehlerArt(undefined)).toBeUndefined();
  });

  it('fehlerMeldung: sagt bei 403, 503, 504, 507 was hilft, sonst Text der API', () => {
    expect(fehlerMeldung(new ApiFehler(507, 'Fehler 507'))).toBe(FEHLERARTEN['507'].kurz);
    expect(fehlerMeldung(new ApiFehler(503, 'x'))).toContain('Warte kurz');
    expect(fehlerMeldung(new ApiFehler(403, 'x'))).toContain('Tailscale');
    expect(fehlerMeldung(new ApiFehler(504, 'x'))).toContain('Homelab');
    expect(fehlerMeldung(new ApiFehler(422, 'Titel fehlt'))).toBe('Titel fehlt');
    expect(fehlerMeldung(new ApiFehler(500, 'Interner Fehler'))).toBe('Interner Fehler');
    expect(fehlerMeldung(new ApiFehler(0, 'x'), 'Eigener Standard')).toBe('Eigener Standard');
    expect(fehlerMeldung(new ApiFehler(0, 'x'))).toContain('Es ist nichts verloren');
    offline(true);
    expect(fehlerMeldung(new ApiFehler(0, 'x'))).toContain('kein Netz');
  });
});

const ARTEN = Object.keys(FEHLERARTEN) as FehlerArt[];
const MIT_CODE: FehlerArt[] = ['403', '500', '503', '504', '507'];

describe('jede Fehlerseite', () => {
  it.each(ARTEN)('%s: Titel, Text, Knopf, Rolle und Fokus auf der Überschrift', (art) => {
    const a = FEHLERARTEN[art];
    render(<FehlerAnsicht art={art} onNochmals={() => {}} />);
    const titel = screen.getByRole('heading', { level: 1, name: a.titel });
    expect(titel).toHaveFocus();
    expect(screen.getByRole(a.rolle)).toHaveTextContent(a.text);
    expect(screen.getByRole('button', { name: a.knopf })).toBeInTheDocument();
    expect(document.title).toBe(`${a.titel} · Stellwerk`);
  });

  it.each(ARTEN)('%s: Code nur bei HTTP-Fehlern', (art) => {
    render(<FehlerAnsicht art={art} />);
    if (MIT_CODE.includes(art)) expect(screen.getByText(art)).toBeInTheDocument();
    else expect(document.querySelector('.fehlerseite-code')).toBeNull();
  });

  it.each(ARTEN)('%s: Text ohne Interna (Pfade, IP-Adressen, Stacktraces)', (art) => {
    const a = FEHLERARTEN[art];
    for (const t of [a.titel, a.text, a.kurz]) {
      expect(t).not.toMatch(/[A-Za-z]:\\|\/[a-z]+\/|\d+\.\d+\.\d+\.\d+|at \w+\(|Exception/);
    }
  });

  it('Zustände, die von selbst weitergehen, sind «status», Fehler «alert»', () => {
    expect(ARTEN.filter((a) => FEHLERARTEN[a].rolle === 'status').sort()).toEqual(['503', 'keinNetz', 'start']);
  });

  it('der Knopf ruft onNochmals auf', async () => {
    const nochmals = vi.fn();
    render(<FehlerAnsicht art="504" onNochmals={nochmals} />);
    await userEvent.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(nochmals).toHaveBeenCalledOnce();
  });

  it('eingebettet: Überschrift als h2, Tab-Titel bleibt der der Seite', () => {
    document.title = 'Stellen · Stellwerk';
    render(<FehlerAnsicht art="507" eingebettet />);
    expect(screen.getByRole('heading', { level: 2, name: 'Der Speicher ist voll' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { level: 1 })).toBeNull();
    expect(document.title).toBe('Stellen · Stellwerk');
  });

  it.each(['ende', 'ring', 'pfeil', 'bruch', 'voll', 'gesperrt', 'aktualisierung', 'antwortetNicht', 'keinNetz', 'start'] as const)(
    'Gleis «%s» wird gezeichnet und ist für Screenreader versteckt',
    (gleis) => {
      const { container } = render(<Fehlerseite titel="T" gleis={gleis} />);
      const svg = container.querySelector('svg.gleis');
      expect(svg).toHaveAttribute('aria-hidden', 'true');
      expect(svg!.querySelectorAll('path, circle').length).toBeGreaterThan(1);
    },
  );

  it('403, 503, 504 und «kein Netz» haben gepunktete Fortsetzung, 507 und 500 nicht', () => {
    const punkte = (art: FehlerArt) => {
      const { container, unmount } = render(<FehlerAnsicht art={art} />);
      const n = container.querySelectorAll('.gleis-punkte').length;
      unmount();
      return n;
    };
    expect(punkte('403')).toBe(1);
    expect(punkte('503')).toBe(1);
    expect(punkte('504')).toBe(1);
    expect(punkte('keinNetz')).toBe(1);
    expect(punkte('507')).toBe(0);
    expect(punkte('500')).toBe(0);
  });
});

describe('von selbst weiter', () => {
  it('kein Netz: sobald das Netz zurück ist, wird neu geladen', () => {
    const nochmals = vi.fn();
    render(<FehlerAnsicht art="keinNetz" onNochmals={nochmals} />);
    expect(nochmals).not.toHaveBeenCalled();
    act(() => {
      window.dispatchEvent(new Event('online'));
    });
    expect(nochmals).toHaveBeenCalledOnce();
  });

  it('kein Netz: nach dem Verlassen der Seite hört es nicht mehr zu', () => {
    const nochmals = vi.fn();
    const { unmount } = render(<FehlerAnsicht art="keinNetz" onNochmals={nochmals} />);
    unmount();
    window.dispatchEvent(new Event('online'));
    expect(nochmals).not.toHaveBeenCalled();
  });

  it('503: fragt /health ab und lädt neu, sobald der Server bereit ist', async () => {
    vi.useFakeTimers();
    const nochmals = vi.fn();
    fetchMock.mockResolvedValueOnce(antwort(503)).mockResolvedValue(antwort(200));
    render(<FehlerAnsicht art="503" onNochmals={nochmals} />);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(fetchMock).toHaveBeenCalledWith('/health', expect.anything());
    expect(nochmals).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(nochmals).toHaveBeenCalledOnce();
  });

  it('503 ohne onNochmals und 504, 403, 500, 507 fragen nichts ab', async () => {
    vi.useFakeTimers();
    for (const art of ['503', '504', '403', '500', '507'] as const) {
      render(<FehlerAnsicht art={art} onNochmals={art === '503' ? undefined : () => {}} />);
    }
    await act(() => vi.advanceTimersByTimeAsync(20000));
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe('FehlerZustand', () => {
  it.each([
    [403, 'Nur zuhause erreichbar'],
    [503, 'Stellwerk wird aktualisiert'],
    [504, 'Der Server antwortet nicht'],
    [507, 'Der Speicher ist voll'],
  ])('ganzeSeite: Status %i zeigt die Fehlerseite', (status, titel) => {
    render(<FehlerZustand titel="Stellen nicht geladen" fehler={new ApiFehler(status, 'x')} ganzeSeite onNochmals={() => {}} />);
    expect(screen.getByRole('heading', { name: titel })).toBeInTheDocument();
    expect(screen.queryByText('Stellen nicht geladen')).toBeNull();
  });

  it('ganzeSeite ohne Netz: «kein Netz»', () => {
    offline(true);
    render(<FehlerZustand titel="Stellen nicht geladen" fehler={new ApiFehler(0, 'x')} ganzeSeite />);
    expect(screen.getByRole('heading', { name: 'Dein Computer hat kein Netz' })).toBeInTheDocument();
  });

  it('ohne ganzeSeite: Karte mit dem Titel der Seite und dem Hilfetext', () => {
    render(<FehlerZustand titel="Läufe nicht geladen" fehler={new ApiFehler(507, 'x')} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Läufe nicht geladen');
    expect(screen.getByRole('alert')).toHaveTextContent('Schaff auf dem Server Platz');
  });

  it('500 und Fehler mit Netz bleiben Karte mit Text der API oder Standardtext', () => {
    const { rerender } = render(<FehlerZustand titel="T" fehler={new ApiFehler(500, 'Interner Fehler')} ganzeSeite />);
    expect(screen.getByRole('alert')).toHaveTextContent('Interner Fehler');
    rerender(<FehlerZustand titel="T" fehler={new ApiFehler(0, 'x')} ganzeSeite />);
    expect(screen.getByRole('alert')).toHaveTextContent('Der Server hat nicht geantwortet. Es ist nichts verloren.');
  });

  it('lädt ohne Netz von selbst neu, sobald es zurück ist', () => {
    offline(true);
    const nochmals = vi.fn();
    render(<FehlerZustand titel="T" fehler={new ApiFehler(0, 'x')} ganzeSeite onNochmals={nochmals} />);
    act(() => {
      window.dispatchEvent(new Event('online'));
    });
    expect(nochmals).toHaveBeenCalledOnce();
  });
});

describe('500: Darstellungsfehler', () => {
  class Bombe extends Component<{ children?: ReactNode }> {
    render(): ReactNode {
      throw new Error('geheimer Pfad C:\\daten\\profil.md');
    }
  }

  it('zeigt die 500er-Seite ohne den Fehlertext', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    render(
      <ErrorBoundary>
        <Bombe />
      </ErrorBoundary>,
    );
    expect(screen.getByRole('heading', { name: 'Da ist etwas kaputtgegangen' })).toHaveFocus();
    expect(screen.getByRole('alert')).toHaveTextContent('Deine Daten sind gespeichert');
    expect(screen.queryByText(/geheimer Pfad/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Neu laden' })).toBeInTheDocument();
  });
});

describe('Start', () => {
  const zeige = () =>
    render(
      <MemoryRouter>
        <StartPruefung>
          <p>Die App</p>
        </StartPruefung>
      </MemoryRouter>,
    );

  it('Server bereit: die App erscheint, kein Fehler', async () => {
    fetchMock.mockResolvedValue(antwort(200));
    zeige();
    expect(await screen.findByText('Die App')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith('/health', expect.anything());
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('/health 503: «Stellwerk startet», mit Wiederholen geht es weiter', async () => {
    fetchMock.mockResolvedValueOnce(antwort(503)).mockResolvedValue(antwort(200));
    zeige();
    expect(await screen.findByRole('heading', { name: 'Stellwerk startet' })).toBeInTheDocument();
    expect(screen.queryByText('Die App')).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByText('Die App')).toBeInTheDocument();
  });

  it('/health 503: geht von selbst weiter, sobald der Server bereit ist', async () => {
    vi.useFakeTimers();
    fetchMock.mockResolvedValueOnce(antwort(503)).mockResolvedValue(antwort(200));
    zeige();
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(screen.getByRole('heading', { name: 'Stellwerk startet' })).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(5000)); // Abfrage der Seite, Server bereit
    await act(() => vi.advanceTimersByTimeAsync(0)); // erneute Prüfung des Starts
    expect(screen.getByText('Die App')).toBeInTheDocument();
  });

  it('keine Antwort mit Netz: «Der Server antwortet nicht»', async () => {
    fetchMock.mockRejectedValue(new TypeError('x'));
    zeige();
    expect(await screen.findByRole('heading', { name: 'Der Server antwortet nicht' })).toBeInTheDocument();
  });

  it('keine Antwort ohne Netz: «kein Netz», danach von selbst weiter', async () => {
    offline(true);
    fetchMock.mockRejectedValueOnce(new TypeError('x')).mockResolvedValue(antwort(200));
    zeige();
    expect(await screen.findByRole('heading', { name: 'Dein Computer hat kein Netz' })).toBeInTheDocument();
    await act(async () => {}); // der Lauscher hängt erst nach den Effekten
    act(() => {
      window.dispatchEvent(new Event('online'));
    });
    expect(await screen.findByText('Die App', {}, { timeout: 4000 })).toBeInTheDocument();
  });

  it('/health 403: «Nur zuhause erreichbar»', async () => {
    fetchMock.mockResolvedValue(antwort(403));
    zeige();
    expect(await screen.findByRole('heading', { name: 'Nur zuhause erreichbar' })).toBeInTheDocument();
  });

  it('/health 404 (altes Image ohne /health): die App startet trotzdem', async () => {
    fetchMock.mockResolvedValue(antwort(404));
    zeige();
    expect(await screen.findByText('Die App')).toBeInTheDocument();
  });
});

describe('Fehlerseite: Bewegung', () => {
  let a: ReturnType<typeof animateSpion>;
  beforeEach(() => {
    reduziert(false);
    a = animateSpion();
    // jsdom kann weder Pfade messen noch Boxen: ein 4000 langes Hauptgleis, ein 1000 breites Bild bei Höhe 264.
    Object.defineProperty(SVGElement.prototype, 'getTotalLength', {
      configurable: true,
      value(this: SVGElement) {
        return this.getAttribute('d')?.includes('H4000') ? 4000 : 120;
      },
    });
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({ width: 1000, height: 264 } as DOMRect);
  });
  afterEach(() => {
    a.entfernen();
    // @ts-expect-error nur im Test definiert
    delete SVGElement.prototype.getTotalLength;
  });

  const aufrufe = () => a.spion.mock.calls.map(([k, o]) => ({ k, o: o as KeyframeAnimationOptions }));
  const zeichnen = () => aufrufe().filter(({ k }) => 'strokeDashoffset' in k[0]!);
  const enden = () => aufrufe().filter(({ k }) => 'opacity' in k[0]!);

  it('zeichnet die Strecke in 1,1 s, bis zum Bildrand, und setzt danach den Prellbock', () => {
    const { container } = render(<Fehlerseite code="404" titel="Weg" gleis="ende" aktionen={<button type="button">Zurück</button>} />);
    // Hauptgleis (4000 lang, sichtbar bis 800) und Abzweig (120)
    expect(zeichnen().map(({ k }) => [k[0]!.strokeDashoffset, k[1]!.strokeDashoffset])).toEqual([
      [4000, 3200],
      [120, 0],
    ]);
    expect(zeichnen().every(({ o }) => o.duration === 1100)).toBe(true);
    // Der senkrechte Strich am Ende des Abzweigs kommt nach 880 ms, 260 ms lang
    expect(enden()).toHaveLength(1);
    expect(enden()[0]!.o).toMatchObject({ delay: 880, duration: 260, fill: 'backwards' });
    expect(container.querySelector('.gleis-ende')).toHaveAttribute('d', 'M560 30V90');
  });

  it('hält weder Text noch Knöpfe auf', () => {
    render(<Fehlerseite code="404" titel="Weg" text="Hier geht es nicht weiter." aktionen={<button type="button">Zurück</button>} />);
    expect(screen.getByRole('heading', { name: 'Weg' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Zurück' })).toBeEnabled();
  });

  it.each(Object.keys(FEHLERARTEN).map((k) => [k, FEHLERARTEN[k as FehlerArt].gleis] as const))('Seite %s (%s) zeichnet eine Strecke', (_, gleis) => {
    render(<Fehlerseite titel="x" gleis={gleis} />);
    expect(zeichnen().length).toBeGreaterThan(0);
  });

  it.each(['ende', 'ring', 'voll', 'gesperrt', 'aktualisierung', 'antwortetNicht', 'keinNetz'] as const)('Gleis %s hat ein Ende, das nachkommt', (gleis) => {
    render(<Fehlerseite titel="x" gleis={gleis} />);
    expect(enden().length).toBeGreaterThan(0);
  });

  it('bewegt bei «Bewegung reduzieren» nichts: die Zeichnung steht fertig da', () => {
    reduziert(true);
    const { container } = render(<Fehlerseite titel="Weg" gleis="ende" />);
    expect(a.spion).not.toHaveBeenCalled();
    expect(container.querySelector('svg')).not.toHaveClass('gleis-zeichnet');
    expect(container.querySelectorAll('.gleis path')).toHaveLength(3);
  });

  it('rechnet die Strichbreite während der Bewegung um und bricht beim Verlassen ab', () => {
    const { container, unmount } = render(<Fehlerseite titel="Weg" gleis="ende" />);
    const svg = container.querySelector('svg')!;
    expect(svg).toHaveClass('gleis-zeichnet');
    expect(svg.style.getPropertyValue('--gleis-skala')).toBe('1.25'); // 1000 / 800
    unmount();
    expect(a.abgebrochen()).toBe(a.spion.mock.calls.length);
  });

  it('zeichnet nicht neu, wenn sich nur der Text ändert', () => {
    const { rerender } = render(<Fehlerseite titel="Weg" gleis="ende" />);
    const n = a.spion.mock.calls.length;
    rerender(<Fehlerseite titel="Anderer Titel" gleis="ende" />);
    expect(a.spion.mock.calls.length).toBe(n);
  });
});
