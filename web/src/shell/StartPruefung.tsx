import { useEffect, useState, type ReactNode } from 'react';
import { serverStatus } from '../api';
import { FehlerAnsicht, artAusStatus, type FehlerArt } from '../ui';

/** Was /health beim Start über den Server sagt. null: bereit (oder nichts, was eine Seite rechtfertigt). */
function artBeimStart(status: number): FehlerArt | null {
  if (status >= 200 && status < 300) return null;
  if (status === 503) return 'start'; // /health antwortet 503, solange die Datenbank nicht bereit ist
  if (status === 0) return navigator.onLine ? '504' : 'keinNetz';
  return artAusStatus(status) ?? null;
}

/**
 * Fragt beim Öffnen einmal /health ab. Ist der Server nicht bereit, steht statt der App die passende
 * Seite (Start, 504, kein Netz, ...) mit «Nochmals versuchen»; sobald er bereit ist, erscheint die App.
 * Bis die Antwort da ist, läuft die App schon, damit nichts verzögert wird.
 */
export function StartPruefung({ children }: { children: ReactNode }) {
  const [art, setArt] = useState<FehlerArt | null>(null);
  const [versuch, setVersuch] = useState(0);

  useEffect(() => {
    const ac = new AbortController();
    void serverStatus(ac.signal).then((status) => {
      if (!ac.signal.aborted) setArt(artBeimStart(status));
    });
    return () => ac.abort();
  }, [versuch]);

  if (!art) return children;
  return (
    <main className="vollseite">
      <FehlerAnsicht art={art} onNochmals={() => setVersuch((v) => v + 1)} />
    </main>
  );
}
