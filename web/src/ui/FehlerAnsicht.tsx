import { useEffect, useRef } from 'react';
import { serverStatus } from '../api/client';
import { Button } from './Button';
import { FEHLERARTEN, type FehlerArt } from './fehlerarten';
import { Fehlerseite } from './Fehlerseite';
import { useSeitentitel } from './useSeitentitel';

/** Wie oft «503» und «Start» nachsehen, ob der Server bereit ist. */
const INTERVALL_MS = 5000;

/**
 * Geht von selbst weiter, sobald es geht: «kein Netz» beim Ereignis `online`,
 * «503» und «Start», sobald /health wieder ok antwortet. Nachgesehen wird nur /health,
 * damit die Seite dazwischen nicht flackert.
 */
function useVonSelbstWeiter(art: FehlerArt, weiter: (() => void) | undefined) {
  const ref = useRef(weiter);
  useEffect(() => {
    ref.current = weiter;
  });
  const hat = weiter !== undefined;

  useEffect(() => {
    if (!hat) return;
    if (art === 'keinNetz') {
      const los = () => ref.current?.();
      window.addEventListener('online', los);
      return () => window.removeEventListener('online', los);
    }
    if (art === '503' || art === 'start') {
      const ac = new AbortController();
      const takt = setInterval(() => {
        void serverStatus(ac.signal).then((status) => {
          if (status >= 200 && status < 300 && !ac.signal.aborted) ref.current?.();
        });
      }, INTERVALL_MS);
      return () => {
        clearInterval(takt);
        ac.abort();
      };
    }
  }, [art, hat]);
}

interface Props {
  art: FehlerArt;
  /** Lädt neu, was fehlgeschlagen ist. Ohne Angabe lädt der Knopf die ganze Seite neu. */
  onNochmals?: () => void;
  /** Innerhalb einer Seite mit eigener h1 (siehe `Fehlerseite`). */
  eingebettet?: boolean;
}

/** Fehlerseite zu einer `FehlerArt`: Text, Gleis und Knopf aus dem Design, Fokus auf der Überschrift. */
export function FehlerAnsicht({ art, onNochmals, eingebettet }: Props) {
  const a = FEHLERARTEN[art];
  useSeitentitel(eingebettet ? undefined : a.titel); // eingebettet gehört der Titel der Seite
  useVonSelbstWeiter(art, onNochmals);
  return (
    <Fehlerseite
      code={a.code}
      gleis={a.gleis}
      titel={a.titel}
      text={a.text}
      rolle={a.rolle}
      fokus
      eingebettet={eingebettet}
      aktionen={
        <Button variante="primaer" onClick={onNochmals ?? (() => window.location.reload())}>
          {a.knopf}
        </Button>
      }
    />
  );
}
