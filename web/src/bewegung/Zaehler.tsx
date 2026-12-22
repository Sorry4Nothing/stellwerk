import { useEffect, useRef, useState } from 'react';
import { DAUER } from './tokens';
import { useReduziert } from './reduziert';

interface Optionen {
  /** Dauer des Hochzählens in ms. */
  dauer?: number;
  /** Wartezeit vor dem Start in ms (z. B. bis der Balken anläuft). */
  verzoegerung?: number;
  /** Beim ersten Zeichnen von 0 hochzählen, sonst steht der Wert gleich da. */
  ab0?: boolean;
  /** false: Wert springt sofort (stilles Nachladen). Standard true. */
  animiert?: boolean;
}

const sanft = (x: number) => 1 - (1 - x) ** 3.6; // wie die Vorschau

/**
 * Zahl, die zum Zielwert hochzählt. Rückgabe: angezeigter Wert und ob noch gezählt wird.
 * Ein neuer Zielwert mitten im Zählen startet vom aktuellen Wert aus (unterbrechbar).
 * «Bewegung reduzieren» und `animiert: false`: sofort der Zielwert.
 */
export function useHochzaehlen(ziel: number, { dauer = DAUER.einblenden * 2, verzoegerung = 0, ab0 = false, animiert = true }: Optionen = {}) {
  const reduziert = useReduziert();
  const sofort = !animiert || reduziert || typeof requestAnimationFrame !== 'function';
  // Der Wert, der zuletzt auf dem Bildschirm stand: Startpunkt, wenn ein neues Ziel mitten im Zählen kommt.
  const [wert, setWert] = useState(ab0 && !sofort ? 0 : ziel);
  const gezeigt = useRef(wert);

  useEffect(() => {
    if (sofort) {
      gezeigt.current = ziel;
      return;
    }
    const von = gezeigt.current;
    let bild = 0;
    let start = 0;
    const takt = (jetzt: number) => {
      start ||= jetzt;
      const x = Math.min(1, Math.max(0, (jetzt - start - verzoegerung) / dauer));
      gezeigt.current = x >= 1 ? ziel : Math.round(von + (ziel - von) * sanft(x));
      setWert(gezeigt.current);
      if (x < 1) bild = requestAnimationFrame(takt);
    };
    bild = requestAnimationFrame(takt);
    return () => cancelAnimationFrame(bild);
  }, [ziel, dauer, verzoegerung, sofort]);

  const aktuell = sofort ? ziel : wert;
  return { wert: aktuell, laeuft: aktuell !== ziel };
}

interface Props extends Optionen {
  wert: number;
  /** Anzeige, z. B. mit Tausendertrennung. Standard: ganze Zahl. */
  format?: (n: number) => string;
}

/**
 * Zahl mit Hochzählen. Screenreader bekommen nur den Endwert: Solange gezählt wird, ist die laufende
 * Zahl für sie verborgen und der Endwert steht als versteckter Text daneben.
 */
export function Zaehler({ wert, format = String, ...optionen }: Props) {
  const { wert: gezeigt, laeuft } = useHochzaehlen(wert, optionen);
  if (!laeuft) return <>{format(gezeigt)}</>;
  return (
    <>
      <span aria-hidden="true">{format(gezeigt)}</span>
      <span className="nur-screenreader">{format(wert)}</span>
    </>
  );
}
