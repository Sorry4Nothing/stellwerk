import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { json, neuerServer, patches, zeige } from '../karte/harness';
import { einstellungen, karte, treffer } from '../karte/testdaten';
import EinstellungenSeite from './index';

let server: ReturnType<typeof neuerServer>;
function start(ueber: Parameters<typeof neuerServer>[0] = {}) {
  server = neuerServer(ueber);
  vi.stubGlobal('fetch', server.fetch);
  return zeige(<EinstellungenSeite />);
}
afterEach(() => vi.unstubAllGlobals());

describe('Einstellungen', () => {
  it('zeigt alle Angaben auf einer Seite', async () => {
    start({ karte: karte([treffer(1)]) });
    expect(await screen.findByLabelText('Zuhause')).toHaveValue('Beispielweg 1, Beispieldorf');
    expect(screen.getByText('Gefunden: Beispielweg 1, Beispieldorf, Schweiz')).toBeInTheDocument();
    expect(screen.getByRole('slider', { name: 'Umkreis in Kilometern' })).toHaveValue('18');
    expect(screen.getByRole('button', { name: 'Stichwort «Support» entfernen' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Ausschluss «Senior» entfernen' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: '80–100 %' })).toBeChecked();
    expect(screen.getByLabelText('Start frühestens')).toHaveValue('01.02.2027');
    expect(screen.getByRole('switch', { name: 'Tägliche Suche' })).toBeChecked();
    expect(screen.getByText('Jeden Tag um 06:00')).toBeInTheDocument();
    expect(screen.getByText('Zugang aktiv')).toBeInTheDocument();
    expect(screen.getByText(/Letzter Zugriff 22\.12\.2026/)).toBeInTheDocument();
    expect(screen.getByText('Automatisch gespeichert')).toBeInTheDocument();
    expect(await screen.findByRole('group', { name: /Karte mit deinem Zuhause und 1 Stelle/ })).toBeInTheDocument();
  });

  it('zeigt den Ladezustand', () => {
    server = neuerServer();
    server.fetch.mockImplementation(() => new Promise(() => undefined));
    vi.stubGlobal('fetch', server.fetch);
    zeige(<EinstellungenSeite />);
    expect(screen.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeInTheDocument();
    expect(screen.getByText('Wird geladen')).toBeInTheDocument();
  });

  it('speichert den Umkreis automatisch und zeigt «Gespeichert»', async () => {
    start();
    const regler = await screen.findByRole('slider', { name: 'Umkreis in Kilometern' });
    fireEvent.change(regler, { target: { value: '20' } });
    expect(regler).toHaveValue('20');
    expect(screen.getByRole('group', { name: /Umkreis von 20 Kilometern/ })).toBeInTheDocument(); // die Karte reagiert sofort
    expect(await screen.findByText('Gespeichert', {}, { timeout: 3000 })).toBeInTheDocument();
    expect(patches(server)).toEqual([{ umkreis_km: 20 }]);
  });

  it('erzeugt Dossiers auf Wunsch selbst, Vorgabe 80, und führt zu «Meine Angaben»', async () => {
    start();
    const schalter = await screen.findByRole('switch', { name: 'Dossiers selbst erzeugen' });
    expect(schalter).not.toBeChecked();
    expect(screen.getByText(/Höchstens 20 pro Tag, beste zuerst/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Meine Angaben bearbeiten' })).toHaveAttribute('href', '/einstellungen/angaben');
    fireEvent.click(schalter);
    await waitFor(() => expect(patches(server)).toEqual([{ dossiers_ab_match: 80 }]), { timeout: 3000 });
    fireEvent.change(screen.getByRole('slider', { name: 'Dossiers ab diesem Match' }), { target: { value: '90' } });
    expect(screen.getByText('Ab 90 % Match')).toBeInTheDocument();
    await waitFor(() => expect(patches(server)[1]).toEqual({ dossiers_ab_match: 90 }), { timeout: 3000 });
    fireEvent.click(schalter);
    await waitFor(() => expect(patches(server)[2]).toEqual({ dossiers_ab_match: 0 }), { timeout: 3000 });
  });

  it('bearbeitet Floskeln und gesperrte Wörter, ein Minus hat dort keine Bedeutung', async () => {
    start({ einst: { ...einstellungen(), floskeln: ['mit grosser Freude'], sperrwoerter: [] } });
    await userEvent.type(await screen.findByLabelText('Gesperrtes Wort hinzufügen'), '-dynamisch{Enter}');
    await waitFor(() => expect(patches(server)).toEqual([{ sperrwoerter: ['-dynamisch'] }]), { timeout: 3000 });
    await userEvent.click(screen.getByRole('button', { name: 'Floskel «mit grosser Freude» entfernen' }));
    await waitFor(() => expect(patches(server)[1]).toEqual({ floskeln: [] }), { timeout: 3000 });
  });

  it('fasst schnelle Änderungen zu einer Anfrage zusammen', async () => {
    start();
    // Ohne Pause dazwischen: auf einem ausgelasteten Rechner lägen sonst zwei Anfragen vor.
    fireEvent.click(await screen.findByRole('radio', { name: '60–100 %' }));
    fireEvent.click(screen.getByRole('switch', { name: 'Tägliche Suche' }));
    await screen.findByText('Gespeichert', {}, { timeout: 3000 });
    expect(patches(server)).toEqual([{ pensum_min: 60, suche: { aktiv: false } }]);
    expect(screen.getByText('Ausgeschaltet')).toBeInTheDocument();
  });

  it('legt die Standard-Beilagen fest', async () => {
    const user = userEvent.setup();
    start({ ablage: { eingerichtet: true, erreichbar: true, geprueft: null, offen: 0, fehler: '', beilagen: [{ name: 'Diplom.pdf', typ: 'pdf', groesse: 5000 }] } });
    await user.click(await screen.findByRole('checkbox', { name: /Diplom\.pdf/ }));
    await waitFor(() => expect(patches(server)).toEqual([{ beilagen_standard: ['Diplom.pdf'] }]));
  });

  it('speichert das Monatsziel und lehnt Zahlen über 100 ab', async () => {
    const user = userEvent.setup();
    start();
    const feld = await screen.findByLabelText('Monatsziel, Bewerbungen pro Monat');
    expect(feld).toHaveValue('10');
    await user.clear(feld);
    await user.type(feld, '101');
    expect(screen.getByText('Schreib eine ganze Zahl von 0 bis 100.')).toBeInTheDocument();
    await user.clear(feld);
    await user.type(feld, '12');
    await waitFor(() => expect(patches(server).at(-1)).toEqual({ monatsziel: 12 }));
  });

  it('meldet eine Ablage, die nicht erreichbar ist', async () => {
    start({ ablage: { eingerichtet: true, erreichbar: false, geprueft: null, offen: 0, fehler: '', beilagen: [] } });
    expect(await screen.findByText('Ablage nicht erreichbar')).toBeInTheDocument();
  });

  it('fügt ein Stichwort hinzu und entfernt eines', async () => {
    const user = userEvent.setup();
    start();
    await user.type(await screen.findByLabelText('Stichwort hinzufügen'), 'React{Enter}');
    await user.click(screen.getByRole('button', { name: 'Ausschluss «Senior» entfernen' }));
    await screen.findByText('Gespeichert', {}, { timeout: 3000 });
    expect(patches(server).at(-1)).toEqual({ stichwoerter: ['Entwicklung', 'Support', 'React'] });
  });

  it('lehnt ein doppeltes Stichwort still ab und kürzt nichts heimlich', async () => {
    const user = userEvent.setup();
    start();
    await user.type(await screen.findByLabelText('Stichwort hinzufügen'), 'support{Enter}');
    expect(screen.getAllByRole('listitem').filter((li) => /Support/i.test(li.textContent ?? ''))).toHaveLength(1);
    await user.type(screen.getByLabelText('Stichwort hinzufügen'), 'x'.repeat(41) + '{Enter}');
    expect(await screen.findByText(/zu lang/)).toBeInTheDocument();
  });

  it('Adresse ändern: erst beim Bestätigen, einmal', async () => {
    const user = userEvent.setup();
    start();
    const feld = await screen.findByLabelText('Zuhause');
    await user.clear(feld);
    await user.type(feld, 'Neuweg 5, Musterstadt');
    expect(patches(server)).toEqual([]); // nicht bei jedem Buchstaben
    await user.type(feld, '{Enter}');
    expect(await screen.findByText('Gefunden: Neuweg 5, Musterstadt, Schweiz')).toBeInTheDocument();
    expect(patches(server)).toEqual([{ adresse: 'Neuweg 5, Musterstadt' }]);
  });

  it('Adresse nicht gefunden: Fehler am Feld, Eingabe bleibt', async () => {
    const user = userEvent.setup();
    start({ patch: () => json(422, { fehler: 'Adresse nicht gefunden' }) });
    const feld = await screen.findByLabelText('Zuhause');
    await user.clear(feld);
    await user.type(feld, 'Dorfgasse 999{Enter}');
    expect(await screen.findByText(/Diese Adresse finde ich nicht\. Prüf Strasse und Ort/)).toBeInTheDocument();
    expect(feld).toBeInvalid();
    expect(feld).toHaveValue('Dorfgasse 999');
  });

  it('Datum falsch: sagt, wie es richtig geht, und speichert nichts', async () => {
    const user = userEvent.setup();
    start();
    const feld = await screen.findByLabelText('Start frühestens');
    await user.clear(feld);
    await user.type(feld, '31.02.2027');
    await user.tab();
    expect(await screen.findByText('Diesen Tag gibt es nicht. Schreib das Datum so: 01.02.2027.')).toBeInTheDocument();
    expect(feld).toBeInvalid();
    await new Promise((r) => setTimeout(r, 700));
    expect(patches(server)).toEqual([]);
    await user.clear(feld);
    await user.type(feld, '15.03.2027');
    await waitFor(() => expect(patches(server)).toEqual([{ start_datum: '2027-03-15' }]), { timeout: 3000 });
    expect(screen.queryByText(/Diesen Tag gibt es nicht/)).toBeNull();
  });

  it('Tägliche Suche: Uhrzeit hinzufügen und entfernen', async () => {
    const user = userEvent.setup();
    start();
    const zeit = await screen.findByLabelText('Uhrzeit hinzufügen');
    await user.type(zeit, '18:30');
    await user.click(screen.getByRole('button', { name: 'Hinzufügen' }));
    expect(screen.getByText('Jeden Tag um 06:00 und 18:30')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '06:00 entfernen' }));
    await screen.findByText('Gespeichert', {}, { timeout: 3000 });
    expect(patches(server).at(-1)).toEqual({ suche: { zeiten: ['18:30'] } });
    // Die letzte Uhrzeit lässt sich nicht entfernen: dafür gibt es den Schalter.
    expect(screen.getByRole('button', { name: '18:30 entfernen' })).toBeDisabled();
  });

  it('Tägliche Suche: eine unmögliche Uhrzeit lässt sich nicht hinzufügen', async () => {
    const user = userEvent.setup();
    start();
    const zeit = await screen.findByLabelText('Uhrzeit hinzufügen');
    await user.type(zeit, '2561');
    expect(zeit).toHaveValue('25:61');
    expect(zeit).toBeInvalid();
    expect(screen.getByRole('button', { name: 'Hinzufügen' })).toBeDisabled();
  });

  it('Verbindung zu Claude: Zugang nicht aktiv', async () => {
    start({ einst: einstellungen({ claude: { port_aktiv: false, zuletzt: null } }) });
    expect(await screen.findByText('Zugang nicht aktiv')).toBeInTheDocument();
    expect(screen.getByText(/Mit STELLWERK_API_ADRESSE schaltest du ihn ein/)).toBeInTheDocument();
  });

  it('Verbindung zu Claude: «Prüfen» holt den Stand neu', async () => {
    const user = userEvent.setup();
    start({ einst: einstellungen({ claude: { port_aktiv: true, zuletzt: null } }) });
    expect(await screen.findByText('Claude hat noch nicht zugegriffen.')).toBeInTheDocument();
    server.einst = einstellungen({ claude: { port_aktiv: true, zuletzt: '2026-12-22T11:00:00Z' } });
    await user.click(screen.getByRole('button', { name: 'Prüfen' }));
    expect(await screen.findByText(/Letzter Zugriff 22\.12\.2026/)).toBeInTheDocument();
  });

  it('Nicht gespeichert: Meldung, Änderung bleibt, «Nochmals speichern» sendet sie erneut', async () => {
    const user = userEvent.setup();
    start();
    await screen.findByRole('heading', { level: 1, name: 'Einstellungen' });
    const echt = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (url: string, init?: RequestInit) => {
      if (init?.method === 'PATCH') throw new TypeError('offline');
      return echt(url, init);
    });
    await user.click(screen.getByRole('radio', { name: '100 %' }));
    const meldung = await screen.findByRole('alert', {}, { timeout: 3000 });
    expect(within(meldung).getByRole('heading', { name: 'Nicht gespeichert' })).toBeInTheDocument();
    expect(within(meldung).getByText(/Der Server hat nicht geantwortet\. Deine Änderung bleibt hier stehen\./)).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: '100 %' })).toBeChecked();
    server.fetch.mockImplementation(echt);
    await user.click(within(meldung).getByRole('button', { name: 'Nochmals speichern' }));
    expect(await screen.findByText('Gespeichert')).toBeInTheDocument();
    expect(patches(server).at(-1)).toEqual({ pensum_min: 100 });
  });

  it('eine abgelehnte Eingabe springt zurück und zeigt den Grund', async () => {
    const user = userEvent.setup();
    start({ patch: () => json(422, { fehler: 'Pensum muss 0, 60, 80 oder 100 sein' }) });
    await user.click(await screen.findByRole('radio', { name: '100 %' }));
    expect(await screen.findByText('Pensum muss 0, 60, 80 oder 100 sein', {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: '80–100 %' })).toBeChecked();
    expect(screen.queryByRole('button', { name: 'Nochmals speichern' })).toBeNull();
  });

  it('speichert wartende Änderungen, wenn man die Seite verlässt', async () => {
    const user = userEvent.setup();
    const { unmount } = start();
    await user.click(await screen.findByRole('radio', { name: '60–100 %' }));
    unmount();
    expect(patches(server)).toEqual([{ pensum_min: 60 }]);
  });

  it('Einstellungen nicht geladen: Fehler mit «Nochmals versuchen»', async () => {
    server = neuerServer();
    server.fetch.mockResolvedValue(json(500, { fehler: 'Interner Fehler' }));
    vi.stubGlobal('fetch', server.fetch);
    zeige(<EinstellungenSeite />);
    expect(await screen.findByRole('heading', { name: 'Einstellungen nicht geladen' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Nochmals versuchen' })).toBeInTheDocument();
  });
});
