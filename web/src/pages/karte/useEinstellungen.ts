// Einstellungen laden und automatisch speichern. Änderungen gelten sofort in der
// Oberfläche, gehen kurz verzögert (Entprellen) gesammelt an den Server und
// zeigen «Speichert» und «Gespeichert». Die Adresse geht einzeln und sofort,
// weil der Server sie erst nachschlagen muss und sie scheitern kann.
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ApiFehler,
  KEINE_ANTWORT,
  einstellungenAendern,
  einstellungenLesen,
  useApi,
  type Einstellungen,
  type EinstellungenPatch,
} from '../../api';

export type Speicherstand = 'bereit' | 'speichert' | 'gespeichert' | 'fehler';
export type Aenderung = Omit<EinstellungenPatch, 'adresse'>;

/** Nacheinander gemeldete Änderungen zusammenführen: Neueres gewinnt. */
export function zusammen(alt: Aenderung, neu: Aenderung): Aenderung {
  const suche = alt.suche || neu.suche ? { suche: { ...alt.suche, ...neu.suche } } : {};
  return { ...alt, ...neu, ...suche };
}

function anwenden(basis: Einstellungen, a: Aenderung): Einstellungen {
  const { suche, ...rest } = a;
  return { ...basis, ...rest, suche: { ...basis.suche, ...suche } };
}

const leer = (a: Aenderung) => Object.keys(a).length === 0;

const fehlerText = (e: unknown) => (e instanceof ApiFehler ? e.message : KEINE_ANTWORT);

/** `nachSpeichern` läuft nach jedem erfolgreichen Speichern, z. B. um die Karte neu zu laden. */
export function useEinstellungen(nachSpeichern?: () => void) {
  const stand = useApi((signal) => einstellungenLesen({ signal }));
  const [server, setServer] = useState<Einstellungen>(); // letzte Antwort des Servers
  const [ungespeichert, setUngespeichert] = useState<Aenderung>({}); // lokal geändert, vom Server noch nicht bestätigt
  const [speicher, setSpeicher] = useState<Speicherstand>('bereit');
  const [speicherFehler, setSpeicherFehler] = useState<{ text: string; nochmals: boolean }>();
  const [adressFehler, setAdressFehler] = useState<string>();
  const [adresseSucht, setAdresseSucht] = useState(false);

  const wartend = useRef<Aenderung>({});
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const danach = useRef(nachSpeichern);
  useEffect(() => {
    danach.current = nachSpeichern;
  });

  const senden = useCallback(async () => {
    clearTimeout(timer.current);
    const paket = wartend.current;
    if (leer(paket)) return;
    wartend.current = {};
    setSpeicher('speichert');
    setSpeicherFehler(undefined);
    try {
      const antwort = await einstellungenAendern(paket);
      setServer(antwort);
      if (leer(wartend.current)) setUngespeichert({});
      setSpeicher('gespeichert');
      danach.current?.();
    } catch (e) {
      setSpeicher('fehler');
      if (e instanceof ApiFehler && !e.keineAntwort && e.status < 500) {
        // Der Server lehnt die Eingabe ab: erneutes Senden hilft nicht, die Anzeige springt zurück.
        wartend.current = {};
        setUngespeichert({});
        setSpeicherFehler({ text: e.message, nochmals: false });
      } else {
        wartend.current = zusammen(paket, wartend.current);
        setSpeicherFehler({ text: fehlerText(e), nochmals: true });
      }
    }
  }, []);

  const aendern = useCallback(
    (a: Aenderung, verzoegerungMs = 500) => {
      wartend.current = zusammen(wartend.current, a);
      setUngespeichert((u) => zusammen(u, a));
      setSpeicher((s) => (s === 'speichert' ? s : 'bereit'));
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void senden(), verzoegerungMs);
    },
    [senden],
  );

  /** Gibt true zurück, wenn die Adresse gefunden und gespeichert wurde. */
  const adresseSetzen = useCallback(async (text: string) => {
    setAdresseSucht(true);
    setAdressFehler(undefined);
    try {
      const antwort = await einstellungenAendern({ adresse: text });
      setServer(antwort);
      setSpeicher('gespeichert');
      danach.current?.();
      return true;
    } catch (e) {
      setAdressFehler(e instanceof ApiFehler && e.status === 422 ? 'Adresse nicht gefunden' : fehlerText(e));
      return false;
    } finally {
      setAdresseSucht(false);
    }
  }, []);

  /** Aktuellen Stand vom Server holen (z. B. für «Prüfen» bei der Verbindung zu Claude). */
  const auffrischen = useCallback(async () => {
    setServer(await einstellungenLesen());
  }, []);

  // Beim Verlassen der Seite gehen noch wartende Änderungen sofort an den Server.
  useEffect(
    () => () => {
      clearTimeout(timer.current);
      if (!leer(wartend.current)) void einstellungenAendern(wartend.current).catch(() => undefined);
    },
    [],
  );

  const basis = server ?? stand.daten;
  const daten = basis ? anwenden(basis, ungespeichert) : undefined;
  return {
    zustand: basis ? ('fertig' as const) : stand.zustand,
    fehler: stand.fehler,
    neuLaden: stand.neuLaden,
    daten,
    speicher,
    speicherFehler,
    nochmals: senden,
    aendern,
    adresseSetzen,
    adressFehler,
    adresseSucht,
    auffrischen,
  };
}
