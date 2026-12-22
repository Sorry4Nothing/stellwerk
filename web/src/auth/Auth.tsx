import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { ABGEMELDET, ApiFehler, quellenListe, tokenSpeicher } from '../api';

interface AuthKontext {
  angemeldet: boolean;
  /** Prüft das Token mit GET /sources und merkt es sich nur bei Erfolg. Wirft ApiFehler. */
  anmelden: (token: string) => Promise<void>;
  abmelden: () => void;
}

const Kontext = createContext<AuthKontext | null>(null);

export function useAuth(): AuthKontext {
  const k = useContext(Kontext);
  if (!k) throw new Error('useAuth braucht einen AuthProvider');
  return k;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [angemeldet, setAngemeldet] = useState(() => tokenSpeicher.lesen() !== null);

  // Die API meldet 401: Token ist ungültig oder abgelaufen, zurück zur Anmeldung.
  useEffect(() => {
    const bei = () => setAngemeldet(false);
    window.addEventListener(ABGEMELDET, bei);
    return () => window.removeEventListener(ABGEMELDET, bei);
  }, []);

  const anmelden = useCallback(async (token: string) => {
    tokenSpeicher.setzen(token);
    try {
      await quellenListe();
      setAngemeldet(true);
    } catch (e) {
      tokenSpeicher.loeschen();
      throw e;
    }
  }, []);

  const abmelden = useCallback(() => {
    tokenSpeicher.loeschen();
    setAngemeldet(false);
  }, []);

  const wert = useMemo(() => ({ angemeldet, anmelden, abmelden }), [angemeldet, anmelden, abmelden]);
  return <Kontext.Provider value={wert}>{children}</Kontext.Provider>;
}

/** Zeigt die Anmeldeseite, solange kein gültiges Token da ist. */
export function Anmeldeschranke({ anmeldung, children }: { anmeldung: ReactNode; children: ReactNode }) {
  return useAuth().angemeldet ? children : anmeldung;
}

export function anmeldeFehlerText(e: unknown): string {
  if (e instanceof ApiFehler) {
    if (e.status === 401) return 'Das Token stimmt nicht. Prüfe es und versuche es nochmals.';
    if (e.status === 429) return 'Zu viele Versuche. Warte eine Minute und versuche es nochmals.';
    if (e.keineAntwort) return 'Der Server hat nicht geantwortet. Es ist nichts verloren.';
    return e.message;
  }
  return 'Anmelden hat nicht geklappt.';
}
