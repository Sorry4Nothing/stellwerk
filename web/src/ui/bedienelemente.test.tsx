import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { Auswahl, Dialog, Haken, SuchFeld, TextBereich, TextFeld } from './index';

const FARBEN = [
  { wert: 'rot', label: 'Rot' },
  { wert: 'gruen', label: 'Grün' },
  { wert: 'gelb', label: 'Gelb' },
  { wert: 'blau', label: 'Blau' },
] as const;

function Beispiel({ start = 'rot', onWert, ...rest }: { start?: string; onWert?: (w: string) => void } & Partial<Parameters<typeof Auswahl>[0]>) {
  const [wert, setWert] = useState(start);
  return (
    <form>
      <Auswahl
        label="Farbe"
        wert={wert}
        optionen={FARBEN}
        onChange={(w) => {
          setWert(w);
          onWert?.(w);
        }}
        {...rest}
      />
    </form>
  );
}

const feld = () => screen.getByRole('combobox', { name: 'Farbe' });

describe('Auswahl', () => {
  it('ist ein Combobox mit Label und zeigt den Wert, ohne native select', () => {
    const { container } = render(<Beispiel start="gruen" />);
    expect(feld()).toHaveTextContent('Grün');
    expect(feld()).toHaveAttribute('aria-haspopup', 'listbox');
    expect(feld()).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(container.querySelector('select, option')).toBeNull();
  });

  it('öffnet per Klick, markiert den Wert und wählt per Klick', async () => {
    const wert = vi.fn();
    const nutzer = userEvent.setup();
    render(<Beispiel onWert={wert} />);
    await nutzer.click(feld());
    expect(feld()).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('listbox', { name: 'Farbe' })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: 'Rot' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getAllByRole('option')).toHaveLength(4);
    await nutzer.click(screen.getByRole('option', { name: 'Gelb' }));
    expect(wert).toHaveBeenCalledWith('gelb');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(feld()).toHaveTextContent('Gelb');
    expect(feld()).toHaveFocus();
  });

  it('Pfeiltasten öffnen und bewegen aria-activedescendant, Enter wählt', async () => {
    const wert = vi.fn();
    const nutzer = userEvent.setup();
    render(<Beispiel onWert={wert} />);
    await nutzer.tab();
    expect(feld()).toHaveFocus();
    await nutzer.keyboard('{ArrowDown}');
    expect(feld()).toHaveAttribute('aria-expanded', 'true');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Rot' }).id);
    await nutzer.keyboard('{ArrowDown}{ArrowDown}');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Gelb' }).id);
    await nutzer.keyboard('{ArrowUp}');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Grün' }).id);
    await nutzer.keyboard('{Enter}');
    expect(wert).toHaveBeenCalledWith('gruen');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(feld()).toHaveFocus();
  });

  it('Leertaste öffnet und wählt; Pos1 und Ende springen an die Ränder und bleiben dort', async () => {
    const wert = vi.fn();
    const nutzer = userEvent.setup();
    render(<Beispiel start="gruen" onWert={wert} />);
    await nutzer.tab();
    await nutzer.keyboard(' ');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Grün' }).id);
    await nutzer.keyboard('{End}{ArrowDown}');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Blau' }).id);
    await nutzer.keyboard('{Home}{ArrowUp}');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Rot' }).id);
    await nutzer.keyboard('{End} ');
    expect(wert).toHaveBeenCalledWith('blau');
  });

  it('Escape schliesst ohne Änderung und lässt einen umgebenden Dialog offen', async () => {
    const wert = vi.fn();
    const zu = vi.fn();
    const nutzer = userEvent.setup();
    render(
      <Dialog offen onSchliessen={zu} titel="Test">
        <Beispiel onWert={wert} />
      </Dialog>,
    );
    feld().focus();
    await nutzer.keyboard('{ArrowDown}{ArrowDown}{Escape}');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(wert).not.toHaveBeenCalled();
    expect(zu).not.toHaveBeenCalled();
    expect(feld()).toHaveTextContent('Rot');
    await nutzer.keyboard('{Escape}');
    expect(zu).toHaveBeenCalledOnce();
  });

  it('Tippen springt zum Eintrag mit diesem Anfang, auch bei geschlossener Liste', async () => {
    const nutzer = userEvent.setup();
    render(<Beispiel />);
    await nutzer.tab();
    await nutzer.keyboard('g');
    expect(feld()).toHaveAttribute('aria-expanded', 'true');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Grün' }).id);
    await nutzer.keyboard('g');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Gelb' }).id);
    await new Promise((r) => setTimeout(r, 800)); // der Suchpuffer leert sich
    await nutzer.keyboard('bl');
    expect(feld()).toHaveAttribute('aria-activedescendant', screen.getByRole('option', { name: 'Blau' }).id);
  });

  it('Tab übernimmt den markierten Eintrag und geht weiter', async () => {
    const wert = vi.fn();
    const nutzer = userEvent.setup();
    render(
      <>
        <Beispiel onWert={wert} />
        <button>danach</button>
      </>,
    );
    await nutzer.tab();
    await nutzer.keyboard('{ArrowDown}{ArrowDown}');
    await nutzer.tab();
    expect(wert).toHaveBeenCalledWith('gruen');
    expect(screen.getByRole('button', { name: 'danach' })).toHaveFocus();
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('ein Klick ausserhalb schliesst die Liste', async () => {
    const nutzer = userEvent.setup();
    render(
      <>
        <Beispiel />
        <p>Irgendwo</p>
      </>,
    );
    await nutzer.click(feld());
    expect(screen.getByRole('listbox')).toBeInTheDocument();
    await nutzer.click(screen.getByText('Irgendwo'));
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('ein zweiter Klick auf den Knopf schliesst die Liste', async () => {
    const nutzer = userEvent.setup();
    render(<Beispiel />);
    await nutzer.click(feld());
    await nutzer.click(feld());
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('öffnet nach oben, wenn unten kein Platz ist', async () => {
    const nutzer = userEvent.setup();
    const rect = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ top: 700, bottom: 744, left: 0, right: 200, width: 200, height: 44, x: 0, y: 700, toJSON() {} });
    const hoehe = vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(200);
    try {
      render(<Beispiel />);
      await nutzer.click(feld());
      expect(screen.getByRole('listbox')).toHaveClass('auswahl-liste-oben');
    } finally {
      rect.mockRestore();
      hoehe.mockRestore();
    }
  });

  it('öffnet nach unten, wenn dort Platz ist', async () => {
    const nutzer = userEvent.setup();
    render(<Beispiel />);
    await nutzer.click(feld());
    expect(screen.getByRole('listbox')).not.toHaveClass('auswahl-liste-oben');
  });

  it('gibt den Wert mit `name` im Formular mit', () => {
    const { container } = render(<Beispiel start="blau" name="farbe" />);
    expect(new FormData(container.querySelector('form')!).get('farbe')).toBe('blau');
  });

  it('verknüpft Hinweis und Fehler und zeigt Fehlerzustand', () => {
    render(<Beispiel fehler="Bitte wählen." hinweis="Pflicht" />);
    expect(feld()).toHaveAttribute('aria-invalid', 'true');
    expect(feld()).toHaveAccessibleDescription('Pflicht Bitte wählen.');
  });

  it('deaktiviert lässt sich nicht öffnen', async () => {
    const nutzer = userEvent.setup();
    render(<Beispiel disabled />);
    await nutzer.click(feld());
    expect(feld()).toBeDisabled();
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('zeigt den Platzhalter, wenn der Wert keine Option ist', () => {
    render(<Beispiel start="" platzhalter="Farbe wählen" />);
    expect(feld()).toHaveTextContent('Farbe wählen');
  });
});

describe('Haken', () => {
  function HakenBeispiel({ onChange }: { onChange?: (v: boolean) => void }) {
    const [an, setAn] = useState(false);
    return (
      <Haken
        checked={an}
        onChange={(v) => {
          setAn(v);
          onChange?.(v);
        }}
      >
        Abgelaufene zeigen
      </Haken>
    );
  }

  it('ist ein echtes Kontrollkästchen mit Name, per Klick auf die Beschriftung und Leertaste bedienbar', async () => {
    const aender = vi.fn();
    const nutzer = userEvent.setup();
    render(<HakenBeispiel onChange={aender} />);
    const h = screen.getByRole('checkbox', { name: 'Abgelaufene zeigen' });
    expect(h).not.toBeChecked();
    await nutzer.click(screen.getByText('Abgelaufene zeigen'));
    expect(h).toBeChecked();
    expect(aender).toHaveBeenLastCalledWith(true);
    h.focus();
    await nutzer.keyboard(' ');
    expect(h).not.toBeChecked();
    expect(aender).toHaveBeenLastCalledWith(false);
  });

  it('deaktiviert schaltet nicht', async () => {
    const aender = vi.fn();
    render(<Haken checked={false} disabled onChange={aender}>Aus</Haken>);
    await userEvent.setup().click(screen.getByRole('checkbox', { name: 'Aus' }));
    expect(aender).not.toHaveBeenCalled();
  });
});

describe('SuchFeld', () => {
  function SuchBeispiel() {
    const [t, setT] = useState('');
    return <SuchFeld label="Suche" placeholder="Titel" value={t} onChange={setT} />;
  }

  it('ist ein Suchfeld; Löschen-Knopf erscheint mit Text und leert, Fokus bleibt im Feld', async () => {
    const nutzer = userEvent.setup();
    render(<SuchBeispiel />);
    const feld = screen.getByRole('searchbox', { name: 'Suche' });
    expect(screen.queryByRole('button', { name: 'Suche löschen' })).not.toBeInTheDocument();
    await nutzer.type(feld, 'Supp');
    expect(feld).toHaveValue('Supp');
    await nutzer.click(screen.getByRole('button', { name: 'Suche löschen' }));
    expect(feld).toHaveValue('');
    expect(feld).toHaveFocus();
    expect(screen.queryByRole('button', { name: 'Suche löschen' })).not.toBeInTheDocument();
  });

  it('Escape leert das Feld', async () => {
    const nutzer = userEvent.setup();
    render(<SuchBeispiel />);
    const feld = screen.getByRole('searchbox', { name: 'Suche' });
    await nutzer.type(feld, 'abc{Escape}');
    expect(feld).toHaveValue('');
  });
});

describe('TextFeld und TextBereich', () => {
  it('führen aria-describedby des Aufrufers mit dem Fehler zusammen', () => {
    render(
      <>
        <p id="extern">Extern</p>
        <TextFeld label="Name" fehler="Fehlt." aria-describedby="extern" />
        <TextBereich label="Notiz" labelVersteckt />
      </>,
    );
    const name = screen.getByRole('textbox', { name: 'Name' });
    expect(name).toHaveAccessibleDescription('Fehlt. Extern');
    expect(name).toBeInvalid();
    expect(screen.getByText('Notiz')).toHaveClass('nur-screenreader');
  });
});
