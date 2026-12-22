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
 * Mit `intervallMs` lädt es von selbst nach, solange der Tab sichtbar ist, und beim
 * Zurückkehren in den Tab. Solche stillen Nachladungen ersetzen die Seite nie durch
 * einen Fehler und lösen kein neues Zeichnen aus, wenn sich nichts geändert hat.
 */
export function useApi<T>(lader: (signal: AbortSignal) => Promise<T>, schluessel: readonly unknown[] = [], opt: { intervallMs?: number } = {}) {
  const key = JSON.stringify(schluessel);
  const [stand, setStand] = useState<{ key: string; res: ApiZustand<T> }>();
  const [zaehler, setZaehler] = useState(0);
  const laderRef = useRef(lader);
  const still = useRef(false);
  const aktuell = useRef(stand);
  const { intervallMs } = opt;
  useEffect(() => {
    laderRef.current = lader;
    aktuell.current = stand;
  });

  useEffect(() => {
    const ac = new AbortController();
    const leise = still.current;
    still.current = false;
    laderRef
      .current(ac.signal)
      .then((daten) =>
        setStand((alt) =>
          leise && alt?.key === key && alt.res.zustand === 'fertig' && JSON.stringify(alt.res.daten) === JSON.stringify(daten)
            ? alt
            : { key, res: { zustand: 'fertig', daten } },
        ),
      )
      .catch((e: unknown) => {
        if (ac.signal.aborted) return;
        if (leise && aktuell.current?.key === key && aktuell.current.res.zustand === 'fertig') return;
        const fehler = e instanceof ApiFehler ? e : new ApiFehler(0, 'Unbekannter Fehler');
        setStand({ key, res: { zustand: 'fehler', fehler } });
      });
    return () => ac.abort();
  }, [key, zaehler]);

  const neuLaden = useCallback(() => {
    setStand((s) => (s?.res.zustand === 'fehler' ? undefined : s));
    setZaehler((z) => z + 1);
  }, []);

  useEffect(() => {
    if (!intervallMs) return;
    let zuletzt = Date.now();
    const nachladen = () => {
      zuletzt = Date.now();
      still.current = true;
      setZaehler((z) => z + 1);
    };
    const takt = setInterval(() => {
      if (!document.hidden) nachladen();
    }, intervallMs);
    const zurueck = () => {
      if (!document.hidden && Date.now() - zuletzt >= intervallMs) nachladen();
    };
    document.addEventListener('visibilitychange', zurueck);
    return () => {
      clearInterval(takt);
      document.removeEventListener('visibilitychange', zurueck);
    };
  }, [intervallMs]);

  const res: ApiZustand<T> = stand && stand.key === key ? stand.res : { zustand: 'laden' };
  return { ...res, neuLaden } as ApiZustand<T> & { neuLaden: () => void };
}
