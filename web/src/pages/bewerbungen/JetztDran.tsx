import { Link } from 'react-router';
import type { Bewerbung } from '../../api';
import { firmaOderTitel, jetztDran, terminKurz } from './logik';

interface Props {
  liste: readonly Bewerbung[];
  jetzt: Date;
}

function Eintrag({ b, text }: { b: Bewerbung; text: string }) {
  return (
    <li>
      <Link to={`/stellen/${b.id}`} aria-label={`${firmaOderTitel(b)}, ${text}. Zur Stelle`}>
        <strong>{firmaOderTitel(b)}</strong>, {text}
      </Link>
    </li>
  );
}

/** «Jetzt dran»: Nachfassen, bereite Dossiers, anstehende Gespräche. Ohne Einträge erscheint nichts. */
export function JetztDran({ liste, jetzt }: Props) {
  const dran = jetztDran(liste, jetzt);
  if (!dran.nachfassen.length && !dran.dossiers.length && !dran.gespraeche.length) return null;

  return (
    <section className="bw-dran" aria-labelledby="bw-dran-titel">
      <h2 id="bw-dran-titel" className="nur-screenreader">
        Jetzt dran
      </h2>
      {dran.nachfassen.length > 0 && (
        <div className="bw-dran-karte bw-dran-akzent">
          <h3>Nachfassen</h3>
          <ul>
            {dran.nachfassen.map(({ b, tage }) => (
              <Eintrag key={b.id} b={b} text={`seit ${tage} Tagen still`} />
            ))}
          </ul>
        </div>
      )}
      {dran.gespraeche.length > 0 && (
        <div className="bw-dran-karte bw-dran-gruen">
          <h3>Gespräch vorbereiten</h3>
          <ul>
            {dran.gespraeche.map((b) => (
              <Eintrag key={b.id} b={b} text={b.gespraech_am ? terminKurz(b.gespraech_am) : 'Termin folgt'} />
            ))}
          </ul>
        </div>
      )}
      {dran.dossiers.length > 0 && (
        <div className="bw-dran-karte bw-dran-akzent">
          <h3>Dossier abschicken</h3>
          <ul>
            {dran.dossiers.map((b) => (
              <Eintrag key={b.id} b={b} text="liegt bereit" />
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
