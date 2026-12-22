// Einfache Balken als SVG. Farben nur über Klassen (Tokens in statistik.css), die Zahl steht immer als Text daneben.
import { useLayoutEffect, useRef, useState } from 'react';
import { wachsen } from './wachsen';

interface Props {
  /** Breite in Prozent (0 bis 100). */
  breite: number;
  ton?: 'text' | 'blau' | 'gruen';
  /** Für die grossen Quoten, sonst schlank. */
  dick?: boolean;
  /** Beim Öffnen wachsen lassen. Zählt nur beim ersten Zeichnen: Nachladen verschiebt den Balken ohne Bewegung. */
  animiert?: boolean;
  /** Wartezeit in ms bis zum Start. */
  verzoegerung?: number;
}

/** Waagrechter Balken, wächst bei `animiert` von links. */
export function Balken({ breite, ton = 'text', dick = false, animiert = false, verzoegerung = 0 }: Props) {
  const b = Math.min(100, Math.max(0, breite));
  const h = dick ? 30 : 10;
  const rx = dick ? 8 : 5;
  const fuell = useRef<SVGRectElement>(null);
  const [anfang] = useState(animiert);
  // Ursprung der Skalierung ist die linke Kante der Zeichnung (SVG-Standard).
  useLayoutEffect(() => (anfang ? wachsen(fuell.current, 'scaleX(0)', verzoegerung) : undefined), [anfang, verzoegerung]);
  return (
    <svg className="st-balken" width="100%" height={h} aria-hidden="true" focusable="false">
      <rect className="st-spur" width="100%" height={h} rx={rx} />
      {b > 0 && <rect ref={fuell} className={`st-fuell st-ton-${ton}`} width={`${b}%`} height={h} rx={rx} />}
    </svg>
  );
}
