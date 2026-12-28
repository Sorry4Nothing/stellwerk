import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../../api';
import StelleDetail from './Detail';
import StellenSeite from './index';
import { waehle } from '../../test/auswahl';
import { SAMMLUNG, STAND, detail, json, stelle, stellenServer, zeige, type Aufruf } from './testdaten';
import { merken } from './useStellen';

afterEach(() => {
  merken(null);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const routen = { '/stellen': <StellenSeite />, '/stellen/:id': <p>Detailseite</p> };
const zeilen = () => [...document.querySelectorAll('.stellen-zeile-titel')].map((e) => e.textContent);
const ort = () => screen.getByTestId('ort');
const reiter = (name: RegExp) => within(screen.getByRole('navigation', { name: 'Ansicht der Stellen' })).getByRole('link', { name });
const listenAufrufe = (aufrufe: Aufruf[]) => aufrufe.filter((a) => a.pfad.startsWith('/jobs?')).map((a) => new URLSearchParams(a.pfad.split('?')[1]));
/** `n` bewertete Stellen, die erste mit dem höchsten Match. */
const viele = (n: number): Job[] => Array.from({ length: n }, (_, i) => stelle({ id: i + 1, titel: `Stelle ${i + 1}`, match: 100 - i / 10 }));

describe('Stellenliste', () => {
  it('zeigt erst einen Platzhalter, dann nur bewertete offene Stellen, höchster Match zuerst', async () => {
    const s = stellenServer(SAMMLUNG);
    zeige(routen, '/stellen');
    expect(screen.getAllByText('Wird geladen').length).toBeGreaterThan(0);
    expect(await screen.findByText('2 Stellen')).toBeInTheDocument();
    expect(zeilen()).toEqual(['Junior Softwareentwickler/-in', 'Software Engineer .NET']);
    expect(Object.fromEntries(listenAufrufe(s.aufrufe)[0]!)).toEqual({
      status: 'gefunden,dossier_bereit', ohne_aus: '1', offen: '1', bewertet: 'ja', sortierung: 'match', limit: '50', offset: '0',
    });
  });

  it('sagt bei jeder Stelle ohne Text, ob er gesucht wird, auch wenn sie schon einen Match hat', async () => {
    stellenServer([stelle({ id: 1, text: '', text_suche: 'laeuft' }), stelle({ id: 2, titel: 'Support', text: '', text_suche: 'nicht_gefunden', match: null })]);
    zeige(routen, '/stellen');
    expect(await screen.findByText('Text wird gesucht')).toBeInTheDocument();
    await userEvent.setup().click(reiter(/Noch nicht bewertet/));
    expect(await screen.findByText('Kein Text gefunden')).toBeInTheDocument();
  });

  it('kennzeichnet Vermittler, Abgelaufene und Aussortierte mit Worten', async () => {
    stellenServer(SAMMLUNG);
    zeige(routen, '/stellen?status=alle&aussortierte=1&abgelaufene=1');
    expect(await screen.findByText('5 Stellen')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Software Engineer/ })).getByText('Personalvermittler')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /IT-Allrounder/ })).getByText('Abgelaufen')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Web-Entwickler/ })).getByText('Aussortiert')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /ICT-Techniker/ })).getByText('Beworben')).toBeInTheDocument();
  });

  it('nennt die Quelle einer Stelle', async () => {
    stellenServer([{ ...stelle({ id: 1 }), quellen: [{ name: 'Tannrain Software GmbH', art: 'firma' }, { name: 'Beispielportal', art: 'portal' }] } as Job]);
    zeige(routen, '/stellen');
    expect(await screen.findByText('Quellen: Firmenseite, Beispielportal')).toBeInTheDocument();
  });

  it('zeigt den Vorbehalt mit Grund, der Filter geht an den Server', async () => {
    const s = stellenServer([
      stelle({ id: 1, titel: 'Systemtechniker/-in', match: 80 }),
      stelle({ id: 2, titel: 'Cloud Solution Engineer', match: 75, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
    ]);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('2 Stellen');
    expect(within(screen.getByRole('link', { name: /Cloud Solution/ })).getByText('Vorbehalt: IT, aber kein Stichwort')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));
    await waehle(nutzer, 'Vorbehalt', 'Nur mit Vorbehalt');
    await waitFor(() => expect(zeilen()).toEqual(['Cloud Solution Engineer']));
    expect(ort()).toHaveTextContent('vorbehalt=nur');
    await waehle(nutzer, 'Vorbehalt', 'Ausblenden');
    await waitFor(() => expect(zeilen()).toEqual(['Systemtechniker/-in']));
    expect(listenAufrufe(s.aufrufe).at(-1)!.get('vorbehalt')).toBe('ohne');
  });

  it('die Suche wartet beim Tippen kurz und fragt dann einmal', async () => {
    const s = stellenServer(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('2 Stellen');
    await nutzer.type(screen.getByRole('searchbox', { name: 'Suche' }), 'rietwerk');
    expect(ort()).toHaveTextContent('/stellen?q=rietwerk');
    expect(await screen.findByText('1 Stelle')).toBeInTheDocument();
    expect(zeilen()).toEqual(['Software Engineer .NET']);
    const suchen = listenAufrufe(s.aufrufe).map((p) => p.get('suche')).filter(Boolean);
    expect(suchen.at(-1)).toBe('rietwerk');
    expect(suchen.length).toBeLessThan('rietwerk'.length);
  });

  it('bricht eine überholte Anfrage ab: ihre späte Antwort ändert nichts', async () => {
    let spaet: ((r: Response) => void) | undefined;
    stellenServer(SAMMLUNG, {
      vor: (a) => (a.pfad.startsWith('/jobs?') && a.pfad.includes('min_match=80') ? new Promise<Response>((ok) => (spaet = ok)) : undefined),
    });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('2 Stellen');
    await waehle(nutzer, 'Match', 'ab 80 %');
    await waehle(nutzer, 'Match', 'ab 50 %');
    await screen.findByText('2 Stellen');
    await act(async () => spaet!(json(200, [stelle({ id: 99, titel: 'Zu spät' })], { 'X-Gesamt': '1' })));
    expect(zeilen()).not.toContain('Zu spät');
  });

  it('schickt Match, Vermittler, Firma, Pensum, Status, Sortierung, Aussortierte und Abgelaufene an den Server', async () => {
    const s = stellenServer(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('2 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));
    await waehle(nutzer, 'Match', 'ab 50 %');
    await waehle(nutzer, 'Vermittler', 'Von Vermittlern');
    // Firmen kommen aus den Zahlen: auch solche, die gerade nicht in der Liste stehen
    await waehle(nutzer, 'Firma', 'Gemeinde Seematt');
    await waehle(nutzer, 'Pensum', 'ab 80 %');
    await waehle(nutzer, 'Status', 'Alle');
    await waehle(nutzer, 'Sortieren nach', 'Titel A bis Z');
    await nutzer.click(screen.getByRole('checkbox', { name: 'Abgelaufene zeigen' }));
    await nutzer.click(screen.getByRole('checkbox', { name: 'Aussortierte zeigen' }));
    expect(Object.fromEntries(listenAufrufe(s.aufrufe).at(-1)!)).toEqual({
      min_match: '50', vermittler: 'ja', firma: 'Gemeinde Seematt', pensum: '80', sortierung: 'titel', bewertet: 'ja', limit: '50', offset: '0',
    });
  });

  it('klappt die Filter auf, wenn ein seltener schon in der Adresse steht, sonst nicht', async () => {
    stellenServer(SAMMLUNG);
    const { unmount } = zeige(routen, '/stellen');
    await screen.findByText('2 Stellen');
    expect(screen.getByRole('button', { name: 'Weitere Filter' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('combobox', { name: 'Firma' })).not.toBeInTheDocument();
    unmount();
    zeige(routen, '/stellen?vermittler=vermittler');
    await screen.findByText('1 Stelle');
    expect(screen.getByRole('combobox', { name: 'Vermittler' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Weniger Filter' })).toHaveAttribute('aria-expanded', 'true');
  });
});

describe('Nachladen', () => {
  it('lädt 50 Stellen, nennt die echte Zahl aus X-Gesamt und holt per Knopf die nächsten', async () => {
    const s = stellenServer(viele(120));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByText('120 Stellen')).toBeInTheDocument();
    expect(zeilen()).toHaveLength(50);
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    await waitFor(() => expect(zeilen()).toHaveLength(100));
    expect(listenAufrufe(s.aufrufe).at(-1)!.get('offset')).toBe('50');
    // Fokus auf der ersten neuen Stelle, und der Screenreader hört, wie viele da sind
    expect(screen.getByRole('link', { name: /Stelle 51Tannrain/ })).toHaveFocus();
    expect(screen.getByText('100 von 120 Stellen geladen')).toHaveAttribute('role', 'status');
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    await waitFor(() => expect(zeilen()).toHaveLength(120));
    expect(screen.queryByRole('button', { name: 'Mehr laden' })).not.toBeInTheDocument();
  });

  it('verwirft doppelte Stellen, wenn sich die Reihenfolge verschoben hat', async () => {
    const s = stellenServer(viele(70));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('70 Stellen');
    s.jobs = [stelle({ id: 900, titel: 'Neue zuoberst', match: 100.5 }), ...s.jobs];
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    await waitFor(() => expect(zeilen()).toHaveLength(70));
    expect(new Set(zeilen()).size).toBe(70);
  });

  it('Fehler beim Nachladen: Meldung an dieser Stelle, die geladenen Stellen bleiben, «Nochmals versuchen» holt sie', async () => {
    let kaputt = true;
    stellenServer(viele(60), { vor: (a) => (kaputt && a.pfad.includes('offset=50') ? json(500, { fehler: 'Interner Fehler' }) : undefined) });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('60 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Weitere Stellen nicht geladen. Interner Fehler');
    expect(zeilen()).toHaveLength(50);
    kaputt = false;
    const knopf = screen.getAllByRole('button', { name: 'Nochmals versuchen' }).at(-1)!; // der erste gehört zum Vorfilter
    expect(knopf).toHaveFocus();
    await nutzer.click(knopf);
    await waitFor(() => expect(zeilen()).toHaveLength(60));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('lädt beim Scrollen von selbst nach, nach einem Fehler nicht mehr', async () => {
    let sichtbar: (() => void) | null = null;
    // Der Beobachter meldet sich erst nach dem Zeichnen an.
    const scrollen = async () => {
      await waitFor(() => expect(sichtbar).not.toBeNull());
      await act(async () => sichtbar?.());
    };
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(cb: (e: { isIntersecting: boolean }[]) => void) {
          sichtbar = () => cb([{ isIntersecting: true }]);
        }
        observe() {}
        disconnect() {
          sichtbar = null;
        }
      },
    );
    let kaputt = false;
    const s = stellenServer(viele(160), { vor: (a) => (kaputt && a.pfad.includes('offset=100') ? json(500, { fehler: 'kaputt' }) : undefined) });
    zeige(routen, '/stellen');
    await screen.findByText('160 Stellen');
    await scrollen();
    await waitFor(() => expect(zeilen()).toHaveLength(100));
    kaputt = true;
    await scrollen();
    await screen.findByRole('alert');
    const vorher = s.aufrufe.length;
    expect(sichtbar).toBeNull();
    expect(s.aufrufe).toHaveLength(vorher);
  });
});

describe('Reiter', () => {
  const GEMISCHT = [
    stelle({ id: 1 }),
    stelle({ id: 2, titel: 'Älter', match: null, erstmals_gesehen: '2026-12-01T08:00:00Z' }),
    stelle({ id: 3, titel: 'Neuer', match: null, erstmals_gesehen: '2026-12-10T08:00:00Z' }),
    stelle({ id: 4, titel: 'Ohne Text', match: null, text: '', erstmals_gesehen: '2026-12-05T08:00:00Z' }),
  ];

  it('nennt die Anzahl je Reiter und zeigt unter «Noch nicht bewertet» Aufteilung und Grund', async () => {
    const s = stellenServer(GEMISCHT);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen?match=80&q=e');
    await screen.findByText('1 Stelle');
    expect(reiter(/^Bewertet/)).toHaveAttribute('aria-current', 'page');
    expect(reiter(/^Bewertet/)).toHaveTextContent('Bewertet1');
    expect(reiter(/Noch nicht/)).toHaveTextContent('Noch nicht bewertet3');
    await nutzer.click(reiter(/Noch nicht/));
    expect(await screen.findByText('3 Stellen')).toBeInTheDocument();
    expect(ort()).toHaveTextContent('/stellen?ansicht=unbewertet&q=e');
    expect(reiter(/Noch nicht/)).toHaveAttribute('aria-current', 'page');
    expect(zeilen()).toEqual(['Neuer', 'Ohne Text', 'Älter']);
    expect(screen.getByText('2 warten auf Bewertung, bei 1 fehlt der Inserat-Text.')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Neuer/ })).getByText('wartet auf Bewertung')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Ohne Text/ })).getByText('Inserat-Text fehlt')).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Match' })).not.toBeInTheDocument();
    const letzte = listenAufrufe(s.aufrufe).at(-1)!;
    expect(letzte.get('bewertet')).toBe('nein');
    expect(letzte.has('min_match')).toBe(false);
  });

  it('Aussortierte werden nie bewertet: dort steht der Grund des Vorfilters', async () => {
    stellenServer([...GEMISCHT, stelle({ id: 5, titel: 'Aussortierte', match: null, vorfilter: 'aus', vorfilter_grund: 'Titel enthält «Senior»' })]);
    zeige(routen, '/stellen?ansicht=unbewertet&aussortierte=1');
    const zeile = await screen.findByRole('link', { name: /Aussortierte/ });
    expect(within(zeile).getByText('Titel enthält «Senior»')).toBeInTheDocument();
    expect(within(zeile).queryByText('wartet auf Bewertung')).not.toBeInTheDocument();
    expect(screen.getByText(/^4 Stellen ohne Match, Aussortierte werden nie bewertet, bei 1 fehlt/)).toBeInTheDocument();
  });

  it('alte Adresse mit match=ohne öffnet «Noch nicht bewertet»', async () => {
    stellenServer(GEMISCHT);
    zeige(routen, '/stellen?match=ohne');
    expect(await screen.findByText('3 Stellen')).toBeInTheDocument();
    expect(reiter(/Noch nicht/)).toHaveAttribute('aria-current', 'page');
  });

  it('«Initiativ möglich» zeigt Firma, Ort, Seite und Kontakt, nur sichere Adressen als Link', async () => {
    stellenServer(GEMISCHT, {
      initiativ: [
        { id: 1, firma: 'Alpha AG', ort: 'Musterstadt', url: 'https://alpha.example/jobs', kontakt: 'jobs@alpha.example', zuletzt_gesehen: STAND },
        { id: 2, firma: 'Beta GmbH', ort: '', url: 'javascript:alert(1)', kontakt: 'Empfang fragen', zuletzt_gesehen: STAND },
      ],
    });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('1 Stelle');
    expect(reiter(/Initiativ/)).toHaveTextContent('Initiativ möglich2');
    await nutzer.click(reiter(/Initiativ/));
    const [alpha, beta] = within(await screen.findByRole('list', { name: 'Firmen für Initiativbewerbungen' })).getAllByRole('listitem');
    expect(screen.getByText(/laden zu Initiativbewerbungen ein/)).toBeInTheDocument();
    const seite = within(alpha!).getByRole('link', { name: /Seite öffnen\s*von Alpha AG/ });
    expect(seite).toHaveAttribute('href', 'https://alpha.example/jobs');
    expect(seite).toHaveAttribute('rel', 'noopener noreferrer');
    expect(within(alpha!).getByRole('link', { name: 'jobs@alpha.example' })).toHaveAttribute('href', 'mailto:jobs@alpha.example');
    expect(within(beta!).queryByRole('link')).not.toBeInTheDocument();
    expect(beta!).toHaveTextContent('Empfang fragen');
    expect(screen.queryByRole('search')).not.toBeInTheDocument();
  });

  it('«Initiativ möglich» ohne Firmen und mit Fehler', async () => {
    let kaputt = true;
    stellenServer(GEMISCHT, { vor: (a) => (kaputt && a.pfad === '/initiativ' ? json(500, { fehler: 'kaputt' }) : undefined) });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen?ansicht=initiativ');
    expect(await screen.findByRole('alert')).toHaveTextContent('Firmen nicht geladen');
    kaputt = false;
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { name: 'Noch keine Firma für eine Initiativbewerbung' })).toBeInTheDocument();
  });
});

describe('Neue Stellen', () => {
  it('meldet sie still mit dem Stand der Liste, fügt sie nicht ein und lädt auf Wunsch ab der ersten Seite', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const s = stellenServer(viele(60));
    const nutzer = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    zeige(routen, '/stellen');
    await screen.findByText('60 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    await waitFor(() => expect(zeilen()).toHaveLength(60));

    s.jobs = [...s.jobs, stelle({ id: 700, titel: 'Applikationsbetreuer/-in', match: 101, erstmals_gesehen: '2026-12-28T04:00:00Z' })];
    const listen = listenAufrufe(s.aufrufe).length;
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(await screen.findByText('1 neue Stelle')).toBeInTheDocument();
    const zahlen = new URLSearchParams(s.aufrufe.filter((a) => a.pfad.startsWith('/jobs/zahlen')).at(-1)!.pfad.split('?')[1]);
    expect(zahlen.get('seit')).toBe(STAND);
    expect(zahlen.get('bewertet')).toBe('ja');
    expect(listenAufrufe(s.aufrufe)).toHaveLength(listen);
    expect(zeilen()).not.toContain('Applikationsbetreuer/-in');

    await nutzer.click(screen.getByRole('button', { name: 'Neue zeigen' }));
    await waitFor(() => expect(zeilen()[0]).toBe('Applikationsbetreuer/-in'));
    expect(zeilen()).toHaveLength(50);
    expect(screen.getByText('61 Stellen')).toHaveFocus();
    expect(screen.queryByText(/neue Stelle/)).not.toBeInTheDocument();
  });
});

describe('Zurück aus dem Detail', () => {
  const mitDetail = { '/stellen': <StellenSeite />, '/stellen/:id': <StelleDetail /> };

  it('zeigt sofort dieselben geladenen Stellen an derselben Stelle und frischt sie still auf', async () => {
    const scrollen = vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);
    let warten = Promise.resolve();
    const s = stellenServer(viele(120), {
      vor: async (a) => {
        if (/^\/jobs\/\d+$/.test(a.pfad)) return json(200, detail({ id: 60, titel: 'Stelle 60' }));
        if (a.pfad.startsWith('/jobs?')) await warten;
        return undefined;
      },
    });
    const nutzer = userEvent.setup();
    zeige(mitDetail, '/stellen?q=stelle');
    await screen.findByText('120 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Mehr laden' }));
    await waitFor(() => expect(zeilen()).toHaveLength(100));

    const zeile = screen.getByRole('link', { name: /Stelle 60Tannrain/ });
    zeile.getBoundingClientRect = () => ({ top: 300 }) as DOMRect;
    await nutzer.click(zeile);
    await screen.findByRole('heading', { level: 1, name: 'Stelle 60' });

    let weiter = () => {};
    warten = new Promise((ok) => (weiter = ok));
    s.jobs = s.jobs.filter((j) => j.id !== 2);
    scrollen.mockClear();
    await nutzer.click(screen.getByRole('link', { name: 'Zurück zur Liste' }));
    // noch keine Antwort vom Server: alles steht trotzdem da
    expect(zeilen()).toHaveLength(100);
    expect(ort()).toHaveTextContent('/stellen?q=stelle');
    expect(screen.getByRole('link', { name: /Stelle 60Tannrain/ })).toHaveFocus();
    // jsdom misst 0, die Zeile stand bei 300: also 300 weniger als ihre Lage im Dokument
    expect(scrollen).toHaveBeenLastCalledWith(0, -300);

    await act(async () => weiter());
    expect(await screen.findByText('119 Stellen')).toBeInTheDocument();
    expect(zeilen()).toHaveLength(100);
    expect(zeilen()).not.toContain('Stelle 2');
    expect(listenAufrufe(s.aufrufe).at(-1)!.get('limit')).toBe('100');
  });
});

describe('Leer und Fehler', () => {
  it('Filter ohne Treffer: sagt es und setzt sie zurück', async () => {
    stellenServer(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen?q=gibtsnicht');
    expect(await screen.findByRole('heading', { name: 'Keine Stelle passt zu deinen Filtern' })).toBeInTheDocument();
    expect(screen.getByText('Gespeichert: 6 Stellen.')).toBeInTheDocument();
    await nutzer.click(screen.getAllByRole('button', { name: 'Filter zurücksetzen' }).at(-1)!);
    expect(await screen.findByText('2 Stellen')).toBeInTheDocument();
    expect(ort()).toHaveTextContent(/^\/stellen$/);
  });

  it('nichts bewertet, aber Stellen warten: verweist auf den Reiter', async () => {
    stellenServer([stelle({ id: 1, titel: 'Wartende', match: null })]);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByRole('heading', { name: 'Noch keine Stelle bewertet' })).toBeInTheDocument();
    expect(screen.getByText('1 wartet auf Bewertung.')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('link', { name: 'Noch nicht bewertete zeigen' }));
    await waitFor(() => expect(zeilen()).toEqual(['Wartende']));
  });

  it('alles bewertet: der zweite Reiter sagt es', async () => {
    stellenServer([stelle()]);
    zeige(routen, '/stellen?ansicht=unbewertet');
    expect(await screen.findByRole('heading', { name: 'Keine Stelle wartet auf Bewertung' })).toBeInTheDocument();
  });

  it('gar nichts gespeichert: die Suche läuft automatisch und startet auf Wunsch', async () => {
    const s = stellenServer([], { vor: (a) => (a.methode === 'POST' && a.pfad === '/runs' ? json(202, { status: 'gestartet' }) : undefined) });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByRole('heading', { name: 'Noch keine Stelle gefunden' })).toBeInTheDocument();
    expect(screen.queryByRole('search')).not.toBeInTheDocument();
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Jetzt suchen']);
    await nutzer.click(screen.getByRole('button', { name: 'Jetzt suchen' }));
    expect(s.aufrufe.find((x) => x.methode === 'POST')).toMatchObject({ pfad: '/runs', body: {} });
    expect(await screen.findByText(/Die Suche läuft\. Neue Stellen erscheinen hier/)).toBeInTheDocument();
  });

  it('zeigt, wenn «Jetzt suchen» scheitert', async () => {
    stellenServer([], { vor: (a) => (a.methode === 'POST' ? json(501, { fehler: 'Suche ist nicht eingerichtet' }) : undefined) });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await nutzer.click(await screen.findByRole('button', { name: 'Jetzt suchen' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Suche ist nicht eingerichtet');
  });

  it('Serverfehler: Text der API, «Nochmals versuchen» lädt neu', async () => {
    let kaputt = true;
    stellenServer(SAMMLUNG, { vor: () => (kaputt ? json(500, { fehler: 'Interner Fehler' }) : undefined) });
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByRole('alert')).toHaveTextContent('Stellen nicht geladen');
    expect(screen.getByRole('alert')).toHaveTextContent('Interner Fehler');
    kaputt = false;
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByText('2 Stellen')).toBeInTheDocument();
  });

  it('scheitern nur die Zahlen, steht die Liste trotzdem', async () => {
    stellenServer(SAMMLUNG, { vor: (a) => (a.pfad.startsWith('/jobs/zahlen') ? json(500, { fehler: 'kaputt' }) : undefined) });
    zeige(routen, '/stellen');
    expect(await screen.findByText('2 Stellen')).toBeInTheDocument();
    expect(reiter(/^Bewertet/)).toHaveTextContent(/^Bewertet$/);
  });

  it('sagt ohne Netz, dass nichts verloren ist', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    zeige(routen, '/stellen');
    expect(await screen.findByRole('alert')).toHaveTextContent('Der Server hat nicht geantwortet. Es ist nichts verloren.');
  });
});
