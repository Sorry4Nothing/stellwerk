import { Button } from '../../ui';
import type { Speicherstand } from './useEinstellungen';

/** Kurze Rückmeldung zum automatischen Speichern. Die Live-Region meldet es auch Screenreadern. */
export function SpeicherAnzeige({ stand, bereitText = '' }: { stand: Speicherstand; bereitText?: string }) {
  const text = { bereit: bereitText, speichert: 'Speichert …', gespeichert: 'Gespeichert', fehler: '' }[stand];
  return (
    <p className="speicher-anzeige" role="status" data-stand={stand}>
      {text}
    </p>
  );
}

/** Wenn das Speichern scheitert: sagen, was los ist, dass die Eingabe stehen bleibt, und wie es weitergeht. */
export function SpeicherFehler({ fehler, onNochmals }: { fehler?: { text: string; nochmals: boolean }; onNochmals: () => void }) {
  if (!fehler) return null;
  return (
    <section className="zustand zustand-fehler" role="alert">
      <h2>Nicht gespeichert</h2>
      <p>{fehler.nochmals ? `${fehler.text} Deine Änderung bleibt hier stehen.` : fehler.text}</p>
      {fehler.nochmals && <Button onClick={onNochmals}>Nochmals speichern</Button>}
    </section>
  );
}
