import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiFehler, profilSpeichern, profilStand, useApi, type Profil, type ProfilStand } from '../../api';
import { useToast } from '../../ui';

export interface Ungespeichert {
  profil: Profil;
  text: string;
}

/**
 * Lädt das Profil und speichert jede Änderung sofort (neue Version auf dem Server).
 * Die Anzeige folgt der Änderung ohne Warten. Scheitert das Speichern, weil der
 * Server nicht antwortet, bleibt die Änderung stehen und `ungespeichert` erscheint;
 * lehnt der Server sie ab (422), kehrt die Anzeige zum letzten guten Stand zurück.
 */
export function useProfil() {
  const geladen = useApi((signal) => profilStand({ signal }));
  const toast = useToast();
  const [lokal, setLokalState] = useState<ProfilStand>();
  const [ungespeichert, setUngespeichert] = useState<Ungespeichert | null>(null);
  const daten = lokal ?? geladen.daten;
  // Refs statt State: Rückgängig-Knöpfe und schnelle Klicks sollen immer auf den neuesten Stand wirken.
  const jetzt = useRef<ProfilStand | undefined>(undefined);
  useEffect(() => {
    jetzt.current = daten;
  });
  const letzter = useRef<ProfilStand | undefined>(undefined); // letzter Stand, den der Server bestätigt hat
  const kette = useRef<Promise<unknown>>(Promise.resolve());
  const zaehler = useRef(0);

  const setLokal = useCallback((s: ProfilStand) => {
    jetzt.current = s;
    setLokalState(s);
  }, []);

  /** Ersetzt den Stand durch eine Antwort des Servers (Upload, Übernehmen). */
  const stand = useCallback(
    (s: ProfilStand) => {
      letzter.current = s;
      setLokal(s);
      setUngespeichert(null);
    },
    [setLokal],
  );

  /** Ändert das Profil und speichert es. true, wenn der Server es angenommen hat. */
  const aendern = useCallback(
    (fn: (p: Profil) => Profil): Promise<boolean> => {
      const basis = jetzt.current;
      if (!basis) return Promise.resolve(false);
      letzter.current ??= basis;
      const neu = fn(basis.profil);
      const nr = ++zaehler.current;
      setLokal({ ...basis, profil: neu });
      setUngespeichert(null);
      const lauf = kette.current.then(async () => {
        try {
          const s = await profilSpeichern(neu);
          letzter.current = s;
          if (nr === zaehler.current) setLokal(s); // nur die letzte Antwort zählt
          return true;
        } catch (e) {
          if (nr !== zaehler.current) return false; // eine neuere Änderung ist unterwegs
          if (e instanceof ApiFehler && !e.keineAntwort && (e.status === 422 || e.status === 400)) {
            toast.zeige({ text: e.message });
            if (letzter.current) setLokal(letzter.current);
          } else {
            const grund = e instanceof ApiFehler && !e.keineAntwort ? e.message : 'Der Server ist nicht erreichbar.';
            setUngespeichert({ profil: neu, text: `${grund} Deine Änderung bleibt hier stehen.` });
          }
          return false;
        }
      });
      kette.current = lauf;
      return lauf;
    },
    [setLokal, toast],
  );

  const nochmals = useCallback(() => {
    if (ungespeichert) void aendern(() => ungespeichert.profil);
  }, [ungespeichert, aendern]);

  return { geladen, daten, aendern, stand, ungespeichert, nochmals };
}
