import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiFehler, useApi, useNeueStellen } from './index';

function sichtbar(wert: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => !wert });
}

beforeEach(() => {
  vi.useFakeTimers();
  sichtbar(true);
});
afterEach(() => {
  vi.useRealTimers();
  sichtbar(true);
});

const warten = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

describe('useApi: stilles Nachladen', () => {
  it('lädt im Intervall nach und zeigt die neuen Daten ohne «laden» dazwischen', async () => {
    let n = 0;
    const lader = vi.fn(async () => ++n);
    const zustaende: string[] = [];
    const { result } = renderHook(() => {
      const r = useApi(lader, [], { intervallMs: 1000 });
      zustaende.push(r.zustand);
      return r;
    });
    await warten(0);
    expect(result.current.daten).toBe(1);
    await warten(1000);
    expect(result.current.daten).toBe(2);
    await warten(1000);
    expect(result.current.daten).toBe(3);
    expect(zustaende).not.toContain('fehler');
    expect(zustaende.indexOf('laden')).toBe(0);
    expect(zustaende.lastIndexOf('laden')).toBe(0);
  });

  it('pausiert im verdeckten Tab und holt beim Zurückkehren nach', async () => {
    const lader = vi.fn(async () => 'x');
    renderHook(() => useApi(lader, [], { intervallMs: 1000 }));
    await warten(0);
    sichtbar(false);
    await warten(5000);
    expect(lader).toHaveBeenCalledTimes(1);
    sichtbar(true);
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(lader).toHaveBeenCalledTimes(2);
  });

  it('behält die alten Daten, wenn ein stilles Nachladen scheitert', async () => {
    const lader = vi.fn().mockResolvedValueOnce('alt').mockRejectedValueOnce(new ApiFehler(0, 'weg')).mockResolvedValue('neu');
    const { result } = renderHook(() => useApi(lader, [], { intervallMs: 1000 }));
    await warten(0);
    await warten(1000);
    expect(result.current.zustand).toBe('fertig');
    expect(result.current.daten).toBe('alt');
    await warten(1000);
    expect(result.current.daten).toBe('neu');
  });

  it('zeichnet nicht neu, wenn die Antwort gleich geblieben ist', async () => {
    const lader = vi.fn(async () => ({ a: 1 }));
    const { result } = renderHook(() => useApi(lader, [], { intervallMs: 1000 }));
    await warten(0);
    const erste = result.current.daten;
    await warten(1000);
    expect(lader).toHaveBeenCalledTimes(2);
    expect(result.current.daten).toBe(erste);
  });

  it('ohne Intervall lädt es nie von selbst nach', async () => {
    const lader = vi.fn(async () => 1);
    renderHook(() => useApi(lader));
    await warten(60_000);
    expect(lader).toHaveBeenCalledTimes(1);
  });
});

describe('useNeueStellen', () => {
  const s = (...ids: number[]) => ids.map((id) => ({ id }));

  it('hält die erste Liste für bekannt und meldet danach nur Neues', () => {
    const { result, rerender } = renderHook(({ liste }) => useNeueStellen(liste), { initialProps: { liste: s(1, 2) as { id: number }[] | undefined } });
    expect(result.current.neu).toEqual([]);
    rerender({ liste: s(1, 2, 3) });
    expect(result.current.neu).toEqual(s(3));
    expect(result.current.bekannte).toEqual(s(1, 2));
  });

  it('«zeigen» übernimmt die neuen in die bekannte Liste', () => {
    const { result, rerender } = renderHook(({ liste }) => useNeueStellen(liste), { initialProps: { liste: s(1) } });
    rerender({ liste: s(1, 2, 3) });
    act(() => result.current.zeigen());
    expect(result.current.neu).toEqual([]);
    expect(result.current.bekannte).toEqual(s(1, 2, 3));
  });

  it('wartet auf die erste Liste und zählt entfernte Stellen nicht als neu', () => {
    const { result, rerender } = renderHook(({ liste }) => useNeueStellen(liste), { initialProps: { liste: undefined as { id: number }[] | undefined } });
    expect(result.current.bekannte).toEqual([]);
    rerender({ liste: s(1, 2) });
    rerender({ liste: s(2) });
    expect(result.current.neu).toEqual([]);
    expect(result.current.bekannte).toEqual(s(2));
  });
});
