import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Profil, ProfilStand, Unterschied } from '../../api';
import { ToastProvider } from '../../ui';
import ProfilSeite from './index';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

// Erfundenes Profil.
const PROFIL: Profil = {
  name: 'Max Muster',
  titel: 'Informatiker EFZ',
  kenntnisse: [
    { name: 'React', stufe: 'alltag' },
    { name: 'Python', stufe: 'gut' },
    { name: 'Azure', stufe: 'grundlagen' },
  ],
  erfahrung: [{ zeitraum: '2021–2025', aufgabe: 'Applikationsentwicklung', betrieb: 'Beispiel AG in Musterstadt' }],
  angaben: { email: 'max@example.ch', telefon: '079 555 01 23', wohnort: 'Musterstadt', sprachen: 'Deutsch', ausweis: '', verfuegbar_ab: '', pensum: '80–100 %' },
};
const LEER: Profil = {
  name: '', titel: '', kenntnisse: [], erfahrung: [],
  angaben: { email: '', telefon: '', wohnort: '', sprachen: '', ausweis: '', verfuegbar_ab: '', pensum: '' },
};
const UNTERSCHIEDE: Unterschied[] = [
  { id: 'k:go', art: 'kenntnis', text: 'Go' },
  { id: 's:python', art: 'stufe', text: 'Python: neu «Im Alltag»' },
  { id: 'e:web', art: 'erfahrung', text: 'Web-Entwicklung (2025–2026)' },
];

let stand: ProfilStand;
let aufrufe: [string, string, unknown][];
let fetchMock: ReturnType<typeof vi.fn>;
/** Wird vor der Antwort auf einen Aufruf befragt: gibt eine Antwort oder undefined zurück. */
let eingriff: ((methode: string, url: string) => Response | Promise<Response> | undefined) | undefined;

function neuerStand(profil: Profil, uebrig: Partial<ProfilStand> = {}): ProfilStand {
  return { profil, version: profil === LEER ? 0 : 3, aktualisiert: null, lebenslauf: null, upload_id: 0, unterschiede: [], ...uebrig };
}

beforeEach(() => {
  aufrufe = [];
  eingriff = undefined;
  stand = neuerStand(PROFIL);
  fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    const methode = init?.method ?? 'GET';
    const body = init?.body instanceof FormData ? init.body : init?.body ? (JSON.parse(String(init.body)) as unknown) : undefined;
    aufrufe.push([methode, url, body]);
    const e = eingriff?.(methode, url);
    if (e) return e;
    if (url === '/api/v1/profile/structured' && methode === 'GET') return json(200, stand);
    if (url === '/api/v1/profile/structured' && methode === 'PUT') {
      stand = { ...stand, profil: body as Profil, version: stand.version + 1 };
      return json(200, stand);
    }
    if (url === '/api/v1/profile/upload') {
      stand = { ...stand, lebenslauf: { typ: 'md', groesse: 2048, hochgeladen: '2026-12-22T10:00:00Z' }, upload_id: 7, unterschiede: UNTERSCHIEDE };
      return json(200, stand);
    }
    if (url === '/api/v1/profile/apply') {
      const b = body as { ids: string[] };
      stand = { ...stand, upload_id: 0, unterschiede: [], version: stand.version + (b.ids.length ? 1 : 0) };
      return json(200, stand);
    }
    return json(404, { fehler: 'Nicht gefunden' });
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

const zeige = () =>
  render(
    <ToastProvider>
      <ProfilSeite />
    </ToastProvider>,
  );
const schreibend = () => aufrufe.filter(([m]) => m !== 'GET');
const letztesPut = () => schreibend().filter(([m]) => m === 'PUT').at(-1)![2] as Profil;
const dateiFeld = (c: HTMLElement) => c.querySelector<HTMLInputElement>('input[type="file"]')!;
const datei = (name = 'cv.md', inhalt = '# Max Muster') => new File([inhalt], name, { type: 'text/markdown' });

describe('Anzeige', () => {
  it('zeigt Name, Kenntnisse in drei Stufen, Erfahrung und Angaben', async () => {
    zeige();
    expect(await screen.findByRole('heading', { level: 1, name: 'Max Muster' })).toBeInTheDocument();
    expect(screen.getByText('Informatiker EFZ, Musterstadt')).toBeInTheDocument();
    expect(within(screen.getByRole('group', { name: 'Im Alltag' })).getByText('React')).toBeInTheDocument();
    expect(within(screen.getByRole('group', { name: 'Gut' })).getByText('Python')).toBeInTheDocument();
    expect(within(screen.getByRole('group', { name: 'Grundlagen' })).getByText('Azure')).toBeInTheDocument();
    expect(screen.getByText('Applikationsentwicklung')).toBeInTheDocument();
    expect(screen.getByText('Beispiel AG in Musterstadt')).toBeInTheDocument();
    expect(screen.getByText('max@example.ch')).toBeInTheDocument();
    expect(screen.getAllByText('Nicht angegeben').length).toBe(2); // Ausweis, Verfügbar ab
  });

  it('zeigt den leeren Zustand mit nächstem Schritt', async () => {
    stand = neuerStand(LEER);
    zeige();
    expect(await screen.findByText(/Noch leer\. Lade deinen Lebenslauf hoch/)).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: 'Profil' })).toBeInTheDocument();
    expect(screen.getByText('Noch keine Station eingetragen.')).toBeInTheDocument();
    expect(screen.getByText('Noch keiner hinterlegt')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Datei wählen' })).toBeInTheDocument();
  });

  it('zeigt beim Laden einen Platzhalter und bei einem Fehler «Nochmals versuchen»', async () => {
    eingriff = () => json(500, { fehler: 'Interner Fehler' });
    const user = userEvent.setup();
    zeige();
    expect(screen.getByText('Wird geladen')).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Profil nicht geladen');
    eingriff = undefined;
    await user.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { level: 1, name: 'Max Muster' })).toBeInTheDocument();
  });
});

describe('Kenntnisse', () => {
  it('fügt eine Kenntnis mit der gewählten Stufe hinzu und speichert sofort', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('React');
    await user.type(screen.getByRole('textbox', { name: 'Kenntnis hinzufügen' }), ' Go ');
    await user.click(screen.getByRole('radio', { name: 'Gut' }));
    await user.click(screen.getByRole('button', { name: 'Hinzufügen' }));
    await waitFor(() => expect(letztesPut().kenntnisse).toContainEqual({ name: 'Go', stufe: 'gut' }));
    expect(within(screen.getByRole('group', { name: 'Gut' })).getByText('Go')).toBeInTheDocument();
  });

  it('meldet eine doppelte Kenntnis und speichert nichts', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('React');
    const feld = screen.getByRole('textbox', { name: 'Kenntnis hinzufügen' });
    await user.type(feld, 'react{Enter}');
    expect(screen.getByRole('alert')).toHaveTextContent('React steht schon in deinem Profil.');
    expect(feld).toHaveAttribute('aria-invalid', 'true');
    expect(schreibend()).toEqual([]);
  });

  it('entfernt mit Rückgängig', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('Azure');
    await user.click(screen.getByRole('button', { name: 'Azure entfernen' }));
    await waitFor(() => expect(letztesPut().kenntnisse.map((k) => k.name)).toEqual(['React', 'Python']));
    expect(screen.getByText('Azure entfernt')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(letztesPut().kenntnisse.map((k) => k.name)).toEqual(['React', 'Python', 'Azure']));
  });

  it('zeigt «Nicht gespeichert», behält die Änderung und speichert beim zweiten Versuch', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('React');
    eingriff = (m) => (m === 'PUT' ? Promise.reject(new TypeError('Failed to fetch')) : undefined);
    await user.type(screen.getByRole('textbox', { name: 'Kenntnis hinzufügen' }), 'Go{Enter}');
    const banner = await screen.findByText('Nicht gespeichert');
    expect(banner.closest('[role="alert"]')).toHaveTextContent('Der Server ist nicht erreichbar. Deine Änderung bleibt hier stehen.');
    expect(screen.getByText('Go')).toBeInTheDocument();
    eingriff = undefined;
    await user.click(screen.getByRole('button', { name: 'Nochmals speichern' }));
    await waitFor(() => expect(screen.queryByText('Nicht gespeichert')).not.toBeInTheDocument());
    expect(letztesPut().kenntnisse.map((k) => k.name)).toContain('Go');
  });

  it('nimmt die Anzeige zurück, wenn der Server die Änderung ablehnt', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('React');
    eingriff = (m) => (m === 'PUT' ? json(422, { fehler: 'Go ist ungültig' }) : undefined);
    await user.type(screen.getByRole('textbox', { name: 'Kenntnis hinzufügen' }), 'Go{Enter}');
    expect(await screen.findByText('Go ist ungültig')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Go entfernen' })).not.toBeInTheDocument());
  });
});

describe('Erfahrung und Angaben', () => {
  it('fügt eine Station im Dialog hinzu und verlangt eine Aufgabe', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('Applikationsentwicklung');
    await user.click(screen.getByRole('button', { name: 'Station hinzufügen' }));
    const dialog = screen.getByRole('dialog', { name: 'Station hinzufügen' });
    await user.click(within(dialog).getByRole('button', { name: 'Hinzufügen' }));
    expect(within(dialog).getByText('Schreib, was du gemacht hast.')).toBeInTheDocument();
    expect(schreibend()).toEqual([]);
    await user.type(within(dialog).getByLabelText('Aufgabe'), 'Web-Entwicklung');
    await user.type(within(dialog).getByLabelText('Zeitraum'), '2025–2026');
    await user.click(within(dialog).getByRole('button', { name: 'Hinzufügen' }));
    await waitFor(() => expect(letztesPut().erfahrung.at(-1)).toEqual({ zeitraum: '2025–2026', aufgabe: 'Web-Entwicklung', betrieb: '' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('bearbeitet eine Station und entfernt sie mit Rückgängig', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('Applikationsentwicklung');
    await user.click(screen.getByRole('button', { name: 'Applikationsentwicklung bearbeiten' }));
    const dialog = screen.getByRole('dialog', { name: 'Station bearbeiten' });
    const betrieb = within(dialog).getByLabelText('Betrieb und Ort');
    await user.clear(betrieb);
    await user.type(betrieb, 'Neue AG');
    await user.click(within(dialog).getByRole('button', { name: 'Speichern' }));
    await waitFor(() => expect(letztesPut().erfahrung[0]?.betrieb).toBe('Neue AG'));

    await user.click(screen.getByRole('button', { name: 'Applikationsentwicklung bearbeiten' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Entfernen' }));
    await waitFor(() => expect(letztesPut().erfahrung).toEqual([]));
    await user.click(screen.getByRole('button', { name: 'Rückgängig' }));
    await waitFor(() => expect(letztesPut().erfahrung).toHaveLength(1));
  });

  it('prüft die E-Mail-Adresse und speichert erst, wenn sie stimmt', async () => {
    const user = userEvent.setup();
    zeige();
    await screen.findByText('max@example.ch');
    await user.click(screen.getByRole('button', { name: 'Bearbeiten' }));
    const mail = screen.getByLabelText('E-Mail');
    await user.clear(mail);
    await user.type(mail, 'max.example.ch');
    await user.click(screen.getByRole('button', { name: 'Fertig' }));
    expect(screen.getByText(/fehlt das @, zum Beispiel robin@example\.ch/)).toBeInTheDocument();
    expect(mail).toHaveAttribute('aria-invalid', 'true');
    expect(mail).toHaveFocus();
    expect(schreibend()).toEqual([]);
    await user.clear(mail);
    await user.type(mail, 'max@beispiel.ch');
    await user.click(screen.getByRole('button', { name: 'Fertig' }));
    await waitFor(() => expect(letztesPut().angaben.email).toBe('max@beispiel.ch'));
    expect(screen.queryByRole('button', { name: 'Fertig' })).not.toBeInTheDocument();
  });
});

describe('Lebenslauf', () => {
  it('lädt hoch, zeigt die Unterschiede und übernimmt die gewählten', async () => {
    const user = userEvent.setup();
    const { container } = zeige();
    await screen.findByText('React');
    await user.upload(dateiFeld(container), datei());

    const karte = (await screen.findByRole('heading', { name: 'Neues aus deinem Lebenslauf' })).closest('section')!;
    const post = aufrufe.find(([m, u]) => m === 'POST' && u === '/api/v1/profile/upload')!;
    expect((post[2] as FormData).get('datei')).toBeInstanceOf(File);
    expect(within(karte).getAllByRole('checkbox')).toHaveLength(3);
    expect(within(karte).getByText('Python: neu «Im Alltag»')).toBeInTheDocument();
    expect(within(karte).getByText('Erfahrung')).toBeInTheDocument();
    // Das Profil ist unverändert, bis der Nutzer übernimmt.
    expect(schreibend().filter(([m]) => m === 'PUT')).toEqual([]);

    await user.click(within(karte).getByRole('checkbox', { name: /Web-Entwicklung/ }));
    await user.click(within(karte).getByRole('button', { name: '2 übernehmen' }));
    await waitFor(() => expect(aufrufe.find(([, u]) => u === '/api/v1/profile/apply')).toEqual(['POST', '/api/v1/profile/apply', { upload_id: 7, ids: ['k:go', 's:python'] }]));
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Neues aus deinem Lebenslauf' })).not.toBeInTheDocument());
    expect(screen.getByText('2 Unterschiede übernommen.')).toBeInTheDocument();
    expect(screen.getByText('Lebenslauf.md')).toBeInTheDocument();
  });

  it('«Alle übernehmen» und «Nichts übernehmen»', async () => {
    const user = userEvent.setup();
    const { container } = zeige();
    await screen.findByText('React');
    await user.upload(dateiFeld(container), datei());
    await user.click(await screen.findByRole('button', { name: 'Alle 3 übernehmen' }));
    await waitFor(() => expect(aufrufe.find(([, u]) => u === '/api/v1/profile/apply')![2]).toEqual({ upload_id: 7, ids: ['k:go', 's:python', 'e:web'] }));

    await user.upload(dateiFeld(container), datei('zweiter.md'));
    await user.click(await screen.findByRole('button', { name: 'Nichts übernehmen' }));
    await waitFor(() => expect(aufrufe.filter(([, u]) => u === '/api/v1/profile/apply').at(-1)![2]).toEqual({ upload_id: 7, ids: [] }));
    expect(await screen.findByText('Es wurde nichts übernommen.')).toBeInTheDocument();
  });

  it('sagt «Keine Unterschiede», wenn der Lebenslauf nichts Neues bringt', async () => {
    const user = userEvent.setup();
    stand = neuerStand(PROFIL, { lebenslauf: { typ: 'pdf', groesse: 1000, hochgeladen: '2026-12-01T10:00:00Z' } });
    eingriff = (_m, u) => {
      if (u !== '/api/v1/profile/upload') return undefined;
      stand = { ...stand, lebenslauf: { typ: 'md', groesse: 500, hochgeladen: '2026-12-22T10:00:00Z' } };
      return json(200, stand);
    };
    const { container } = zeige();
    await screen.findByText('Lebenslauf.pdf');
    await user.upload(dateiFeld(container), datei());
    expect(await screen.findByText('Keine Unterschiede zum Profil. Es bleibt, wie es ist.')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Neues aus deinem Lebenslauf' })).not.toBeInTheDocument();
  });

  it('zeigt den Text des Servers, wenn er die Datei ablehnt, und lässt es nochmals versuchen', async () => {
    const user = userEvent.setup();
    eingriff = (_m, u) => (u === '/api/v1/profile/upload' ? json(422, { fehler: 'Datei nicht lesbar. Nimm ein PDF oder Word mit Text.' }) : undefined);
    const { container } = zeige();
    await screen.findByText('React');
    await user.upload(dateiFeld(container), datei('scan.pdf', '%PDF-'));
    const alarm = await screen.findByRole('alert');
    expect(alarm).toHaveTextContent('Datei nicht lesbar');
    expect(alarm).toHaveTextContent('Nimm ein PDF oder Word mit Text.');
    expect(screen.getByRole('button', { name: 'Datei wählen' })).toBeInTheDocument();
  });

  it('prüft Typ und Grösse schon im Browser und schickt nichts', async () => {
    const { container } = zeige();
    await screen.findByText('React');
    fireEvent.change(dateiFeld(container), { target: { files: [datei('virus.exe', 'MZ')] } });
    expect(await screen.findByRole('alert')).toHaveTextContent('Dateityp nicht erlaubt');
    const gross = new File([new Uint8Array(2 * 1024 * 1024 + 1)], 'cv.pdf');
    fireEvent.change(dateiFeld(container), { target: { files: [gross] } });
    expect(await screen.findByText('Datei zu gross')).toBeInTheDocument();
    expect(screen.getByText('Die Datei ist grösser als 2 MB.')).toBeInTheDocument();
    expect(schreibend()).toEqual([]);
  });

  it('zeigt «wird gelesen» und lässt das Hochladen abbrechen', async () => {
    const user = userEvent.setup();
    eingriff = (_m, u) => (u === '/api/v1/profile/upload' ? new Promise<Response>(() => {}) : undefined);
    const { container } = zeige();
    await screen.findByText('React');
    await user.upload(dateiFeld(container), datei());
    const karte = screen.getByText('Lebenslauf wird gelesen').closest('section')!;
    expect(within(karte).getByText('Dauert ein paar Sekunden.')).toBeInTheDocument();
    await user.click(within(karte).getByRole('button', { name: 'Abbrechen' }));
    expect(screen.queryByText('Lebenslauf wird gelesen')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Datei wählen' })).toBeInTheDocument();
  });

  it('nimmt eine hineingezogene Datei an', async () => {
    const { container } = zeige();
    await screen.findByText('React');
    const karte = screen.getByRole('heading', { name: 'Lebenslauf' }).closest('section')!;
    fireEvent.drop(karte, { dataTransfer: { files: [datei()] } });
    expect(await screen.findByRole('heading', { name: 'Neues aus deinem Lebenslauf' })).toBeInTheDocument();
    expect(container).toBeTruthy();
  });

  it('bietet den Lebenslauf zum Herunterladen an, ohne den Dateinamen des Nutzers', async () => {
    stand = neuerStand(PROFIL, { lebenslauf: { typ: 'docx', groesse: 1000, hochgeladen: '2026-12-01T10:00:00Z' } });
    zeige();
    const link = await screen.findByRole('link', { name: 'Lebenslauf herunterladen' });
    expect(link).toHaveAttribute('href', '/api/v1/profile/cv');
    expect(screen.getByText('Lebenslauf.docx')).toBeInTheDocument();
    expect(screen.getByText('3 Kenntnisse für den Match')).toBeInTheDocument();
  });
});
