import { firmenFortschritt, useApi, type FirmenFortschritt } from '../../api';
import { Skeleton } from '../../ui';
import { zeitText } from './logik';

const zahl = (n: number) => n.toLocaleString('de-CH');

type SQuelle = FirmenFortschritt['quellen'][number];

/** Eine Quelle mit Schlüssel: nicht eingerichtet, oder der letzte Lauf, bei der Websuche der Verbrauch im Monat. */
function schluesselText(q: SQuelle, jetzt: Date): string {
  if (!q.eingerichtet) return 'nicht eingerichtet';
  const lauf = q.letzter_lauf ? `letzter Lauf ${zeitText(q.letzter_lauf, jetzt)}, ${q.letzte_anzahl} Stellen` : 'noch nie gelaufen';
  return q.verbraucht != null && q.grenze != null ? `${lauf}. Diesen Monat ${zahl(q.verbraucht)} von ${zahl(q.grenze)} Anfragen gebraucht` : lauf;
}

/**
 * «Firmen im Umkreis»: wie viele Firmen Stellwerk schon geprüft hat, wie viele davon Stellen haben und wie
 * viele Stellen passen. Lädt von selbst nach, solange der Tab offen ist. Der Balken gleitet (transform);
 * Zahlen wechseln ohne Zählen, damit stilles Nachladen nichts bewegt.
 */
export function FirmenBlock({ jetzt }: { jetzt: Date }) {
  const stand = useApi((signal) => firmenFortschritt({ signal }), [], { intervallMs: 15_000 });
  if (stand.zustand === 'laden') return <Skeleton art="zeile" anzahl={2} />;
  if (stand.zustand === 'fehler') return <p className="qu-leise" role="status">Der Fortschritt der Firmensuche ist gerade nicht lesbar.</p>;
  const { firmen: f, quellen = [] } = stand.daten;
  if (!f) return <p className="qu-leise" role="status">Der Fortschritt der Firmensuche ist gerade nicht lesbar.</p>;
  const anteil = f.gesamt > 0 ? f.geprueft / f.gesamt : 0;

  return (
    <section className="qu-fortschritt karte" aria-labelledby="qu-fortschritt-titel">
      <h2 id="qu-fortschritt-titel">Firmen im Umkreis</h2>
      {f.gesamt === 0 ? (
        <p className="qu-leise">
          Noch keine Firmen geladen. Sobald in den Einstellungen deine Adresse und der Umkreis stehen, sucht Stellwerk die Firmen
          dort und prüft ihre Karriereseiten.
        </p>
      ) : (
        <>
          <p className="qu-fortschritt-satz">
            <strong>{zahl(f.geprueft)}</strong> von {zahl(f.gesamt)} Firmen geprüft{f.offen > 0 ? `, ${zahl(f.offen)} warten noch` : ''}.
          </p>
          <div
            className="qu-balken"
            role="progressbar"
            aria-label="Firmen geprüft"
            aria-valuemin={0}
            aria-valuemax={f.gesamt}
            aria-valuenow={f.geprueft}
            aria-valuetext={`${zahl(f.geprueft)} von ${zahl(f.gesamt)}`}
          >
            <div className="qu-balken-fuell" ref={(el) => el?.style.setProperty('transform', `scaleX(${anteil})`)} />
          </div>
          <dl className="qu-zahlen">
            <div>
              <dt>Mit Stellen</dt>
              <dd>{zahl(f.mit_stellen)}</dd>
            </div>
            <div>
              <dt>Stellen von Firmen</dt>
              <dd>{zahl(f.stellen)}</dd>
            </div>
            <div>
              <dt>Davon passend</dt>
              <dd>{zahl(f.passend)}</dd>
            </div>
          </dl>
          {f.nicht_gelesen > 0 && (
            <p className="qu-leise">
              {zahl(f.nicht_gelesen)} Firmen nicht gelesen: ihre Seite verbietet es oder sperrt. Stellwerk umgeht das nie.
            </p>
          )}
        </>
      )}
      <ul className="qu-schluessel" aria-label="Quellen mit Schlüssel">
        {quellen.map((q) => (
          <li key={q.art}>
            <span className="qu-schluessel-name">{q.name}</span>
            <span className={q.eingerichtet ? 'qu-leise' : 'qu-leise qu-aus'}>{schluesselText(q, jetzt)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
