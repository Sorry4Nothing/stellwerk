import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiFehler } from './client';

export type ApiZustand<T> =
  | { zustand: 'laden'; daten?: undefined; fehler?: undefined }
  | { zustand: 'fertig'; daten: T; fehler?: undefined }
  | { zustand: 'fehler'; daten?: undefined; fehler: ApiFehler };

/**
 * Lädt Daten und liefert laden / fertig / fehler plus neuLaden().
 * `lader` bekommt ein Signal, damit überholte Anfragen abbrechen.
 * `schluessel` bestimmt, wann neu geladen wird (z. B. `[id, filter]`); der Lader
 * selbst muss nicht stabil sein. Bei neuLaden() bleiben die alten Daten sichtbar,
 * bis neue da sind, nach einem Fehler erscheint wieder «laden».
 */
export function useApi<T>(lader: (signal: AbortSignal) => Promise<T>, schluessel: readonly unknown[] = []) {
  const key = JSON.stringify(schluessel);
  const [stand, setStand] = useState<{ key: string; res: ApiZustand<T> }>();
  const [zaehler, setZaehler] = useState(0);
  const laderRef = useRef(lader);
  useEffect(() => {
    laderRef.current = lader;
  });

  useEffect(() => {
    const ac = new AbortController();
    laderRef
      .current(ac.signal)
      .then((daten) => setStand({ key, res: { zustand: 'fertig', daten } }))
      .catch((e: unknown) => {
        if (ac.signal.aborted) return;
        const fehler = e instanceof ApiFehler ? e : new ApiFehler(0, 'Unbekannter Fehler');
        setStand({ key, res: { zustand: 'fehler', fehler } });
      });
    return () => ac.abort();
  }, [key, zaehler]);

  const neuLaden = useCallback(() => {
    setStand((s) => (s?.res.zustand === 'fehler' ? undefined : s));
    setZaehler((z) => z + 1);
  }, []);

  const res: ApiZustand<T> = stand && stand.key === key ? stand.res : { zustand: 'laden' };
  return { ...res, neuLaden } as ApiZustand<T> & { neuLaden: () => void };
}
