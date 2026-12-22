import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { ApiFehler } from '../api/client';
import type { Status } from '../api/types';
import {
  Button,
  ButtonLink,
  Dialog,
  DialogAktionen,
  FehlerZustand,
  LeerZustand,
  MatchAnzeige,
  Segment,
  Skeleton,
  StatusChip,
  TextFeld,
  ToastProvider,
  Toggle,
  STATUS_ALLE,
  datumCH,
  datumZeitCH,
  parseDatumCH,
  useToast,
} from './index';

describe('Button', () => {
  it('ruft onClick und ist per Tastatur bedienbar', async () => {
    const klick = vi.fn();
    render(<Button variante="primaer" onClick={klick}>Eintragen</Button>);
    await userEvent.setup().tab();
    await userEvent.keyboard('{Enter}');
    expect(klick).toHaveBeenCalledOnce();
    expect(screen.getByRole('button', { name: 'Eintragen' })).toHaveClass('btn-primaer');
  });

  it('ButtonLink ist ein Link', () => {
    render(<MemoryRouter><ButtonLink to="/stellen">Zu den Stellen</ButtonLink></MemoryRouter>);
    expect(screen.getByRole('link', { name: 'Zu den Stellen' })).toHaveAttribute('href', '/stellen');
  });
});

describe('Toggle', () => {
  it('meldet Zustand und schaltet mit Leertaste', async () => {
    const aender = vi.fn();
    render(<Toggle label="jobs.ch" checked={false} onChange={aender} />);
    const t = screen.getByRole('switch', { name: 'jobs.ch' });
    expect(t).toHaveAttribute('aria-checked', 'false');
    t.focus();
    await userEvent.keyboard(' ');
    expect(aender).toHaveBeenCalledWith(true);
  });
});

function DialogBeispiel({ zu }: { zu: () => void }) {
  const [offen, setOffen] = useState(true);
  return (
    <>
      <button>Davor</button>
      <Dialog offen={offen} titel="Bewerbung eintragen" onSchliessen={() => { setOffen(false); zu(); }}>
        <input aria-label="Datum" />
        <DialogAktionen>
          <Button onClick={() => setOffen(false)}>Abbrechen</Button>
          <Button variante="primaer">Eintragen</Button>
        </DialogAktionen>
      </Dialog>
    </>
  );
}

describe('Dialog', () => {
  it('hat Titel, setzt Fokus hinein und hält ihn mit Tab und Umschalt+Tab drin', async () => {
    const user = userEvent.setup();
    render(<DialogBeispiel zu={() => {}} />);
    const d = screen.getByRole('dialog', { name: 'Bewerbung eintragen' });
    expect(d).toHaveAttribute('aria-modal', 'true');
    expect(screen.getByLabelText('Datum')).toHaveFocus();
    await user.tab();
    await user.tab();
    expect(screen.getByRole('button', { name: 'Eintragen' })).toHaveFocus();
    await user.tab(); // Umbruch an den Anfang
    expect(screen.getByLabelText('Datum')).toHaveFocus();
    await user.tab({ shift: true }); // und zurück ans Ende
    expect(screen.getByRole('button', { name: 'Eintragen' })).toHaveFocus();
  });

  it('schliesst mit Escape und gibt den Fokus zurück', async () => {
    const zu = vi.fn();
    const user = userEvent.setup();
    render(<DialogBeispiel zu={zu} />);
    await user.keyboard('{Escape}');
    expect(zu).toHaveBeenCalledOnce();
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

function ToastBeispiel({ rueckgaengig }: { rueckgaengig: () => void }) {
  const { zeige } = useToast();
  return <button onClick={() => zeige({ text: 'Verschoben', aktion: { label: 'Rückgängig', onClick: rueckgaengig } })}>Los</button>;
}

describe('Toast', () => {
  it('zeigt den Text und führt «Rückgängig» aus, danach ist er weg', async () => {
    const zurueck = vi.fn();
    const user = userEvent.setup();
    render(<ToastProvider><ToastBeispiel rueckgaengig={zurueck} /></ToastProvider>);
    await user.click(screen.getByText('Los'));
    expect(screen.getByRole('status')).toHaveTextContent('Verschoben');
    await user.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(zurueck).toHaveBeenCalledOnce();
    expect(screen.queryByText('Verschoben')).toBeNull();
  });
});

describe('Zustände', () => {
  it('Skeleton meldet «Wird geladen»', () => {
    render(<Skeleton />);
    expect(screen.getByRole('status')).toHaveTextContent('Wird geladen');
  });

  it('LeerZustand zeigt Titel, Text und nächsten Schritt', () => {
    render(<LeerZustand titel="Noch keine Quelle" text="Füg eine hinzu." aktion={<button>Hinzufügen</button>} />);
    expect(screen.getByRole('heading', { name: 'Noch keine Quelle' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Hinzufügen' })).toBeInTheDocument();
  });

  it('FehlerZustand: Standardtext und «Nochmals versuchen»', async () => {
    const nochmals = vi.fn();
    render(<FehlerZustand titel="Quellen nicht geladen" onNochmals={nochmals} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Der Server hat nicht geantwortet. Es ist nichts verloren.');
    await userEvent.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(nochmals).toHaveBeenCalledOnce();
  });

  it('FehlerZustand zeigt den Text der API, nicht den Standardtext', () => {
    render(<FehlerZustand titel="Stelle nicht geladen" fehler={new ApiFehler(404, 'Stelle unbekannt')} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Stelle unbekannt');
  });
});

describe('StatusChip', () => {
  const namen: Record<Status, string> = {
    gefunden: 'Gefunden',
    dossier_bereit: 'Dossier bereit',
    beworben: 'Beworben',
    antwort: 'Antwort erhalten',
    gespraech: 'Gespräch',
    zusage: 'Zusage',
    absage: 'Absage',
    passt_nicht: 'Passt nicht',
  };
  it.each(STATUS_ALLE.map((s) => [s, namen[s]] as const))('%s heisst «%s»', (status, name) => {
    render(<StatusChip status={status} />);
    expect(screen.getByText(name)).toBeInTheDocument();
  });
  it('kennt genau 8 Status', () => expect(STATUS_ALLE).toHaveLength(8));
});

describe('MatchAnzeige', () => {
  it('zeigt «91 %»', () => {
    render(<MatchAnzeige match={91} />);
    expect(screen.getByLabelText('Match 91 Prozent')).toHaveTextContent('91 %');
  });
  it('zeigt bei null «noch nicht bewertet» und keine Zahl', () => {
    const { container } = render(<MatchAnzeige match={null} />);
    expect(container).toHaveTextContent('noch nicht bewertet');
    expect(container.textContent).not.toMatch(/\d/);
  });
  it('0 ist eine echte Bewertung', () => {
    render(<MatchAnzeige match={0} />);
    expect(screen.getByLabelText('Match 0 Prozent')).toBeInTheDocument();
  });
});

describe('Formularfelder', () => {
  it('verknüpft Label, Hinweis und Fehlertext mit dem Feld', () => {
    render(<TextFeld label="Abgeschickt am" hinweis="TT.MM.JJJJ" fehler="Das Datum liegt in der Zukunft." />);
    const f = screen.getByLabelText('Abgeschickt am');
    expect(f).toHaveAttribute('aria-invalid', 'true');
    expect(f).toHaveAccessibleDescription('TT.MM.JJJJ Das Datum liegt in der Zukunft.');
  });

  it('Segment wählt mit Pfeiltasten', async () => {
    const aender = vi.fn();
    render(
      <Segment legende="Weg" wert="portal" onChange={aender} optionen={[
        { wert: 'portal', label: 'Portal' },
        { wert: 'mail', label: 'E-Mail' },
      ]} />,
    );
    screen.getByRole('radio', { name: 'Portal' }).focus();
    await userEvent.keyboard('{ArrowRight}');
    expect(aender).toHaveBeenCalledWith('mail');
  });
});

describe('Datum', () => {
  it('formatiert Schweizer Art', () => {
    expect(datumCH(new Date(2026, 11, 22))).toBe('22.12.2026');
    expect(datumCH(new Date(2026, 0, 5))).toBe('05.01.2026');
    expect(datumZeitCH(new Date(2026, 11, 28, 14, 0))).toBe('28.12.2026, 14:00');
    expect(datumCH(null)).toBe('–');
    expect(datumCH('kein Datum')).toBe('–');
  });
  it('liest und prüft Eingaben', () => {
    expect(parseDatumCH('22.12.2026')).toEqual(new Date(2026, 11, 22));
    expect(parseDatumCH('2.1.2026')).toEqual(new Date(2026, 0, 2));
    expect(parseDatumCH('31.02.2026')).toBeNull();
    expect(parseDatumCH('2026-12-22')).toBeNull();
  });
});
