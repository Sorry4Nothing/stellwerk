import { useEffect, useRef } from 'react';
import { karteLesen, useApi } from '../../api';

const ABSTAND_MS = 3000;
const MAX_VERSUCHE = 20;
/** Stilles Nachladen im Hintergrund; neue Treffer meldet die Seite, sie schiebt die Liste nicht um. */
const NACHLADEN_MS = 60_000;

/**
 * Lädt die Karte. Schlägt der Server noch Orte nach (`ortungen_offen`), fragt es
 * alle paar Sekunden nochmals, höchstens eine Minute lang. Während einer Suche lädt es
 * schneller nach (`intervallMs`), damit neue Stellen der Reihe nach eintreffen.
 */
export function useKarte(intervallMs = NACHLADEN_MS) {
  const stand = useApi((signal) => karteLesen({ signal }), [], { intervallMs });
  const versuche = useRef(0);
  const offen = stand.daten?.ortungen_offen ?? 0;
  const { neuLaden, daten } = stand;

  useEffect(() => {
    if (offen <= 0) {
      versuche.current = 0;
      return;
    }
    if (versuche.current >= MAX_VERSUCHE) return;
    const t = setTimeout(() => {
      versuche.current += 1;
      neuLaden();
    }, ABSTAND_MS);
    return () => clearTimeout(t);
  }, [offen, daten, neuLaden]);

  return stand;
}
