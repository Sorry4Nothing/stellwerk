import { useId, type ReactNode } from 'react';
import { Link } from 'react-router';
import type { Quote, Statistik } from '../../api';
import { Balken } from './Balken';
import { Prozent } from './Prozent';
import { anzahlVon, balkenBreite, datumVoll } from './logik';
import { SCHRITT, START } from './wachsen';

interface Props {
  st: Statistik;
  offen: boolean;
  onUmschalten: () => void;
  gespraecheId: string;
  /** Beim Öffnen wachsen die Balken und die Prozente zählen mit. */
  animiert: boolean;
}

function Zeile({ name, sub, q, ton, extra, nr, animiert }: { name: ReactNode; sub: string; q: Quote; ton: 'text' | 'blau' | 'gruen'; extra?: string; nr: number; animiert: boolean }) {
  const verzoegerung = START + nr * SCHRITT;
  return (
    <li className={`st-quote${extra ? ` ${extra}` : ''}`}>
      <div className="st-quote-name">
        {name}
        <span className="st-leise">{sub}</span>
      </div>
      <Balken breite={balkenBreite(q)} ton={ton} dick animiert={animiert} verzoegerung={verzoegerung} />
      <span className="st-prozent">
        <Prozent q={q} animiert={animiert} verzoegerung={verzoegerung} />
      </span>
    </li>
  );
}

/** Beworben, Antwort, Gespräch, Zusage: je Anteil aller abgeschickten Bewerbungen im Zeitraum. */
export function Quoten({ st, offen, onUmschalten, gespraecheId, animiert }: Props) {
  const titel = useId();
  const beworben: Quote = { anzahl: st.beworben, von: st.beworben, prozent: st.beworben > 0 ? 100 : null };
  return (
    <section className="st-quoten" aria-labelledby={titel}>
      <h2 id={titel}>Von der Bewerbung zur Zusage</h2>
      <p className="st-leise">
        {st.gefunden} Stellen gefunden, {st.dossiers} Dossiers geschrieben, {st.beworben} abgeschickt.
      </p>
      <ul className="st-quoten-liste">
        <Zeile name="Beworben" sub={`${st.beworben} abgeschickt`} q={beworben} ton="text" nr={0} animiert={animiert} />
        <Zeile name="Antwort" sub={anzahlVon(st.antwort)} q={st.antwort} ton="blau" nr={1} animiert={animiert} />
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
          nr={2}
          animiert={animiert}
        />
        <Zeile name="Zusage" sub={anzahlVon(st.zusage)} q={st.zusage} ton="gruen" nr={3} animiert={animiert} />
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
