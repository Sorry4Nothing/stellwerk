import { useEffect } from 'react';
import { useBlocker } from 'react-router';
import { Button } from './Button';
import { Dialog, DialogAktionen } from './Dialog';

/**
 * Warnt, solange `aktiv` ist, vor dem Verlassen der Seite: beim Klick auf einen Link und bei «Zurück» mit eigenem
 * Dialog, beim Schliessen und Neuladen mit der Rückfrage des Browsers. Wechsel in der gleichen Adresse (`?teil=`) sind frei.
 */
export function UngespeichertWarnung({ aktiv, text }: { aktiv: boolean; text: string }) {
  const sperre = useBlocker(({ currentLocation, nextLocation }) => aktiv && currentLocation.pathname !== nextLocation.pathname);

  useEffect(() => {
    if (!aktiv) return;
    const halt = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', halt);
    return () => window.removeEventListener('beforeunload', halt);
  }, [aktiv]);

  return (
    <Dialog offen={sperre.state === 'blocked'} onSchliessen={() => sperre.reset?.()} titel="Ohne Speichern weggehen?">
      <p>{text}</p>
      <DialogAktionen>
        <Button onClick={() => sperre.reset?.()}>Hier bleiben</Button>
        <Button variante="gefaehrlich" onClick={() => sperre.proceed?.()}>
          Ohne Speichern weggehen
        </Button>
      </DialogAktionen>
    </Dialog>
  );
}
