import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Ablage, BeilagenWahl } from '../../api';
import { BeilagenBlock } from './Beilagen';
import { apiErsatz, json } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

const ABLAGE: Ablage = {
  eingerichtet: true,
  erreichbar: true,
  geprueft: '2026-12-28T10:00:00Z',
  offen: 0,
  fehler: '',
  beilagen: [
    { name: 'Diplom.pdf', typ: 'pdf', groesse: 2_400_000 },
    { name: 'Zeugnis.jpg', typ: 'jpg', groesse: 340_000 },
  ],
};

function start(ablage: Partial<Ablage> = {}, wahl: BeilagenWahl = { namen: [], herkunft: 'keine' }, pdf = json(200, { version: 2, groesse: 3_100_000, gross: false, sha256: 'x', beilagen: ['Diplom.pdf'] })) {
  const stand = { ablage: { ...ABLAGE, ...ablage }, wahl };
  const aufrufe = apiErsatz((a) => {
    if (a.pfad === '/ablage') return json(200, stand.ablage);
    if (a.pfad === '/jobs/1/beilagen') {
      if (a.methode === 'PUT') {
        const { namen } = a.body as { namen: string[] | null };
        stand.wahl = namen ? { namen, herkunft: 'eigene' } : { namen: ['Diplom.pdf'], herkunft: 'standard' };
      }
      return json(200, stand.wahl);
    }
    if (a.pfad === '/jobs/1/bewerbung') return pdf;
    return undefined;
  });
  render(<BeilagenBlock jobId={1} version={2} />);
  return { aufrufe, stand };
}

describe('Beilagen', () => {
  it('wählt Beilagen, auch schnell hintereinander, und geht zurück zum Standard', async () => {
    const user = userEvent.setup();
    const { aufrufe } = start();
    await user.click(await screen.findByRole('checkbox', { name: /Zeugnis\.jpg 340/ }));
    await user.click(screen.getByRole('checkbox', { name: /Diplom\.pdf 2\.4/ }));
    await waitFor(() => expect(aufrufe.filter((a) => a.methode === 'PUT').map((a) => a.body)).toEqual([{ namen: ['Zeugnis.jpg'] }, { namen: ['Diplom.pdf', 'Zeugnis.jpg'] }]));
    await user.click(await screen.findByRole('button', { name: 'Standard verwenden' }));
    expect(await screen.findByText('Standard für IT-Stellen aus den Einstellungen.')).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: /Zeugnis/ })).not.toBeChecked();
  });

  it('erstellt die PDF, zeigt die Grösse und verwirft sie nach einer Änderung', async () => {
    const user = userEvent.setup();
    start({}, { namen: ['Diplom.pdf'], herkunft: 'eigene' });
    await user.click(await screen.findByRole('button', { name: 'Bewerbung als PDF erstellen' }));
    const link = await screen.findByRole('link', { name: 'Bewerbung laden' });
    expect(link).toHaveAttribute('href', '/api/v1/jobs/1/dossier/2/bewerbung-pdf');
    expect(link.parentElement).toHaveTextContent(/PDF, 3\.1.MB, 1 Beilage/);
    expect(screen.queryByText(/Datei ist gross/)).not.toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: /Zeugnis/ }));
    expect(screen.queryByRole('link', { name: 'Bewerbung laden' })).not.toBeInTheDocument();
  });

  it('warnt ab 10 MB', async () => {
    const user = userEvent.setup();
    start({}, undefined, json(200, { version: 2, groesse: 12_000_000, gross: true, sha256: 'x', beilagen: [] }));
    await user.click(await screen.findByRole('button', { name: 'Bewerbung als PDF erstellen' }));
    expect(await screen.findByText(/lehnen Mails ab 10 MB ab/)).toBeInTheDocument();
  });

  it('nennt den Grund, wenn die PDF scheitert', async () => {
    const user = userEvent.setup();
    start({}, undefined, json(422, { fehler: '«Diplom.pdf» ist mit einem Passwort geschützt' }));
    await user.click(await screen.findByRole('button', { name: 'Bewerbung als PDF erstellen' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('«Diplom.pdf» ist mit einem Passwort geschützt');
  });

  it('meldet eine Ablage, die nicht erreichbar ist, und prüft auf Wunsch neu', async () => {
    const user = userEvent.setup();
    const { stand } = start({ erreichbar: false, offen: 2, beilagen: [] }, { namen: ['Diplom.pdf'], herkunft: 'eigene' });
    expect(await screen.findByText(/nicht erreichbar\. Gewählt: Diplom\.pdf/)).toBeInTheDocument();
    expect(screen.getByText(/2 Dossiers warten auf die Kopie/)).toBeInTheDocument();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    stand.ablage = ABLAGE;
    await user.click(screen.getByRole('button', { name: 'Ablage nochmals prüfen' }));
    expect(await screen.findByRole('checkbox', { name: /Diplom/ })).toBeChecked();
  });

  it('zeigt eine gewählte Datei, die fehlt, und lässt sie abwählen', async () => {
    const user = userEvent.setup();
    const { aufrufe } = start({}, { namen: ['Weg.pdf', 'Diplom.pdf'], herkunft: 'eigene' });
    await user.click(await screen.findByRole('checkbox', { name: /Weg\.pdf liegt nicht mehr/ }));
    await waitFor(() => expect(aufrufe.at(-1)?.body).toEqual({ namen: ['Diplom.pdf'] }));
  });

  it('zeigt ohne eingerichtete Ablage nichts', async () => {
    start({ eingerichtet: false, erreichbar: false, beilagen: [] });
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Beilagen' })).not.toBeInTheDocument());
  });
});
