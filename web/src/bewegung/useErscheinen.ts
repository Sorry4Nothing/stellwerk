import { useEffect, useMemo, useState } from 'react';
import { useReduziert } from './reduziert';

export interface Eintrag<T> {
  t: T;
  /** Kam nach dem ersten Zeichnen dazu: soll einblenden. */
  neu: boolean;
  /** Ist schon aus der Liste, bleibt aber noch kurz stehen, damit es ausblenden kann. */
  geht: boolean;
}

/**
 * Liste mit Ein- und Ausblenden. Was beim ersten Zeichnen schon da ist, steht still; was später dazukommt,
 * ist `neu`; was verschwindet, bleibt `ms` lang als `geht` stehen. Der Aufrufer wählt die Klassen,
 * die Bewegung selbst steckt im CSS (bei «Bewegung reduzieren» ist sie dort abgeschaltet, hier fällt das Warten weg).
 */
export function useErscheinen<T extends { id: number }>(liste: readonly T[], ms: number): Eintrag<T>[] {
  const reduziert = useReduziert();
  const [vorher, setVorher] = useState(liste);
  const [neu, setNeu] = useState<ReadonlySet<number>>(new Set());
  const [geht, setGeht] = useState<ReadonlyMap<number, T>>(new Map());

  // Unterschied zur letzten Liste feststellen, noch während des Zeichnens (kein Umweg über einen Effekt).
  if (vorher !== liste) {
    setVorher(liste);
    const jetzt = new Set(liste.map((x) => x.id));
    const frueher = new Set(vorher.map((x) => x.id));
    const dazu = liste.filter((x) => !frueher.has(x.id)).map((x) => x.id);
    const weg = vorher.filter((x) => !jetzt.has(x.id));
    if (dazu.length) setNeu((n) => new Set([...n, ...dazu]));
    if (weg.length && !reduziert) setGeht((g) => new Map([...[...g].filter(([id]) => !jetzt.has(id)), ...weg.map((x): [number, T] => [x.id, x])]));
    else if (geht.size) setGeht((g) => new Map([...g].filter(([id]) => !jetzt.has(id))));
  }

  useEffect(() => {
    if (geht.size === 0) return;
    const t = setTimeout(() => setGeht(new Map()), ms);
    return () => clearTimeout(t);
  }, [geht, ms]);

  return useMemo(() => {
    const ids = new Set(liste.map((x) => x.id));
    return [
      ...liste.map((t) => ({ t, neu: neu.has(t.id), geht: false })),
      ...[...geht.values()].filter((t) => !ids.has(t.id)).map((t) => ({ t, neu: false, geht: true })),
    ];
  }, [liste, neu, geht]);
}
