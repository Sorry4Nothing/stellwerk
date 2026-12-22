import { useLayoutEffect, useRef } from 'react';
import { abbrechen, animiere, fertig } from '../../bewegung';

// Länge der Textzeilen je Blatt in Zeichnungseinheiten (Blatt ist 100 breit, 140 hoch). Die erste ist der Titel.
const ZEILEN = [78, 66, 78, 58, 78, 40, 70, 78, 52, 66];
const ZEILE_MS = 240;
const ZEILE_ABSTAND = 95;
const BLATT_VERSATZ = 160; // das zweite Blatt schreibt etwas später
const HALTEN = 1400; // wie lange «Dossier bereit» noch steht

function Blatt() {
  return (
    <svg className="stellen-blatt" viewBox="0 0 100 140" fill="none" strokeLinecap="round">
      <rect width="100" height="140" rx="6" className="stellen-blatt-flaeche" />
      {ZEILEN.map((l, i) => (
        <path key={i} className={`stellen-spur${i === 0 ? ' stellen-spur-titel' : ''}`} d={`M11 ${22 + i * 12}h${l}`} pathLength={1} />
      ))}
    </svg>
  );
}

/**
 * Zierde nach einer Erzeugung, die die Person hier selbst gestartet hat: Anschreiben und Lebenslauf schreiben sich
 * Zeile für Zeile, dann springt «Dossier bereit» auf. Liegt über der Karte, hält nichts auf und fängt keine Klicks.
 * Die Meldung für Screenreader kommt von der Karte, sofort. `onFertig` räumt das Element weg (auch ohne Bewegung).
 */
export function DossierSchrift({ onFertig }: { onFertig: () => void }) {
  const wurzel = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = wurzel.current;
    if (!el) return;
    const blaetter = [...el.querySelectorAll('.stellen-blatt')];
    const chip = el.querySelector('.stellen-chip');
    const laeufe = [
      ...blaetter.map((b, i) =>
        animiere(b, [{ opacity: 0, transform: `translateY(1.5rem) rotate(${i ? 5 : -5}deg)` }, { opacity: 1, transform: 'none' }], 450, { delay: i * 110, fill: 'backwards' }),
      ),
      ...blaetter.flatMap((b, blatt) =>
        [...b.querySelectorAll('.stellen-spur')].map((z, i) =>
          animiere(z, [{ strokeDashoffset: 1, opacity: 0 }, { opacity: 1, offset: 0.05 }, { strokeDashoffset: 0, opacity: 1 }], ZEILE_MS, {
            delay: 450 + i * ZEILE_ABSTAND + blatt * BLATT_VERSATZ,
            fill: 'backwards',
          }),
        ),
      ),
      chip && animiere(chip, [{ opacity: 0, transform: 'translateY(0.9rem) scale(0.85)' }, { opacity: 1, transform: 'none' }], 420, { delay: 1750, fill: 'backwards' }),
    ];
    let aktiv = true;
    let halten: ReturnType<typeof setTimeout> | undefined;
    void Promise.all(laeufe.map((l) => fertig(l || null))).then(() => {
      if (aktiv) halten = setTimeout(onFertig, laeufe.some(Boolean) ? HALTEN : 0);
    });
    return () => {
      aktiv = false;
      clearTimeout(halten);
      laeufe.forEach((l) => abbrechen(l || null));
    };
  }, [onFertig]);

  return (
    <div ref={wurzel} className="stellen-schrift" aria-hidden="true">
      <span className="chip stellen-chip">Dossier bereit</span>
      <Blatt />
      <Blatt />
    </div>
  );
}
