import { useState } from 'react';

/**
 * Trennt beim stillen Nachladen die Stellen, die du schon gesehen hast, von neuen.
 * Neue erscheinen nicht von selbst in der Liste (sie würde unter dir springen), sondern
 * werden gemeldet; `zeigen()` übernimmt sie. Die erste geladene Liste gilt als bekannt.
 */
export function useNeueStellen<T extends { id: number }>(liste: readonly T[] | undefined) {
  const [bekannt, setBekannt] = useState<ReadonlySet<number> | null>(null);
  if (liste && bekannt === null) setBekannt(new Set(liste.map((x) => x.id)));
  const alle = liste ?? [];
  const neu = bekannt ? alle.filter((x) => !bekannt.has(x.id)) : [];
  const bekannte = bekannt ? alle.filter((x) => bekannt.has(x.id)) : alle;
  return { bekannte, neu, zeigen: () => setBekannt(new Set(alle.map((x) => x.id))) };
}
