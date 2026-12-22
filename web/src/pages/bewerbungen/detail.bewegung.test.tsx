import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { KURVE_AUS } from '../../bewegung';
import { animationErsetzen, reduziertSetzen } from '../../test/animation';
import { Detail } from './Detail';
import { JETZT, bewerbung } from './testdaten';

const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

let anim: ReturnType<typeof animationErsetzen>;
beforeEach(() => {
  anim = animationErsetzen();
  vi.stubGlobal('fetch', vi.fn(async () => json({ ...bewerbung(1), verlauf: [], dossiers: [] })));
});
afterEach(() => {
  anim.entfernen();
  vi.unstubAllGlobals();
});

function zeige() {
  const onSchliessen = vi.fn();
  render(
    <MemoryRouter>
      <Detail b={bewerbung(1)} jetzt={JETZT} version={0} onSchliessen={onSchliessen} onVerschieben={vi.fn()} />
    </MemoryRouter>,
  );
  return { onSchliessen, panel: screen.getByRole('complementary') };
}

describe('Detail: Bewegung', () => {
  it('fährt von rechts herein, dunkelt ab und staffelt die Inhalte; der Fokus ist sofort im Panel', async () => {
    reduziertSetzen(false);
    const { panel } = zeige();
    expect(panel).toHaveFocus(); // nicht erst nach der Bewegung
    const aufs = anim.laeufe.find((l) => l.el === panel)!;
    expect(aufs.keyframes[0]).toEqual({ transform: 'translateX(100%)' });
    expect(aufs.optionen.duration).toBe(450);
    expect(anim.laeufe.some((l) => l.el.className === 'bw-schleier' && l.optionen.duration === 400)).toBe(true);
    const verzoegerungen = anim.laeufe.filter((l) => l.el.parentElement === panel).map((l) => l.optionen.delay);
    expect(verzoegerungen.length).toBeGreaterThan(2);
    expect(verzoegerungen[1]! - verzoegerungen[0]!).toBe(45);
    await act(async () => {});
  });

  it('Bewegung reduzieren: keine Animation, Endzustand und Schliessen sofort', async () => {
    reduziertSetzen(true);
    const user = userEvent.setup();
    const { panel, onSchliessen } = zeige();
    expect(anim.aufgerufen()).toBe(0);
    expect(panel).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(onSchliessen).toHaveBeenCalledTimes(1);
    expect(anim.aufgerufen()).toBe(0);
  });

  it('lässt sich mitten im Öffnen schliessen: Offenes bricht ab, Austrittskurve, danach erst zu', async () => {
    reduziertSetzen(false);
    const user = userEvent.setup();
    const { panel, onSchliessen } = zeige();
    const oeffnen = anim.laeufe.slice(); // laufen noch
    await user.keyboard('{Escape}');
    // sofort: Offenes wird abgebrochen, Panel gesperrt
    oeffnen.forEach((l) => expect(l.cancel).toHaveBeenCalled());
    expect(panel).toHaveAttribute('inert');
    expect(onSchliessen).not.toHaveBeenCalled();
    const zu = anim.laeufe.find((l) => l.el === panel && l.optionen.easing === KURVE_AUS)!;
    expect(zu.optionen.duration).toBe(280);
    expect(zu.keyframes.at(-1)).toEqual({ transform: 'translateX(100%)' });
    await user.keyboard('{Escape}'); // zweites Escape ändert nichts
    expect(anim.laeufe.filter((l) => l.optionen.easing === KURVE_AUS)).toHaveLength(2); // Panel und Schleier, je einmal
    await act(async () => {
      zu.beenden();
    });
    expect(onSchliessen).toHaveBeenCalledTimes(1);
  });

  it('gibt den Fokus beim Schliessen sofort zurück', async () => {
    reduziertSetzen(false);
    const user = userEvent.setup();
    const opener = document.createElement('button');
    document.body.append(opener);
    opener.focus();
    zeige();
    await user.keyboard('{Escape}');
    expect(opener).toHaveFocus();
    opener.remove();
  });
});
