import { Link } from 'react-router';
import type { Bewerbung } from '../../api';
import { VersandAnzeige, versandText } from '../../ui';
import { firmaOderTitel, jetztDran, offenerVersand, terminKurz } from './logik';

interface Props {
  liste: readonly Bewerbung[];
  jetzt: Date;
}

function Eintrag({ b, text }: { b: Bewerbung; text: string }) {
  const versand = offenerVersand(b) !== null;
  return (
    <li>
      <Link to={versand ? `/bewerbungen/${b.id}/versand` : `/stellen/${b.id}`} aria-label={`${firmaOderTitel(b)}, ${text}. ${versand ? 'Zum Versand' : 'Zur Stelle'}`}>
        {firmaOderTitel(b)}, {text}
      </Link>
    </li>
  );
}

/** «Jetzt dran»: Versand, Nachfassen, bereite Dossiers, anstehende Gespräche. Ohne Einträge erscheint nichts. */
export function JetztDran({ liste, jetzt }: Props) {
  const dran = jetztDran(liste, jetzt);
  if (!dran.versand.length && !dran.nachfassen.length && !dran.dossiers.length && !dran.gespraeche.length) return null;

  return (
    <section className="bw-dran" aria-labelledby="bw-dran-titel">
      <h2 id="bw-dran-titel" className="nur-screenreader">
        Jetzt dran
      </h2>
      {dran.versand.length > 0 && (
        <div className="bw-dran-karte bw-dran-akzent bw-dran-breit">
          <h3>Versand</h3>
          <ul>
            {dran.versand.map(({ b, versand }) => (
              <li key={b.id}>
                <Link to={`/bewerbungen/${b.id}/versand`} aria-label={`${firmaOderTitel(b)}, ${versandText(versand)}. Zum Versand`} className="bw-dran-versand">
                  <span>{firmaOderTitel(b)}</span>
                  <VersandAnzeige versand={versand} />
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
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
              <Eintrag key={b.id} b={b} text={b.versand ? 'noch nicht geprüft' : 'liegt bereit'} />
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
