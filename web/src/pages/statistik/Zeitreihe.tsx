import { useId, useLayoutEffect, useRef, useState } from 'react';
import { abbrechen, animiere } from '../../bewegung';
import type { Statistik } from '../../api';
import { SCHRITT, START, WACHSEN, wachsen } from './wachsen';
import { beschriftet, monatKurz, monatMitJahr, monatsName, wochenKurz } from './logik';

const B = 300; // Breite der Zeichnung in Einheiten
const H = 140;
const OBEN = 18; // Platz für die Zahl über dem höchsten Balken
const UNTEN = 22; // Platz für die Achsenbeschriftung

/**
 * Balken je Woche (30 und 90 Tage) oder je Monat (alles), der laufende Zeitraum heller.
 * Die Zeichnung ist nur ein Bild: dieselben Zahlen stehen als Tabelle für Screenreader daneben,
 * und jeder Balken trägt seine Zahl als Text.
 */
export function Zeitreihe({ st, animiert }: { st: Statistik; animiert: boolean }) {
  const titelId = useId();
  const bild = useRef<SVGSVGElement>(null);
  const [anfang] = useState(animiert);
  // Balken wachsen von der Achse nach oben, ihre Zahlen blenden danach ein. Nur beim ersten Zeichnen.
  useLayoutEffect(() => {
    if (!anfang || !bild.current) return;
    const balken = [...bild.current.querySelectorAll('.st-balken-alt, .st-balken-laufend')];
    const zahlen = [...bild.current.querySelectorAll('.st-text-zahl')];
    const schritt = Math.min(SCHRITT, 660 / Math.max(balken.length, 1));
    const ende = [
      ...balken.map((b, i) => wachsen(b, 'scaleY(0)', START + i * schritt)),
      ...zahlen.map((z, i) => {
        const lauf = animiere(z, [{ opacity: 0 }, { opacity: 1 }], WACHSEN / 2, { delay: START + i * schritt + WACHSEN / 2, fill: 'backwards' });
        return () => abbrechen(lauf);
      }),
    ];
    return () => ende.forEach((f) => f?.());
  }, [anfang]);
  const monatlich = st.zeitraum === 'alle';
  const reihe = monatlich ? st.pro_monat : st.pro_woche;
  const n = reihe.length;
  const max = Math.max(1, ...reihe.map((r) => r.anzahl), monatlich ? st.monat.ziel : 0);
  const y = (wert: number) => OBEN + (H - OBEN - UNTEN) * (1 - wert / max);
  const slot = B / Math.max(n, 1);
  const breite = Math.min(slot * 0.9, 80);
  const label = (start: string) => (monatlich ? monatKurz(start) : wochenKurz(start));
  const einheit = monatlich ? 'Monat' : 'Woche ab';
  const erster = reihe[0];
  const ziel = st.monat.ziel > 0 ? `, Ziel ${st.monat.ziel} im Monat` : '';

  return (
    <section className="st-seite" aria-labelledby={titelId}>
      <h2 id={titelId}>{monatlich ? 'Bewerbungen pro Monat' : 'Bewerbungen pro Woche'}</h2>
      <p className="st-leise">
        {monatlich
          ? `Seit ${erster ? monatMitJahr(erster.start) : '–'}${ziel}`
          : `${st.monat.anzahl} im ${monatsName(st.monat.monat)}${ziel}`}
      </p>
      <svg ref={bild} className="st-zeit" viewBox={`0 0 ${B} ${H}`} aria-hidden="true" focusable="false">
        <line className="st-achse" x1="0" x2={B} y1={H - UNTEN} y2={H - UNTEN} />
        {monatlich && st.monat.ziel > 0 && (
          <>
            <line className="st-ziel" x1="0" x2={B} y1={y(st.monat.ziel)} y2={y(st.monat.ziel)} />
            <text className="st-text" x="0" y={y(st.monat.ziel) - 4}>
              Ziel {st.monat.ziel}
            </text>
          </>
        )}
        {reihe.map((r, i) => {
          const x = slot * i + (slot - breite) / 2;
          const hoehe = H - UNTEN - y(r.anzahl);
          const laufend = i === n - 1;
          return (
            <g key={r.start}>
              {r.anzahl > 0 && (
                <rect className={laufend ? 'st-balken-laufend' : 'st-balken-alt'} x={x} y={y(r.anzahl)} width={breite} height={hoehe} rx="3">
                  <title>
                    {einheit} {label(r.start)}: {r.anzahl} {r.anzahl === 1 ? 'Bewerbung' : 'Bewerbungen'}
                  </title>
                </rect>
              )}
              {r.anzahl > 0 && (
                <text className="st-text st-text-zahl" x={x + breite / 2} y={y(r.anzahl) - 4} textAnchor="middle">
                  {r.anzahl}
                </text>
              )}
              {beschriftet(i, n) && (
                <text className={`st-text${laufend ? ' st-text-laufend' : ''}`} x={x + breite / 2} y={H - 6} textAnchor="middle">
                  {label(r.start)}
                </text>
              )}
            </g>
          );
        })}
      </svg>
      <table className="nur-screenreader">
        <caption>{monatlich ? 'Bewerbungen pro Monat' : 'Bewerbungen pro Woche'}</caption>
        <thead>
          <tr>
            <th scope="col">{einheit}</th>
            <th scope="col">Bewerbungen</th>
          </tr>
        </thead>
        <tbody>
          {reihe.map((r, i) => (
            <tr key={r.start}>
              <th scope="row">
                {label(r.start)}
                {i === n - 1 ? ' (laufend)' : ''}
              </th>
              <td>{r.anzahl}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
