import { Link } from 'react-router';
import type { ApiZustand } from '../../api/useApi';
import type { VersandUebersicht } from '../../api';
import { zahl } from '../../ui';
import { fristText, monatsName } from '../nachweis/logik';

/** «Dezember: 7 von 10 verschickt, 5 im Job-Room, Frist 5. Januar». Der Teil zum Job-Room fehlt, solange der Nachweis aus ist. Ohne Ziel nur die Zahl und der Weg zur Einstellung. */
export function Monatsstand({ stand }: { stand: ApiZustand<VersandUebersicht> & { neuLaden: () => void } }) {
  if (stand.zustand === 'laden') return <p className="bw-monat">Monatsstand wird geladen</p>;
  if (stand.zustand === 'fehler') {
    return (
      <p className="bw-monat">
        Monatsstand nicht geladen.{' '}
        <button type="button" className="bw-schritt" onClick={stand.neuLaden}>
          Monatsstand neu laden
        </button>
      </p>
    );
  }
  const { monat, verschickt, ziel, nachweis, vormonat } = stand.daten;
  return (
    <>
      {vormonat && (
        <p className="bw-monat">
          {monatsName(vormonat.monat)}: <strong>{zahl(vormonat.verschickt - vormonat.uebertragen)} noch nicht im Job-Room</strong>, Frist {fristText(vormonat.frist)}{' '}
          <Link to={`/bewerbungen/nachweis?monat=${vormonat.monat}`}>{monatsName(vormonat.monat)} nachweisen</Link>
        </p>
      )}
      <p className="bw-monat">
        {monatsName(monat)}: <strong>{ziel > 0 ? `${zahl(verschickt)} von ${zahl(ziel)} verschickt` : `${zahl(verschickt)} verschickt`}</strong>
        {nachweis && (
          <>
            , {zahl(nachweis.uebertragen)} im Job-Room, Frist {fristText(nachweis.frist)} <Link to="/bewerbungen/nachweis">Nachweis öffnen</Link>
          </>
        )}
        {ziel === 0 && (
          <>
            {' '}
            <Link to="/einstellungen">Monatsziel setzen</Link>
          </>
        )}
      </p>
    </>
  );
}
