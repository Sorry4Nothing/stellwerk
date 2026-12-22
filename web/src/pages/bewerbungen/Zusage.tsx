import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { Bewerbung, Status } from '../../api';
import { DAUER, KURVE_AUS, abbrechen, animiere, fertig } from '../../bewegung';
import './zusage.css';

/** Fahrzeit der Strecke; danach Puls an der Zusage-Station. */
const FAHRT_MS = 2300;
/** So lange bleibt die fertige Strecke stehen, wenn niemand klickt. */
const STEHT_MS = 4500;

// Strecke wie in der Vorschau (grau, darüber grün), in Einheiten des viewBox.
const LAENGE = 120 + 44 * Math.SQRT2 + 206;
const STATIONEN = [
  { name: 'Beworben', x: 30, y: 80, bei: 0 },
  { name: 'Antwort', x: 130, y: 80, bei: 100 / LAENGE },
  { name: 'Gespräch', x: 250, y: 36, bei: (120 + 44 * Math.SQRT2 + 56) / LAENGE },
  { name: 'Zusage', x: 400, y: 36, bei: 1 },
] as const;

/**
 * Welche Stationen die Bewerbung wirklich durchlaufen hat, vor dem Wechsel auf Zusage.
 * Nur diese leuchten auf. Wer von «Beworben» direkt zur Zusage springt, lässt Antwort und Gespräch grau.
 */
export function erreichteStationen(b: Bewerbung, vorher: Status): boolean[] {
  return [
    Boolean(b.beworben_am) || vorher === 'beworben' || vorher === 'antwort' || vorher === 'gespraech',
    Boolean(b.antwort_am) || vorher === 'antwort' || vorher === 'gespraech',
    Boolean(b.gespraech_am) || vorher === 'gespraech',
    true,
  ];
}

interface Props {
  b: Bewerbung;
  /** Status vor dem Wechsel auf Zusage. */
  vorher: Status;
  onZu: () => void;
}

/**
 * Meldung «Zusage eingetragen» mit der Strecke Beworben, Antwort, Gespräch, Zusage. Nicht modal und ohne eigene
 * Klickfläche: Eingaben gehen durch. Ein Klick irgendwo oder Escape überspringt die Fahrt und zeigt den Endzustand,
 * ohne weitere Station aufleuchten zu lassen; danach schliesst der nächste Klick oder Escape die Meldung.
 * Der Text für Screenreader steht sofort da (`role="status"`), nicht erst nach der Fahrt.
 */
export function Zusage({ b, vorher, onZu }: Props) {
  const karte = useRef<HTMLDivElement>(null);
  const lauf = useRef<Animation[]>([]);
  const schliesst = useRef(false);
  const zu = useRef(onZu);
  const [phase, setPhase] = useState<'fahrt' | 'steht'>('fahrt');
  const erreicht = erreichteStationen(b, vorher);
  const erreichtText = erreicht.join();
  useEffect(() => {
    zu.current = onZu;
  });

  useLayoutEffect(() => {
    const el = karte.current;
    if (!el) return;
    const spiele = (ziel: Element | null, keyframes: Keyframe[], ms: number, opt?: KeyframeAnimationOptions) => {
      const a = ziel ? animiere(ziel, keyframes, ms, opt) : null;
      if (a) lauf.current.push(a);
      return a;
    };
    let aktiv = true;
    spiele(el, [{ opacity: 0, transform: 'translateY(-12px)' }, { opacity: 1, transform: 'none' }], DAUER.erscheinen);
    const linie = spiele(el.querySelector('.bw-zusage-linie'), [{ strokeDashoffset: 1 }, { strokeDashoffset: 0 }], FAHRT_MS, {
      easing: 'linear',
      fill: 'backwards',
    });
    STATIONEN.forEach((s, i) => {
      if (!erreicht[i]) return; // Nie eine Station zeigen, die nicht erreicht ist.
      spiele(
        el.querySelector(`[data-station="${i}"]`),
        [
          { stroke: 'var(--aktiv)', transform: 'scale(1)' },
          { stroke: 'var(--gruen)', transform: 'scale(1.5)', offset: 0.35 },
          { stroke: 'var(--gruen)', transform: 'scale(1)' },
        ],
        450,
        { delay: s.bei * FAHRT_MS, fill: 'backwards' },
      );
    });
    spiele(
      el.querySelector('.bw-zusage-puls'),
      [
        { opacity: 0, transform: 'scale(1)' },
        { opacity: 0.9, transform: 'scale(1)', offset: 0.01 },
        { opacity: 0, transform: 'scale(5)' },
      ],
      1100,
      { delay: FAHRT_MS, fill: 'backwards' },
    );
    void fertig(linie).then(() => aktiv && setPhase('steht'));
    return () => {
      aktiv = false;
      lauf.current.forEach(abbrechen);
      lauf.current = [];
    };
    // erreicht ändert sich nur mit der Meldung selbst (key); der Text hält die Abhängigkeit stabil.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [erreichtText]);

  useEffect(() => {
    function ueberspringen() {
      lauf.current.forEach(abbrechen);
      lauf.current = [];
      setPhase('steht');
    }
    function schliessen() {
      if (schliesst.current || !karte.current) return;
      schliesst.current = true;
      const a = animiere(karte.current, [{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'translateY(-8px)' }], DAUER.schliessen, {
        easing: KURVE_AUS,
        fill: 'forwards',
      });
      void fertig(a).then(() => zu.current());
    }
    const taste = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (phase === 'fahrt') {
        e.stopPropagation(); // Das erste Escape überspringt nur, es schliesst nicht auch noch das Seitenpanel.
        ueberspringen();
      } else {
        e.stopPropagation(); // Auch das zweite Escape gehört der Meldung, das Seitenpanel dahinter bleibt offen.
        schliessen();
      }
    };
    // Nur mitgehört: die Eingabe selbst geht unverändert an ihr Ziel.
    const klick = () => (phase === 'fahrt' ? ueberspringen() : schliessen());
    document.addEventListener('keydown', taste, true);
    document.addEventListener('pointerdown', klick, true);
    const timer = phase === 'steht' ? setTimeout(schliessen, STEHT_MS) : undefined;
    return () => {
      document.removeEventListener('keydown', taste, true);
      document.removeEventListener('pointerdown', klick, true);
      clearTimeout(timer);
    };
  }, [phase]);

  const name = b.firma || 'der Firma';
  return (
    <div className="bw-zusage">
      <div ref={karte} className="bw-zusage-karte" data-phase={phase}>
        <p role="status" className="bw-zusage-text">
          <strong>Zusage eingetragen</strong>
          <span>
            {b.titel} bei {name}
          </span>
        </p>
        <svg viewBox="0 0 440 116" className="bw-zusage-svg" aria-hidden="true" focusable="false">
          <path className="bw-zusage-grund" d="M30 80H150L194 36H400" />
          <path className="bw-zusage-linie" d="M30 80H150L194 36H400" pathLength={1} />
          {STATIONEN.map((s, i) => (
            <circle key={s.name} className="bw-zusage-station" data-station={i} data-erreicht={erreicht[i] ? '' : undefined} cx={s.x} cy={s.y} r={7} />
          ))}
          <circle className="bw-zusage-puls" cx={400} cy={36} r={7} />
          {STATIONEN.map((s) => (
            <text key={s.name} x={s.x} y={s.y + 26} textAnchor="middle">
              {s.name}
            </text>
          ))}
        </svg>
      </div>
    </div>
  );
}
