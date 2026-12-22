import { prozent } from './format';

/** «91 %». Ohne Bewertung (null) steht «noch nicht bewertet», nie eine erfundene Zahl. */
export function MatchAnzeige({ match }: { match: number | null | undefined }) {
  if (match === null || match === undefined) return <span className="match-leer">noch nicht bewertet</span>;
  return (
    <span className="match" aria-label={`Match ${match} Prozent`}>
      {prozent(match)}
    </span>
  );
}
