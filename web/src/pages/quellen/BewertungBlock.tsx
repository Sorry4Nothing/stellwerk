import { bewertungStand, useApi } from '../../api';
import { Skeleton } from '../../ui';
import { zeitText } from './logik';

const zahl = (n: unknown) => (typeof n === 'number' && Number.isFinite(n) ? n : 0).toLocaleString('de-CH');
const gross = (s: string) => s.charAt(0).toLocaleUpperCase('de-CH') + s.slice(1);
const NICHT_LESBAR = 'Der Stand der Bewertung ist gerade nicht lesbar.';

/**
 * «Bewertung»: ob das lokale Modell eingerichtet ist, ob es läuft, wie viele Stellen warten und wie der letzte
 * Lauf war. Zeigt nie die Adresse des Modell-Servers (die API liefert sie nicht). Lädt wie «Firmen im Umkreis»
 * von selbst nach, solange der Tab offen ist.
 */
export function BewertungBlock({ jetzt }: { jetzt: Date }) {
  const stand = useApi((signal) => bewertungStand({ signal }), [], { intervallMs: 15_000 });
  if (stand.zustand === 'laden') return <Skeleton art="zeile" anzahl={2} />;
  if (stand.zustand === 'fehler' || typeof stand.daten?.eingerichtet !== 'boolean') {
    return <p className="qu-leise" role="status">{NICHT_LESBAR}</p>;
  }
  const b = stand.daten;
  const lauf = b.letzter_lauf;
  const fehler = lauf?.fehler?.trim();

  return (
    <section className="qu-fortschritt karte" aria-labelledby="qu-bewertung-titel">
      <h2 id="qu-bewertung-titel">Bewertung</h2>
      {!b.eingerichtet ? (
        <p className="qu-leise">
          Die Bewertung mit dem lokalen Modell ist aus. Zum Einschalten fehlen auf dem Server der Modell-Server und mindestens
          ein Modell.
        </p>
      ) : (
        <>
          <p className="qu-fortschritt-satz">{b.laeuft ? 'Die Bewertung läuft gerade.' : 'Die Bewertung ist eingerichtet.'}</p>
          <dl className="qu-zahlen">
            <div>
              <dt>Warten</dt>
              <dd>{zahl(b.offen)}</dd>
            </div>
            <div>
              <dt>Ohne Text</dt>
              <dd>{zahl(b.ohne_text)}</dd>
            </div>
            <div>
              <dt>Letzter Lauf</dt>
              <dd className="qu-zahlen-text">{lauf ? zeitText(lauf.start, jetzt) : '–'}</dd>
            </div>
          </dl>
          {b.ohne_text > 0 && <p className="qu-leise">Stellen ohne Inserat-Text werden nicht bewertet.</p>}
          {b.neu_bewerten > 0 && (
            <p className="qu-leise">
              {zahl(b.neu_bewerten)} {b.neu_bewerten === 1 ? 'Stelle wird' : 'Stellen werden'} neu bewertet, weil sich Profil,
              Fähigkeiten, Prompt, Text oder das Ergebnis der Pensum-Prüfung geändert haben.
            </p>
          )}
          {lauf ? (
            <p className="qu-leise">
              {lauf.modell ? `Mit «${lauf.modell}»` : 'Ohne geladenes Modell'}: {zahl(lauf.bewertet)} von {zahl(lauf.geprueft)}{' '}
              {lauf.geprueft === 1 ? 'Stelle' : 'Stellen'} bewertet.
              {fehler && <span className="qu-fehler-text"> Fehler: {gross(fehler)}.</span>}
            </p>
          ) : (
            <p className="qu-leise">Noch nie gelaufen.</p>
          )}
        </>
      )}
    </section>
  );
}
