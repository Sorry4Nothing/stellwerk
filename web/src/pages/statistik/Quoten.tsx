import { useId, type ReactNode } from 'react';
import { Link } from 'react-router';
import type { Quote, Statistik } from '../../api';
import { Balken } from './Balken';
import { anzahlVon, balkenBreite, datumVoll, prozentText } from './logik';

interface Props {
  st: Statistik;
  offen: boolean;
  onUmschalten: () => void;
  gespraecheId: string;
}

function Zeile({ name, sub, q, ton, extra }: { name: ReactNode; sub: string; q: Quote; ton: 'text' | 'blau' | 'gruen'; extra?: string }) {
  return (
    <li className={`st-quote${extra ? ` ${extra}` : ''}`}>
      <div className="st-quote-name">
        {name}
        <span className="st-leise">{sub}</span>
      </div>
      <Balken breite={balkenBreite(q)} ton={ton} dick />
      <span className="st-prozent">{prozentText(q)}</span>
    </li>
  );
}

/** Beworben, Antwort, Gespräch, Zusage: je Anteil aller abgeschickten Bewerbungen im Zeitraum. */
export function Quoten({ st, offen, onUmschalten, gespraecheId }: Props) {
  const titel = useId();
  const beworben: Quote = { anzahl: st.beworben, von: st.beworben, prozent: st.beworben > 0 ? 100 : null };
  return (
    <section className="st-quoten" aria-labelledby={titel}>
      <h2 id={titel}>Von der Bewerbung zur Zusage</h2>
      <p className="st-leise">
        {st.gefunden} Stellen gefunden, {st.dossiers} Dossiers geschrieben, {st.beworben} abgeschickt.
      </p>
      <ul className="st-quoten-liste">
        <Zeile name="Beworben" sub={`${st.beworben} abgeschickt`} q={beworben} ton="text" />
        <Zeile name="Antwort" sub={anzahlVon(st.antwort)} q={st.antwort} ton="blau" />
        <Zeile
          name={
            st.gespraech.anzahl > 0 ? (
              <button type="button" className="st-auf" aria-expanded={offen} aria-controls={gespraecheId} onClick={onUmschalten}>
                Gespräch
                <svg viewBox="0 0 12 12" aria-hidden="true" focusable="false">
                  <path d="M2 4.5l4 4 4-4" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
              </button>
            ) : (
              'Gespräch'
            )
          }
          sub={anzahlVon(st.gespraech)}
          q={st.gespraech}
          ton="gruen"
        />
        <Zeile name="Zusage" sub={anzahlVon(st.zusage)} q={st.zusage} ton="gruen" />
      </ul>
      {st.wenig_daten && (
        <p className="st-hinweis">
          Erst {st.beworben} {st.beworben === 1 ? 'Bewerbung' : 'Bewerbungen'}. Verlässlich werden die Quoten ab etwa {st.min_bewerbungen}.
        </p>
      )}
    </section>
  );
}

/** Die Firmen hinter den Gesprächen, jede führt zur Stelle. */
export function Gespraeche({ st, id }: { st: Statistik; id: string }) {
  return (
    <section className="st-seite" id={id} aria-labelledby={`${id}-t`}>
      <h2 id={`${id}-t`}>Diese {st.gespraeche.length} {st.gespraeche.length === 1 ? 'Gespräch' : 'Gespräche'}</h2>
      <p className="st-leise">Klick auf eine Firma öffnet die Bewerbung.</p>
      <ul className="st-gespraeche">
        {st.gespraeche.map((g) => (
          <li key={g.job_id}>
            <Link to={`/stellen/${g.job_id}`}>{g.firma || 'Firma unbekannt'}</Link>
            <span className="st-leise">{g.datum ? datumVoll(g.datum) : ''}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
