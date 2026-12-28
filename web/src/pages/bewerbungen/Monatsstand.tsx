import { Link } from 'react-router';
import type { ApiZustand } from '../../api/useApi';
import type { VersandUebersicht } from '../../api';
import { zahl } from '../../ui';

/** «2026-12» -> «Dezember» */
const monatsName = (monat: string) => new Intl.DateTimeFormat('de-CH', { month: 'long', timeZone: 'UTC' }).format(new Date(`${monat}-01T00:00:00Z`));

/** «Dezember: 7 von 10 verschickt». Ohne Ziel nur die Zahl und der Weg zur Einstellung. */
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
  const { monat, verschickt, ziel } = stand.daten;
  return (
    <p className="bw-monat">
      {monatsName(monat)}: <strong>{ziel > 0 ? `${zahl(verschickt)} von ${zahl(ziel)} verschickt` : `${zahl(verschickt)} verschickt`}</strong>
      {ziel === 0 && (
        <>
          {' '}
          <Link to="/einstellungen">Monatsziel setzen</Link>
        </>
      )}
    </p>
  );
}
