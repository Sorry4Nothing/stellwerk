import { DatumFeld, Segment, UhrzeitFeld } from '../../ui';
import type { ZeitErgebnis, Zeitwahl } from './logik';

const ARTEN = [
  { wert: 'sofort', label: 'Sofort' },
  { wert: 'spaeter', label: 'Später' },
] as const;

interface Props {
  wahl: Zeitwahl;
  onChange: (w: Zeitwahl) => void;
  fehler?: ZeitErgebnis['fehler'];
  /** Beim Ändern eines geplanten Versands gibt es kein «Sofort». */
  nurSpaeter?: boolean;
  gesperrt?: boolean;
}

/** Sofort oder an einem Tag zu einer Uhrzeit. */
export function ZeitFelder({ wahl, onChange, fehler, nurSpaeter, gesperrt }: Props) {
  return (
    <fieldset className="vs-zeit" disabled={gesperrt}>
      <legend className="nur-screenreader">Wann verschicken</legend>
      {!nurSpaeter && <Segment legende="Zeitpunkt" wert={wahl.art} optionen={ARTEN} onChange={(art) => onChange({ ...wahl, art })} />}
      {(nurSpaeter || wahl.art === 'spaeter') && (
        <>
          <div className="vs-zeit-felder">
            <DatumFeld label="Datum" value={wahl.datum} onChange={(datum) => onChange({ ...wahl, datum })} fehler={fehler?.feld === 'datum' ? fehler.text : undefined} />
            <UhrzeitFeld label="Uhrzeit" value={wahl.zeit} onChange={(zeit) => onChange({ ...wahl, zeit })} />
          </div>
          {fehler?.feld === 'zeit' && (
            <p className="feld-fehler" role="alert">
              {fehler.text}
            </p>
          )}
          <p className="feld-hinweis">Schweizer Zeit</p>
        </>
      )}
    </fieldset>
  );
}
