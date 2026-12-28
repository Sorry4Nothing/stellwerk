// Laden der Stellenliste: Seite um Seite vom Server, dazu die Zahlen für Reiter und neue Stellen.
import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiFehler, jobsListe, jobsZahlen, useTakt, type Job, type JobsFilter, type JobsGrundfilter, type JobsZahlen } from '../../api';

/** So viele Stellen kommen auf einmal dazu. */
export const SEITE = 50;
/** Obergrenze der API für eine Anfrage. */
const HOECHSTENS = 500;
/** Wie oft die Zahlen still nachladen; neue Stellen werden nur gemeldet, nicht eingefügt. */
const NACHLADEN_MS = 60_000;

const alsFehler = (e: unknown) => (e instanceof ApiFehler ? e : new ApiFehler(0, 'Unbekannter Fehler'));

export interface Geladen {
  jobs: Job[];
  /** Treffer des Filters über alle Stellen */
  gesamt: number;
  /** So viele Zeilen hat der Server schon geliefert (auch doppelte): dort geht es weiter. */
  offset: number;
  mehr: boolean;
}

/** Lädt `anzahl` Stellen ab `von`, in Stücken, die die API erlaubt. */
async function holen(filter: JobsFilter, von: number, anzahl: number, signal: AbortSignal): Promise<Geladen> {
  const jobs: Job[] = [];
  for (;;) {
    const limit = Math.min(HOECHSTENS, anzahl - jobs.length);
    const seite = await jobsListe({ ...filter, limit, offset: von + jobs.length }, { signal });
    jobs.push(...seite.jobs);
    const offset = von + jobs.length;
    const mehr = seite.jobs.length === limit && offset < seite.gesamt;
    if (!mehr || jobs.length >= anzahl) return { jobs, gesamt: seite.gesamt, offset, mehr };
  }
}

/** Verschiebt sich die Reihenfolge zwischen zwei Seiten, kommt eine Stelle doppelt: die erste gilt. */
const eindeutig = (jobs: Job[]) => [...new Map(jobs.toReversed().map((j) => [j.id, j])).values()].toReversed();

/**
 * Die geladenen Stellen zum Filter. `fassung` hochzählen heisst: neu ab der ersten Seite. Bis die Antwort da ist, bleiben die
 * alten Stellen stehen (`veraltet`). `anfang` (vom Zurückgehen) steht sofort da und wird still im selben Umfang aufgefrischt.
 */
export function useStellenListe(filter: JobsFilter, aktiv: boolean, fassung: number, anfang: Geladen | null) {
  const key = `${fassung}:${aktiv ? JSON.stringify(filter) : ''}`;
  type Stand = Geladen & { key: string; reiter: JobsFilter['bewertet'] };
  const [stand, setStand] = useState<Stand | null>(() => anfang && { ...anfang, key, reiter: filter.bewertet });
  const [fehler, setFehler] = useState<{ key: string; fehler: ApiFehler } | null>(null);
  const [nach, setNach] = useState<{ key: string; laedt: boolean; fehler?: ApiFehler } | null>(null);
  const aktuell = useRef(stand);
  const lauf = useRef<{ signal: AbortSignal; erste: Promise<void>; mehr: boolean } | null>(null);
  const filterRef = useRef(filter);
  useEffect(() => {
    filterRef.current = filter;
  });

  const setze = useCallback((s: Stand) => {
    aktuell.current = s;
    setStand(s);
  }, []);

  useEffect(() => {
    if (!aktiv) return;
    const ac = new AbortController();
    const da = aktuell.current?.key === key ? aktuell.current.offset : 0;
    const erste = holen(filterRef.current, 0, Math.max(da, SEITE), ac.signal).then(
      (g) => {
        if (!ac.signal.aborted) setze({ ...g, jobs: eindeutig(g.jobs), key, reiter: filterRef.current.bewertet });
      },
      (e: unknown) => {
        if (!ac.signal.aborted && da === 0) setFehler({ key, fehler: alsFehler(e) });
      },
    );
    lauf.current = { signal: ac.signal, erste, mehr: false };
    return () => ac.abort();
  }, [key, aktiv, setze]);

  const mehrLaden = useCallback(async () => {
    const l = lauf.current;
    if (!l || l.mehr) return;
    l.mehr = true;
    setNach({ key, laedt: true });
    await l.erste; // ein stilles Auffrischen kann den Stand noch verschieben
    try {
      const vor = aktuell.current;
      if (l.signal.aborted || vor?.key !== key) return;
      const g = await holen(filterRef.current, vor.offset, SEITE, l.signal);
      if (l.signal.aborted) return;
      setze({ ...g, jobs: eindeutig([...vor.jobs, ...g.jobs]), key, reiter: vor.reiter });
      setNach({ key, laedt: false });
    } catch (e) {
      if (!l.signal.aborted) setNach({ key, laedt: false, fehler: alsFehler(e) });
    } finally {
      l.mehr = false;
      if (l.signal.aborted) setNach(null);
    }
  }, [key, setze]);

  const nachladen = nach?.key === key ? nach : { laedt: false, fehler: undefined };
  return {
    /** null, solange für diesen Reiter noch nichts da ist */
    stand: aktiv && stand?.reiter === filter.bewertet ? stand : null,
    /** Der Stand gehört noch zum vorigen Filter. */
    veraltet: stand !== null && stand.key !== key,
    fehler: fehler?.key === key && stand?.key !== key ? fehler.fehler : undefined,
    nachladen,
    mehrLaden,
  };
}

/**
 * Zahlen zum Filter. Der `stand` der ersten Antwort gehört zur gezeigten Liste; danach fragt es still nach, was seither
 * dazugekommen ist (`neu`). Scheitert es, fehlen nur die Zahlen, die Liste bleibt.
 */
export function useZahlen(filter: JobsGrundfilter, bewertet: 'ja' | 'nein' | undefined, fassung: number, anfang: JobsZahlen | null) {
  const key = `${fassung}:${bewertet ?? ''}:${JSON.stringify(filter)}`;
  const [stand, setStand] = useState(() => anfang && { key, daten: anfang });
  const [gescheitert, setGescheitert] = useState('');
  const lauf = useRef<{ signal: AbortSignal; seit?: string } | null>(null);
  const filterRef = useRef(filter);
  useEffect(() => {
    filterRef.current = filter;
  });

  const laden = useCallback(
    async (l: { signal: AbortSignal; seit?: string }) => {
      try {
        const daten = await jobsZahlen({ ...filterRef.current, ...(l.seit && bewertet ? { seit: l.seit, bewertet } : {}) }, { signal: l.signal });
        if (l.signal.aborted) return;
        l.seit ??= daten.stand;
        setStand({ key, daten });
      } catch {
        if (!l.signal.aborted) setGescheitert(key);
      }
    },
    [key, bewertet],
  );

  useEffect(() => {
    const ac = new AbortController();
    lauf.current = { signal: ac.signal };
    void laden(lauf.current);
    return () => ac.abort();
  }, [laden]);
  useTakt(NACHLADEN_MS, () => {
    if (lauf.current) void laden(lauf.current);
  });

  const passend = stand?.key === key;
  return {
    /** Auch die vom vorigen Filter, bis die neuen da sind: so flackern die Reiter nicht. */
    daten: stand?.daten,
    neu: passend ? stand.daten.neu || 0 : 0,
    /** Die Zahlen zu genau diesem Filter sind da oder nicht zu bekommen. */
    fertig: passend || gescheitert === key,
  };
}

/** Was die Liste beim Öffnen einer Stelle zeigte, damit der Rückweg genau dort weitergeht. Nur im Speicher, bis die Seite neu lädt. */
export interface Schnappschuss {
  adresse: string;
  geladen: Geladen;
  zahlen: JobsZahlen | null;
  /** Die geöffnete Stelle und wo ihre Zeile im Fenster stand */
  id: number;
  oben: number;
}
let gemerkt: Schnappschuss | null = null;
export const merken = (s: Schnappschuss | null) => {
  gemerkt = s;
};
export const gemerktFuer = (adresse: string) => (gemerkt?.adresse === adresse ? gemerkt : null);
