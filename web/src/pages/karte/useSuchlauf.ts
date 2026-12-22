import { useState } from 'react';
import { laufStatus, useApi } from '../../api';

const LANGSAM_MS = 5000;
const SCHNELL_MS = 1500;

/**
 * Fragt den Server, ob gerade gesucht wird (auch wenn der Lauf anderswo gestartet wurde, z. B. nachts vom Plan).
 * Solange gesucht wird, fragt es öfter. Ein Fehler (Server weg) heisst hier: es läuft nichts.
 * `angestossen()` nach «Jetzt suchen»: fragt sofort nochmals, damit der Strahl gleich startet.
 */
export function useSuchlauf() {
  const [schnell, setSchnell] = useState(false);
  const stand = useApi(
    async (signal) => {
      const s = await laufStatus({ signal });
      setSchnell(s.laeuft);
      return s;
    },
    [],
    { intervallMs: schnell ? SCHNELL_MS : LANGSAM_MS },
  );
  return {
    laeuft: stand.daten?.laeuft === true,
    angestossen: () => {
      setSchnell(true);
      stand.neuLaden();
    },
  };
}
