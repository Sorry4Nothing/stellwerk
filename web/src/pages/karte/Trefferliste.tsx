import { useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react';
import type { KarteTreffer } from '../../api';
import { DAUER, useErscheinen, type Eintrag as Zeile } from '../../bewegung';
import { Button, ButtonLink, Segment, Vorbehalt, zahl } from '../../ui';
import { herkunftText } from '../stellen/herkunft';
import { bewertungText, matchWort, type Sortierung } from './logik';

const SORTIERUNGEN = [
  { wert: 'match', label: 'Match' },
  { wert: 'naehe', label: 'Nähe' },
  { wert: 'neu', label: 'Neu' },
] as const;

/** So viele Zeilen stehen auf einmal da; tausend und mehr machen die Seite träge. */
const SCHRITT = 100;

interface Props {
  treffer: readonly KarteTreffer[];
  /** Stellen, deren Ort noch nicht auf der Karte steht. */
  ohneOrt: readonly KarteTreffer[];
  sortierung: Sortierung;
  onSortierung: (s: Sortierung) => void;
  gewaehlt: number | null;
  /** Klick auf eine Zeile, `maus`: mit der Maus statt der Tastatur. */
  onWaehlen: (id: number, maus: boolean) => void;
  onPasstNicht: (t: KarteTreffer) => void;
  /** Stellen, die der Strahl der Suche gerade gezeigt hat: ihre Zeile gleitet von links herein. */
  ueberstrichen?: ReadonlySet<number>;
  /** Umschliesst die Listen, siehe `useListenScroll`. */
  rahmen?: RefObject<HTMLDivElement | null>;
}

/** Die Stellen als aufklappbare Liste. Sie ist zugleich die Textalternative zur Karte. */
export function Trefferliste({ treffer, ohneOrt, sortierung, onSortierung, rahmen, ...rest }: Props) {
  return (
    <>
      <div className="karte-sortierung">
        <Segment legende="Sortieren nach" wert={sortierung} optionen={SORTIERUNGEN} onChange={onSortierung} />
      </div>
      <div className="liste-rahmen" ref={rahmen}>
        {/* Neue Sortierung: wieder die ersten 100, ohne dass alle Zeilen ein- und ausblenden. */}
        <Zeilen key={sortierung} treffer={treffer} {...rest} />
        {ohneOrt.length > 0 && (
          <section aria-labelledby="ohne-ort">
            <h2 id="ohne-ort" className="liste-gruppe">
              Ort nicht auf der Karte ({zahl(ohneOrt.length)})
            </h2>
            <Zeilen treffer={ohneOrt} {...rest} />
          </section>
        )}
      </div>
    </>
  );
}

function Zeilen({ treffer, gewaehlt, ...rest }: Omit<Props, 'ohneOrt' | 'sortierung' | 'onSortierung' | 'rahmen'>) {
  const [grenze, setGrenze] = useState(SCHRITT);
  const liste = useRef<HTMLUListElement>(null);
  const fokusAb = useRef<number | null>(null);
  // Eine auf der Karte gewählte Stelle steht immer in der Liste, notfalls als letzte Zeile: nur dort stehen ihre Angaben.
  const gezeigt = useMemo(() => {
    const oben = treffer.slice(0, grenze);
    const gewaehlte = gewaehlt === null ? undefined : treffer.slice(grenze).find((t) => t.id === gewaehlt);
    return gewaehlte ? [...oben, gewaehlte] : oben;
  }, [treffer, grenze, gewaehlt]);
  // Zeilen, die dazukommen, gleiten herein; Zeilen, die verschwinden (Umkreis, «Passt nicht»), blenden aus.
  const zeilen = useErscheinen(gezeigt, DAUER.erscheinen);

  // Nach «Mehr laden» geht der Fokus auf die erste neue Zeile, der Knopf rückt nach unten oder verschwindet.
  useLayoutEffect(() => {
    if (fokusAb.current === null) return;
    liste.current?.children[fokusAb.current]?.querySelector('button')?.focus();
    fokusAb.current = null;
  }, [grenze]);

  if (zeilen.length === 0) return null;
  return (
    <>
      <ul className="liste" ref={liste}>
        {zeilen.map((z) => (
          <Eintrag key={z.t.id} z={z} offen={z.t.id === gewaehlt} {...rest} />
        ))}
      </ul>
      {treffer.length > grenze && (
        <div className="liste-mehr">
          <span>
            {zahl(grenze)} von {zahl(treffer.length)} gezeigt
          </span>
          <Button
            onClick={() => {
              fokusAb.current = grenze;
              setGrenze(grenze + SCHRITT);
            }}
          >
            Mehr laden
          </Button>
        </div>
      )}
    </>
  );
}

function Eintrag({ z, offen, onWaehlen, onPasstNicht, ueberstrichen }: { z: Zeile<KarteTreffer>; offen: boolean } & Pick<Props, 'onWaehlen' | 'onPasstNicht' | 'ueberstrichen'>) {
  const t = z.t;
  const herkunft = [t.ist_vermittler && 'Personalvermittler', herkunftText(t.quellen)].filter(Boolean).join(', ');
  const detailId = `liste-detail-${t.id}`;
  const klasse = [
    'liste-eintrag',
    offen && 'liste-eintrag-offen',
    z.neu && (ueberstrichen?.has(t.id) ? 'liste-eintrag-neu' : 'liste-eintrag-ein'),
    z.geht && 'liste-eintrag-geht',
  ]
    .filter(Boolean)
    .join(' ');
  return (
    <li id={`liste-${t.id}`} className={klasse} aria-hidden={z.geht ? true : undefined} inert={z.geht ? true : undefined}>
      <button type="button" className="liste-kopf" aria-expanded={offen} aria-controls={offen ? detailId : undefined} onClick={(e) => onWaehlen(t.id, e.detail > 0)}>
        <span className={t.match === null ? 'liste-zahl liste-zahl-leer' : 'liste-zahl'} aria-hidden="true">
          {t.match ?? 'neu'}
        </span>
        <span className="liste-text">
          <span className="liste-titel">{t.titel}</span>
          {t.firma && <span className="liste-firma">{t.firma}</span>}
          <span className="liste-ort">
            {[t.ort, t.distanz_km === null ? '' : `${Math.round(t.distanz_km)} km`].filter(Boolean).join(', ') || 'Ort unbekannt'}
          </span>
          {herkunft && <span className="liste-ort">{herkunft}</span>}
          {t.vorfilter === 'vorbehalt' && <Vorbehalt grund={t.vorfilter_grund} />}
          <span className="nur-screenreader">{matchWort(t.match)}.</span>
        </span>
      </button>
      {offen && (
        <div id={detailId} className="liste-detail">
          <div className="liste-detail-innen">
            {t.match === null ? (
              <p>{bewertungText(t)}</p>
            ) : (
              <dl>
                {t.passt && (
                  <>
                    <dt className="liste-passt">Passt</dt>
                    <dd>{t.passt}</dd>
                  </>
                )}
                {t.fehlt && (
                  <>
                    <dt>Fehlt</dt>
                    <dd>{t.fehlt}</dd>
                  </>
                )}
              </dl>
            )}
            <div className="liste-aktionen">
              <ButtonLink variante="primaer" to={`/stellen/${t.id}`}>
                Ganz öffnen
              </ButtonLink>
              <Button onClick={() => onPasstNicht(t)}>Passt nicht</Button>
            </div>
          </div>
        </div>
      )}
    </li>
  );
}
