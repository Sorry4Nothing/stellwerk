import { useEffect, useRef, useState } from 'react';
import type { Bewerbung } from '../../api';
import { datumCH } from '../../ui';
import { achse, balken, firmaOderTitel, statusZeile, zeilenRang, type BalkenArt } from './logik';

/** Höhe einer Zeile in Pixel, gleich wie `.bw-zeit-zeile` im CSS. Die Zeichnung ist 1:1 in Pixeln, damit die Schrift nicht mitskaliert. */
const ZEILE = 56;
const BALKEN_HOEHE = 12;
const BALKEN_NAME: Record<BalkenArt, string> = {
  dossier: 'Dossier',
  wartet: 'Wartet auf Antwort',
  dran: 'Du bist dran',
  gespraech: 'Gespräch oder Zusage',
};

/** Breite des Elements in Pixel, nachgeführt bei jeder Grössenänderung. Ohne ResizeObserver (Tests) bleibt der Startwert. */
function useBreite<T extends HTMLElement>(start: number) {
  const ref = useRef<T>(null);
  const [breite, setBreite] = useState(start);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const messen = () => setBreite(Math.max(1, Math.floor(el.getBoundingClientRect().width)));
    messen();
    const beobachter = new ResizeObserver(messen);
    beobachter.observe(el);
    return () => beobachter.disconnect();
  }, []);
  return [ref, breite] as const;
}

interface Props {
  liste: readonly Bewerbung[];
  jetzt: Date;
  onOeffnen: (b: Bewerbung) => void;
}

/**
 * Eine Zeile je Bewerbung, Balken von der ersten Sichtung bis heute. Die Balken sind SVG
 * (keine Inline-Styles nötig). Wer keinen Balken sieht, liest den Text in der Zeile.
 */
export function Zeitachse({ liste, jetzt, onOeffnen }: Props) {
  const [flaeche, breite] = useBreite<HTMLDivElement>(600);
  const sortiert = [...liste].sort((a, b) => zeilenRang(a, jetzt) - zeilenRang(b, jetzt));
  const zeilen = sortiert.map((b) => ({ b, balken: balken(b, jetzt) }));
  const a = achse(zeilen.map((z) => z.balken), jetzt);
  const x = (t: number) => ((t - a.von) / (a.bis - a.von)) * breite;
  const heute = x(jetzt.getTime());
  // Bei vielen Wochen auf schmaler Fläche nur jede n-te Marke, damit sich die Daten nicht berühren.
  const wochenBreite = a.ticks.length > 1 ? x(a.ticks[1]!.t) - x(a.ticks[0]!.t) : breite;
  const jede = Math.max(1, Math.ceil(60 / wochenBreite));

  return (
    <>
      <div className="bw-zeit karte">
        <div className="bw-zeit-zeile bw-zeit-kopf" aria-hidden="true">
          <span />
          <div ref={flaeche}>
            <svg width={breite} height="32" viewBox={`0 0 ${breite} 32`} className="bw-zeit-svg">
              {a.ticks
                .filter((_, i) => i % jede === 0)
                .filter((t) => Math.abs(x(t.t) - heute) > 44 && x(t.t) < breite - 24)
                .map((t) => (
                  <text key={t.t} x={x(t.t)} y="22" className="bw-zeit-tick">
                    {t.label}
                  </text>
                ))}
              <text x={Math.min(heute, breite - 36)} y="22" className="bw-zeit-heute-text">
                heute
              </text>
              <line x1={heute} x2={heute} y1="28" y2="32" className="bw-zeit-heute" />
            </svg>
          </div>
        </div>
        <ul className="bw-zeit-liste">
          {zeilen.map(({ b, balken: bs }) => {
            const zeile = statusZeile(b, jetzt);
            const beschreibung = bs
              .map((s) => `${BALKEN_NAME[s.art]} ${datumCH(new Date(s.von))} bis ${datumCH(new Date(s.bis))}`)
              .join(', ');
            const letzter = bs[bs.length - 1];
            return (
              <li key={b.id} className="bw-zeit-zeile">
                <div className="bw-zeit-name">
                  <button type="button" onClick={() => onOeffnen(b)}>
                    {firmaOderTitel(b)}
                  </button>
                  <p className={`bw-zeile bw-ton-${zeile.ton}`}>{zeile.text}</p>
                </div>
                <svg width={breite} height={ZEILE} viewBox={`0 0 ${breite} ${ZEILE}`} className="bw-zeit-svg" role="img" aria-label={`${b.titel}: ${beschreibung}`}>
                  {bs.map((s, i) => {
                    const von = x(s.von);
                    return (
                      <rect
                        key={i}
                        x={von}
                        y={(ZEILE - BALKEN_HOEHE) / 2}
                        width={Math.max(10, x(s.bis) - von)}
                        height={BALKEN_HOEHE}
                        rx={BALKEN_HOEHE / 2}
                        className={`bw-balken bw-balken-${s.art}`}
                      />
                    );
                  })}
                  {b.status === 'absage' && letzter && <circle cx={Math.max(x(letzter.bis), x(letzter.von) + 10) + 2} cy={ZEILE / 2} r="6" className="bw-balken-ende" />}
                  <line x1={heute} x2={heute} y1="0" y2={ZEILE} className="bw-zeit-heute" />
                </svg>
              </li>
            );
          })}
        </ul>
      </div>
      <ul className="bw-legende" aria-label="Legende">
        {(Object.keys(BALKEN_NAME) as BalkenArt[]).map((art) => (
          <li key={art}>
            <span className={`bw-punkt bw-balken-${art}`} aria-hidden="true" />
            {BALKEN_NAME[art]}
          </li>
        ))}
      </ul>
    </>
  );
}
