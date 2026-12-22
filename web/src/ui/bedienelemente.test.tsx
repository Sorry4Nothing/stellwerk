import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { Auswahl, Dialog, Haken, Regler, SuchFeld, TextBereich, TextFeld, UhrzeitFeld, istUhrzeit, uhrzeitMaske } from './index';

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

describe('Regler', () => {
  function ReglerBeispiel({ onWert }: { onWert?: (w: number) => void }) {
    const [km, setKm] = useState(18);
    return (
      <Regler
        label="Umkreis in Kilometern"
        wert={km}
        min={1}
        max={40}
        anzeige={`${km} km`}
        wertText={`${km} Kilometer`}
        onChange={(w) => {
          setKm(w);
          onWert?.(w);
        }}
      />
    );
  }

  it('ist ein echter Regler mit Name, Grenzen und Wert', () => {
    render(<ReglerBeispiel />);
    const regler = screen.getByRole('slider', { name: 'Umkreis in Kilometern' });
    expect(regler).toHaveAttribute('type', 'range');
    expect(regler).toHaveAttribute('min', '1');
    expect(regler).toHaveAttribute('max', '40');
    expect(regler).toHaveValue('18');
    expect(regler).toHaveAttribute('aria-valuetext', '18 Kilometer');
    expect(screen.getByText('18 km')).toBeInTheDocument();
  });

  it('meldet die Zahl, nicht das Ereignis, und zeigt sie an', () => {
    const onWert = vi.fn();
    render(<ReglerBeispiel onWert={onWert} />);
    fireEvent.change(screen.getByRole('slider'), { target: { value: '25' } });
    expect(onWert).toHaveBeenCalledWith(25);
    expect(screen.getByText('25 km')).toBeInTheDocument();
  });

  it('setzt die Füllung als CSS-Variable (kein style-Attribut, wegen CSP)', () => {
    render(<ReglerBeispiel />);
    const regler = screen.getByRole('slider');
    expect(regler.style.getPropertyValue('--anteil')).toBe(String(17 / 39));
    fireEvent.change(regler, { target: { value: '40' } });
    expect(regler.style.getPropertyValue('--anteil')).toBe('1');
    fireEvent.change(regler, { target: { value: '1' } });
    expect(regler.style.getPropertyValue('--anteil')).toBe('0');
  });
});

describe('UhrzeitFeld', () => {
  function UhrzeitBeispiel({ start = '' }: { start?: string }) {
    const [wert, setWert] = useState(start);
    return <UhrzeitFeld label="Uhrzeit" value={wert} onChange={setWert} />;
  }

  it('prüft 00:00 bis 23:59', () => {
    for (const ok of ['00:00', '06:30', '23:59']) expect(istUhrzeit(ok)).toBe(true);
    for (const falsch of ['', '24:00', '12:60', '6:30', '12:3', '1230', 'ab:cd']) expect(istUhrzeit(falsch)).toBe(false);
  });

  it('die Maske setzt den Doppelpunkt und wirft Buchstaben weg', () => {
    expect(uhrzeitMaske('1')).toBe('1');
    expect(uhrzeitMaske('18')).toBe('18');
    expect(uhrzeitMaske('183')).toBe('18:3');
    expect(uhrzeitMaske('1830')).toBe('18:30');
    expect(uhrzeitMaske('18:30')).toBe('18:30');
    expect(uhrzeitMaske('9:')).toBe('09:');
    expect(uhrzeitMaske('9:5')).toBe('09:5');
    expect(uhrzeitMaske('a1b8')).toBe('18');
    expect(uhrzeitMaske('183099')).toBe('18:30');
  });

  it('ist ein Textfeld mit Label, ohne native Zeit-Eingabe', async () => {
    const nutzer = userEvent.setup();
    render(<UhrzeitBeispiel />);
    const feld = screen.getByLabelText('Uhrzeit');
    expect(feld).toHaveAttribute('type', 'text');
    expect(feld).toHaveAttribute('inputmode', 'numeric');
    await nutzer.type(feld, '0630');
    expect(feld).toHaveValue('06:30');
    expect(feld).toBeValid();
  });

  it('meldet eine unmögliche Uhrzeit sofort, eine unvollständige erst beim Verlassen', async () => {
    const nutzer = userEvent.setup();
    render(<UhrzeitBeispiel />);
    const feld = screen.getByLabelText('Uhrzeit');
    await nutzer.type(feld, '12:3');
    expect(feld).toBeValid();
    await nutzer.tab();
    expect(feld).toBeInvalid();
    expect(screen.getByText('Diese Uhrzeit gibt es nicht. Schreib sie so: 06:30.')).toBeInTheDocument();
    await nutzer.clear(feld);
    await nutzer.type(feld, '2500');
    expect(feld).toBeInvalid();
    await nutzer.clear(feld);
    expect(feld).toBeValid();
  });
});
