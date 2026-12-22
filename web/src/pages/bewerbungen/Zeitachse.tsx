import type { Bewerbung } from '../../api';
import { datumCH } from '../../ui';
import { achse, balken, firmaOderTitel, statusZeile, type BalkenArt } from './logik';

const BREITE = 600;
const BALKEN_NAME: Record<BalkenArt, string> = {
  dossier: 'Dossier',
  wartet: 'Wartet auf Antwort',
  dran: 'Du bist dran',
  gespraech: 'Gespräch oder Zusage',
};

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
  const zeilen = liste.map((b) => ({ b, balken: balken(b, jetzt) }));
  const a = achse(zeilen.map((z) => z.balken), jetzt);
  const x = (t: number) => ((t - a.von) / (a.bis - a.von)) * BREITE;
  const heute = x(jetzt.getTime());

  return (
    <div className="bw-zeit karte">
      <div className="bw-zeit-zeile bw-zeit-kopf" aria-hidden="true">
        <span />
        <svg viewBox={`0 0 ${BREITE} 22`} className="bw-zeit-svg">
          {a.ticks.filter((t) => Math.abs(x(t.t) - heute) > 40).map((t) => (
            <text key={t.t} x={x(t.t)} y="15" className="bw-zeit-tick">
              {t.label}
            </text>
          ))}
          <text x={Math.min(heute, BREITE - 28)} y="15" className="bw-zeit-heute-text">
            heute
          </text>
        </svg>
      </div>
      <ul className="bw-zeit-liste">
        {zeilen.map(({ b, balken: bs }) => {
          const zeile = statusZeile(b, jetzt);
          const beschreibung = bs
            .map((s) => `${BALKEN_NAME[s.art]} ${datumCH(new Date(s.von))} bis ${datumCH(new Date(s.bis))}`)
            .join(', ');
          return (
            <li key={b.id} className="bw-zeit-zeile">
              <div className="bw-zeit-name">
                <button type="button" onClick={() => onOeffnen(b)}>
                  {firmaOderTitel(b)}
                </button>
                <p className={`bw-zeile bw-ton-${zeile.ton}`}>{zeile.text}</p>
              </div>
              <svg viewBox={`0 0 ${BREITE} 40`} className="bw-zeit-svg" role="img" aria-label={`${b.titel}: ${beschreibung}`}>
                {bs.map((s, i) => {
                  const von = x(s.von);
                  return <rect key={i} x={von} y="14" width={Math.max(8, x(s.bis) - von)} height="12" rx="6" className={`bw-balken bw-balken-${s.art}`} />;
                })}
                <line x1={heute} x2={heute} y1="0" y2="40" className="bw-zeit-heute" />
              </svg>
            </li>
          );
        })}
      </ul>
      <ul className="bw-legende" aria-label="Legende">
        {(Object.keys(BALKEN_NAME) as BalkenArt[]).map((art) => (
          <li key={art}>
            <span className={`bw-punkt bw-balken-${art}`} aria-hidden="true" />
            {BALKEN_NAME[art]}
          </li>
        ))}
      </ul>
    </div>
  );
}
