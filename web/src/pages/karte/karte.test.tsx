import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { KarteTreffer } from '../../api';
import KartenSeite from './index';
import { json, neuerServer, patches, zeige } from './harness';
import { einstellungen, karte, treffer } from './testdaten';

let server: ReturnType<typeof neuerServer>;
function start(ueber: Parameters<typeof neuerServer>[0] = {}) {
  server = neuerServer(ueber);
  vi.stubGlobal('fetch', server.fetch);
  return zeige(<KartenSeite />);
}
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const BEISPIEL = [
  treffer(1, { titel: 'Junior Softwareentwickler/-in', match: 91, distanz_km: 11, passt: 'EFZ, React, SQL', fehlt: 'Nichts Wichtiges' }),
  treffer(2, { titel: 'ICT Supporter/-in', firma: 'Seewarte Energie AG', match: 82, distanz_km: 8, ort: 'Beispieldorf' }),
  treffer(3, { titel: 'Web-Entwickler/-in', match: null, distanz_km: 15, status: 'gefunden' }),
  treffer(4, { titel: 'Zu weit weg', distanz_km: 40 }),
];

describe('Karte ohne Adresse', () => {
  it('zeigt nur ein Adressfeld, sonst nichts', async () => {
    start({ einst: einstellungen({ adresse: '', zuhause: null }) });
    expect(await screen.findByRole('heading', { level: 1, name: 'Noch kein Zuhause gesetzt' })).toBeInTheDocument();
    expect(screen.getByLabelText('Strasse und Ort')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Jetzt suchen' })).toBeNull();
    expect(screen.queryByRole('slider')).toBeNull();
  });

  it('sucht die Adresse einmal und zeigt danach die Karte', async () => {
    const user = userEvent.setup();
    start({ einst: einstellungen({ adresse: '', zuhause: null }), karte: karte(BEISPIEL) });
    await user.type(await screen.findByLabelText('Strasse und Ort'), 'Beispielweg 1, Beispieldorf{Enter}');
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ })).toBeInTheDocument();
    expect(patches(server)).toEqual([{ adresse: 'Beispielweg 1, Beispieldorf' }]);
  });

  it('sagt «Adresse nicht gefunden» und was zu tun ist', async () => {
    const user = userEvent.setup();
    start({ einst: einstellungen({ adresse: '', zuhause: null }), patch: () => json(422, { fehler: 'Adresse nicht gefunden' }) });
    await user.type(await screen.findByLabelText('Strasse und Ort'), 'Dorfgasse 999');
    await user.click(screen.getByRole('button', { name: 'Adresse suchen' }));
    expect(await screen.findByText(/Diese Adresse finde ich nicht/)).toBeInTheDocument();
    expect(screen.getByLabelText('Strasse und Ort')).toHaveValue('Dorfgasse 999');
    expect(screen.getByLabelText('Strasse und Ort')).toBeInvalid();
  });
});

describe('Karte mit Adresse', () => {
  it('zeigt Zustand «lädt» und dann die Stellen im Umkreis, nach Match sortiert', async () => {
    start({ karte: karte(BEISPIEL) });
    expect(await screen.findByRole('heading', { level: 1, name: /3\s*Stellen in 18 km/ })).toBeInTheDocument();
    const liste = screen.getAllByRole('listitem').filter((li) => li.id.startsWith('liste-'));
    expect(liste.map((li) => li.querySelector('.liste-titel')?.textContent)).toEqual(['Junior Softwareentwickler/-in', 'ICT Supporter/-in', 'Web-Entwickler/-in']);
    expect(screen.queryByText('Zu weit weg')).toBeNull();
  });

  it('zeigt eine Stelle mit Vorbehalt mit Zeichen und Grund als Text, auch wenn kein Stichwort passt', async () => {
    const user = userEvent.setup();
    start({
      karte: karte([
        treffer(1, { titel: 'Systemtechniker/-in', match: 80 }),
        treffer(2, { titel: 'Cloud Solution Engineer', match: 80, stichwort: false, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
        treffer(3, { titel: 'Lehrperson', match: 90, stichwort: false }),
      ]),
    });
    expect(await screen.findByRole('heading', { level: 1, name: /2\s*Stellen in 18 km/ })).toBeInTheDocument();
    const liste = screen.getAllByRole('listitem').filter((li) => li.id.startsWith('liste-'));
    // gleicher Match: «ok» vor «Vorbehalt»; die Stelle ohne Stichwort und ohne Vorbehalt bleibt weg
    expect(liste.map((li) => li.querySelector('.liste-titel')?.textContent)).toEqual(['Systemtechniker/-in', 'Cloud Solution Engineer']);
    expect(liste[1]!).toHaveTextContent('Vorbehalt: IT, aber kein Stichwort');
    expect(liste[1]!.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(liste[0]!).not.toHaveTextContent('Vorbehalt');
    // der Punkt auf der Karte trägt Zeichen und nennt den Grund im Namen
    const punkt = screen.getByRole('button', { name: /Cloud Solution Engineer.*Vorbehalt: IT, aber kein Stichwort/, pressed: false });
    expect(punkt.querySelector('.kf-vorbehalt')).not.toBeNull();
    expect(screen.getByRole('button', { name: /Systemtechniker/, pressed: false }).querySelector('.kf-vorbehalt')).toBeNull();
    await user.click(punkt);
    expect(punkt).toHaveAttribute('aria-pressed', 'true');
  });

  it('Match ohne Bewertung steht nie als Zahl da', async () => {
    const user = userEvent.setup();
    start({ karte: karte([treffer(3, { titel: 'Web-Entwickler/-in', match: null })]) });
    await user.click(await screen.findByRole('button', { name: /Web-Entwickler/, expanded: false }));
    expect(screen.getByText('Noch nicht bewertet')).toBeInTheDocument();
    expect(screen.getByText('Match noch nicht bewertet.')).toBeInTheDocument();
  });

  it('nennt den Grund, warum eine Stelle keinen Match hat', async () => {
    const user = userEvent.setup();
    const mit = (id: number, text_suche: '' | 'laeuft') => ({ ...treffer(id, { match: null }), text_suche });
    start({ karte: karte([mit(1, ''), mit(2, 'laeuft')]) });
    await user.click(await screen.findByRole('button', { name: /Stelle 1/, expanded: false }));
    expect(screen.getByText('Noch nicht bewertet: wartet auf Bewertung')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Stelle 2/, expanded: false }));
    expect(screen.getByText('Noch nicht bewertet: Inserat-Text fehlt')).toBeInTheDocument();
  });

  it('nennt Personalvermittler und Quelle in der Liste', async () => {
    const quelle = { name: 'Beispielportal', art: 'portal' };
    start({ karte: karte([{ ...treffer(1), ist_vermittler: true, quellen: [quelle] } as KarteTreffer, { ...treffer(2), quellen: [quelle] } as KarteTreffer]) });
    expect(await screen.findByText('Personalvermittler, Quelle: Beispielportal')).toBeInTheDocument();
    expect(screen.getByText('Quelle: Beispielportal')).toBeInTheDocument();
  });

  it('Wahl auf der Karte: der Fokus bleibt auf dem Punkt, Screenreader hören Titel, Firma und Match', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    const punkt = await screen.findByRole('button', { name: /Junior Softwareentwickler\/-in, Tannrain/ });
    punkt.focus();
    await user.keyboard('{Enter}');
    const ansage = 'Gewählt: Junior Softwareentwickler/-in, Tannrain Software GmbH, Match 91 Prozent';
    expect(screen.getByText(ansage)).toHaveAttribute('role', 'status');
    expect(punkt).toHaveFocus();
    await user.keyboard('{Enter}');
    expect(screen.queryByText(ansage)).toBeNull();
  });

  it('hebt die Auswahl auf, wenn der Umkreis die gewählte Stelle ausschliesst', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    await user.click(await screen.findByRole('button', { name: /Web-Entwickler/, pressed: false }));
    expect(screen.getByText('Noch nicht bewertet')).toBeInTheDocument();
    const griff = screen.getByRole('slider', { name: 'Umkreis auf der Karte' });
    griff.focus();
    await user.keyboard('{PageDown}');
    expect(screen.queryByText(/^Gewählt:/)).toBeNull();
    await user.keyboard('{PageUp}');
    expect(await screen.findByRole('button', { name: /Web-Entwickler/, pressed: false })).toBeInTheDocument();
    expect(screen.queryByText('Noch nicht bewertet')).toBeNull();
  });

  it('klappt eine Stelle auf: Passt, Fehlt, Ganz öffnen', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    const kopf = await screen.findByRole('button', { name: /Junior Softwareentwickler/, expanded: false });
    expect(kopf).toHaveAttribute('aria-expanded', 'false');
    await user.click(kopf);
    expect(kopf).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('EFZ, React, SQL')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Ganz öffnen' })).toHaveAttribute('href', '/stellen/1');
    await user.click(kopf);
    expect(screen.queryByText('EFZ, React, SQL')).toBeNull();
  });

  it('Punkte auf der Karte sind per Tastatur erreichbar und öffnen die Stelle in der Liste', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    const punkt = await screen.findByRole('button', { name: /Junior Softwareentwickler\/-in, Tannrain Software GmbH, Match 91 Prozent, 11 Kilometer/ });
    expect(punkt).toHaveAttribute('tabindex', '0');
    punkt.focus();
    await user.keyboard('{Enter}');
    expect(screen.getByText('EFZ, React, SQL')).toBeInTheDocument();
    expect(punkt).toHaveAttribute('aria-pressed', 'true');
  });

  it('Die Karte hat eine Textalternative', async () => {
    start({ karte: karte(BEISPIEL) });
    expect(await screen.findByRole('group', { name: /Karte mit deinem Zuhause und 3 Stellen im Umkreis von 18 Kilometern\. Die Liste daneben/ })).toBeInTheDocument();
  });

  it('Umkreis per Pfeiltasten am Griff: sofort sichtbar, gesammelt gespeichert', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    const griff = await screen.findByRole('slider', { name: 'Umkreis auf der Karte' });
    expect(griff).toHaveAttribute('aria-valuenow', '18');
    griff.focus();
    await user.keyboard('{ArrowRight}{ArrowRight}{ArrowRight}');
    expect(screen.getByRole('slider', { name: 'Umkreis auf der Karte' })).toHaveAttribute('aria-valuenow', '21');
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 21 km/ })).toBeInTheDocument();
    await waitFor(() => expect(patches(server)).toEqual([{ umkreis_km: 21 }]), { timeout: 3000 });
    expect(await screen.findByText('Gespeichert')).toBeInTheDocument();
  });

  it('Regler und Knöpfe ändern den Umkreis', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    await user.click(await screen.findByRole('button', { name: 'Umkreis vergrössern' }));
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 19 km/ })).toBeInTheDocument();
    expect(screen.getByRole('slider', { name: 'Umkreis in Kilometern' })).toHaveValue('19');
  });

  it('Stichwörter: hinzufügen, mit Minus ausschliessen, entfernen', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    const feld = await screen.findByLabelText('Stichwort hinzufügen');
    await user.type(feld, '\u2212Python{Enter}');
    expect(await screen.findByRole('button', { name: 'Ausschluss «Python» entfernen' })).toBeInTheDocument();
    await waitFor(() => expect(patches(server).at(-1)).toEqual({ stichwoerter: ['Entwicklung', 'Support', '-Senior', '-Python'] }), { timeout: 3000 });
    await user.click(screen.getByRole('button', { name: 'Stichwort «Support» entfernen' }));
    await waitFor(() => expect(patches(server).at(-1)).toEqual({ stichwoerter: ['Entwicklung', '-Senior', '-Python'] }), { timeout: 3000 });
  });

  it('«Jetzt suchen» startet den Lauf', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    await user.click(await screen.findByRole('button', { name: 'Jetzt suchen' }));
    await waitFor(() => expect(server.aufrufe.some((a) => a.methode === 'POST' && a.pfad === '/runs')).toBe(true));
    expect(await screen.findByText(/Die Suche läuft/)).toBeInTheDocument();
  });

  it('lädt still nach und meldet neue Treffer, ohne die Liste umzubauen', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    start({ karte: karte(BEISPIEL) });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    expect(screen.queryByText(/neue Stelle/)).toBeNull();

    server.karte = karte([...BEISPIEL, treffer(9, { titel: 'IT-Techniker/-in', match: 71, distanz_km: 6, ort: 'Beispieldorf' })]);
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(await screen.findByText('1 neue Stelle')).toBeInTheDocument();
    expect(screen.queryByText('IT-Techniker/-in')).toBeNull();

    await user.click(screen.getByRole('button', { name: 'Neue zeigen' }));
    expect(await screen.findByText('IT-Techniker/-in')).toBeInTheDocument();
    expect(screen.queryByText(/neue Stelle/)).toBeNull();
  });

  it('«Passt nicht» blendet aus und lässt sich rückgängig machen', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    await user.click(await screen.findByRole('button', { name: /Junior Softwareentwickler/, expanded: false }));
    await user.click(screen.getByRole('button', { name: 'Passt nicht' }));
    await waitFor(() => expect(server.aufrufe.find((a) => a.pfad === '/jobs/1')?.body).toMatchObject({ status: 'passt_nicht' }));
    await user.click(await screen.findByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(server.aufrufe.filter((a) => a.pfad === '/jobs/1').at(-1)?.body).toMatchObject({ status: 'gefunden' }));
  });

  it('macht nie eine Anfrage ausserhalb von /api/v1 (keine Kacheln, keine Dritten)', async () => {
    start({ karte: karte(BEISPIEL) });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    for (const [url] of server.fetch.mock.calls) expect(String(url)).toMatch(/^\/api\/v1\//);
    expect(document.querySelector('img, iframe, link[rel=stylesheet][href^=http]')).toBeNull();
  });
});

describe('Karte: leere und fehlerhafte Zustände', () => {
  it('Umkreis zu klein: bietet an, ihn bis zur nächsten Stelle zu vergrössern', async () => {
    const user = userEvent.setup();
    start({ einst: einstellungen({ umkreis_km: 4 }), karte: karte([treffer(1, { distanz_km: 11.2 }), treffer(2, { distanz_km: 11.9 })]) });
    expect(await screen.findByText(/In 4 km gibt es gerade nichts\. Etwas weiter weg warten 2 Stellen\./)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Umkreis auf 12 km vergrössern' }));
    await waitFor(() => expect(patches(server)).toEqual([{ umkreis_km: 12 }]));
  });

  it('Stichwörter ohne Treffer: bietet an, alle zu entfernen', async () => {
    const user = userEvent.setup();
    start({ karte: karte([treffer(1, { stichwort: false, distanz_km: 5 })]) });
    expect(await screen.findByText('Zu diesen Stichwörtern gibt es gerade keine Stellen.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: /0\s*Stellen in 18 km/ })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Alle Stichwörter entfernen' }));
    await waitFor(() => expect(patches(server)).toEqual([{ stichwoerter: [] }]));
  });

  it('noch keine Stellen', async () => {
    start({ karte: karte([]) });
    expect(await screen.findByRole('heading', { name: 'Noch keine Stellen' })).toBeInTheDocument();
  });

  it('Orte werden noch gesucht: Hinweis und erneutes Laden', async () => {
    start({ karte: karte([treffer(1)], { ortungen_offen: 2 }) });
    expect(await screen.findByText('Die Lage von 2 Orten wird noch gesucht.')).toBeInTheDocument();
  });

  it('Stellen ohne Ort stehen in einer eigenen Gruppe der Liste', async () => {
    start({ karte: karte([treffer(1), treffer(2, { titel: 'Ohne Ort', ort: '', lat: null, lon: null, distanz_km: null })]) });
    expect(await screen.findByRole('heading', { level: 2, name: 'Ort nicht auf der Karte (1)' })).toBeInTheDocument();
    expect(screen.getByText('Ort unbekannt')).toBeInTheDocument();
  });

  it('Karte nicht geladen: Fehler mit «Nochmals versuchen»', async () => {
    const user = userEvent.setup();
    server = neuerServer();
    const echt = server.fetch.getMockImplementation()!;
    let kaputt = true;
    server.fetch.mockImplementation(async (url: string, init?: RequestInit) =>
      kaputt && String(url).endsWith('/map') ? json(500, { fehler: 'Interner Fehler' }) : echt(url, init),
    );
    vi.stubGlobal('fetch', server.fetch);
    zeige(<KartenSeite />);
    expect(await screen.findByRole('heading', { name: 'Karte nicht geladen' })).toBeInTheDocument();
    expect(screen.getByText('Interner Fehler')).toBeInTheDocument();
    kaputt = false;
    await user.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ })).toBeInTheDocument();
  });

  it('Einstellungen nicht geladen', async () => {
    server = neuerServer();
    server.fetch.mockImplementation(async () => {
      throw new TypeError('offline');
    });
    vi.stubGlobal('fetch', server.fetch);
    zeige(<KartenSeite />);
    expect(await screen.findByRole('heading', { name: 'Einstellungen nicht geladen' })).toBeInTheDocument();
    expect(screen.getByText('Der Server hat nicht geantwortet. Es ist nichts verloren.')).toBeInTheDocument();
  });

  it('Speichern scheitert: Meldung, Eingabe bleibt, «Nochmals speichern» geht', async () => {
    const user = userEvent.setup();
    start({ karte: karte(BEISPIEL) });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    const echt = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (url: string, init?: RequestInit) => {
      if (init?.method === 'PATCH') throw new TypeError('offline');
      return echt(url, init);
    });
    await user.click(screen.getByRole('button', { name: 'Umkreis vergrössern' }));
    expect(await screen.findByRole('heading', { name: 'Nicht gespeichert' }, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.getByText(/Deine Änderung bleibt hier stehen/)).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: /Stellen in 19 km/ })).toBeInTheDocument();
    server.fetch.mockImplementation(echt);
    await user.click(screen.getByRole('button', { name: 'Nochmals speichern' }));
    expect(await screen.findByText('Gespeichert')).toBeInTheDocument();
    expect(patches(server).at(-1)).toEqual({ umkreis_km: 19 });
  });
});

beforeEach(() => {
  document.title = '';
});

describe('Karte: Suchlauf', () => {
  const NEU = treffer(9, { titel: 'IT-Techniker/-in', match: 71, distanz_km: 6, ort: 'Beispieldorf' });

  function stillstehen(reduziert: boolean) {
    // Ohne laufende Bilder kommt der Strahl nie an einer Stelle vorbei: übrig bleibt das Verhalten der Seite.
    vi.stubGlobal('requestAnimationFrame', () => 0);
    vi.stubGlobal('cancelAnimationFrame', () => undefined);
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: reduziert && q.includes('reduce'), addEventListener: () => undefined, removeEventListener: () => undefined }));
  }

  it('neue Stellen warten auf den Strahl; am Ende des Laufs stehen alle sofort da', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    stillstehen(false);
    start({ karte: karte(BEISPIEL), laeuft: true });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    server.karte = karte([...BEISPIEL, NEU]);
    await act(() => vi.advanceTimersByTimeAsync(3500));
    expect(screen.queryByText('IT-Techniker/-in')).toBeNull(); // der Strahl war noch nicht da
    expect(screen.queryByText(/neue Stelle/)).toBeNull(); // und die Meldung stört währenddessen nicht

    server.laeuft = false;
    await act(() => vi.advanceTimersByTimeAsync(7000)); // nächste Statusabfrage, dann der Abschluss
    await act(() => vi.advanceTimersByTimeAsync(1500)); // der Abschluss wartet kurz auf die letzte Antwort
    expect(await screen.findByText('IT-Techniker/-in')).toBeInTheDocument();
    expect(screen.queryByText(/neue Stelle/)).toBeNull();
  });

  it('«Bewegung reduzieren»: neue Stellen erscheinen sofort, ohne Strahl', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    stillstehen(true);
    start({ karte: karte(BEISPIEL), laeuft: true });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    server.karte = karte([...BEISPIEL, NEU]);
    await act(() => vi.advanceTimersByTimeAsync(3500));
    expect(await screen.findByText('IT-Techniker/-in')).toBeInTheDocument();
  });

  it('Suche ohne Treffer: nichts erscheint, die Liste bleibt wie sie ist', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    stillstehen(false);
    start({ karte: karte(BEISPIEL), laeuft: true });
    await screen.findByRole('heading', { level: 1, name: /Stellen in 18 km/ });
    await act(() => vi.advanceTimersByTimeAsync(3500));
    server.laeuft = false;
    await act(() => vi.advanceTimersByTimeAsync(7000));
    expect(screen.getAllByRole('listitem').filter((li) => li.id.startsWith('liste-'))).toHaveLength(3);
    expect(screen.queryByText(/neue Stelle/)).toBeNull();
  });
});

describe('Viele Stellen', () => {
  const VIELE = Array.from({ length: 250 }, (_, i) => treffer(i + 1, { match: 99 - Math.floor(i / 5), erstmals_gesehen: '2026-12-20T08:00:00Z' }));
  const zeilen = () => document.querySelectorAll('.karte-panel .liste-eintrag');

  it('zeigt links die ersten 100, zählt aber alle, und lädt auf Knopfdruck mehr', async () => {
    const user = userEvent.setup();
    start({ karte: karte(VIELE) });
    expect(await screen.findByRole('heading', { level: 1, name: /250\s*Stellen in 18 km/ })).toBeInTheDocument();
    expect(zeilen()).toHaveLength(100);
    expect(screen.getByText('100 von 250 gezeigt')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Mehr laden' }));
    expect(zeilen()).toHaveLength(200);
    expect(document.querySelector('#liste-101 button')).toHaveFocus();
    await user.click(screen.getByRole('button', { name: 'Mehr laden' }));
    expect(zeilen()).toHaveLength(250);
    expect(screen.queryByRole('button', { name: 'Mehr laden' })).toBeNull();
  });

  it('eine auf der Karte gewählte Stelle steht in der Liste, auch wenn sie nicht zu den ersten 100 gehört', async () => {
    start({ karte: karte(VIELE.map((t) => (t.id === 240 ? { ...t, passt: 'Rust' } : t))) });
    await screen.findByRole('heading', { level: 1, name: /250\s*Stellen in 18 km/ });
    fireEvent.click(document.querySelector('.kf-punkt[aria-label^="Stelle 240,"]')!);
    expect(await screen.findByText('Rust')).toBeInTheDocument();
    expect(zeilen()).toHaveLength(101);
  });
});
