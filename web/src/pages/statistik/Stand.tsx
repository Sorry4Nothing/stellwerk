import { useId } from 'react';
import type { Statistik } from '../../api';
import { dauerHinweis, dauerTitel, dauerWert } from './logik';

const TON: Record<string, string> = {
  wartet: 'st-ton-blau',
  antwort: 'st-ton-akzent',
  gespraech: 'st-ton-gruen',
  zusage: 'st-ton-text',
  absage: 'st-ton-dunkel',
  beendet: 'st-ton-rand',
};

/** Wo alle Bewerbungen gerade stehen, als geteilter Balken mit Legende, dazu die Antwortdauer. */
export function Stand({ st }: { st: Statistik }) {
  const titel = useId();
  const zeilen = st.stand.filter((z) => z.anzahl > 0);
  const gesamt = zeilen.reduce((summe, z) => summe + z.anzahl, 0);
  const median = st.antwortdauer.median_tage;
  // Zwischen den Teilen liegt ein Rand in Seitenfarbe, damit sie nicht allein an der Farbe zu unterscheiden sind.
  return (
    <section className="st-seite" aria-labelledby={titel}>
      <h2 id={titel}>Wo alle gerade stehen</h2>
      <p className="st-leise">
        {st.beworben} {st.beworben === 1 ? 'Bewerbung' : 'Bewerbungen'}
      </p>
      <svg className="st-geteilt" width="100%" height="30" aria-hidden="true" focusable="false">
        {zeilen.map((z, i) => {
          const start = (100 * zeilen.slice(0, i).reduce((summe, v) => summe + v.anzahl, 0)) / gesamt;
          return (
            <rect key={z.schluessel} className={`st-fuell st-teil ${TON[z.schluessel]}`} x={`${start}%`} width={`${(100 * z.anzahl) / gesamt}%`} height="30" rx="8" />
          );
        })}
      </svg>
      <ul className="st-legende">
        {zeilen.map((z) => (
          <li key={z.schluessel}>
            <svg viewBox="0 0 10 10" aria-hidden="true" focusable="false">
              <rect className={`st-fuell ${TON[z.schluessel]}`} width="10" height="10" rx="2" />
            </svg>
            <span>{z.name}</span>
            <span className="st-zahl">{z.anzahl}</span>
          </li>
        ))}
      </ul>
      <div className="st-dauer">
        <div>
          <span>{dauerTitel(median)}</span>
          <span className="st-leise">{dauerHinweis(st.antwortdauer)}</span>
        </div>
        <span className="st-gross">{median === null ? '–' : dauerWert(median)}</span>
      </div>
    </section>
  );
}
