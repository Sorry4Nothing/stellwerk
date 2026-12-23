import type { KarteTreffer } from '../../api';
import { DAUER, useErscheinen, type Eintrag as Zeile } from '../../bewegung';
import { Button, ButtonLink, Segment, Vorbehalt } from '../../ui';
import { matchWort, type Sortierung } from './logik';

const SORTIERUNGEN = [
  { wert: 'match', label: 'Match' },
  { wert: 'naehe', label: 'Nähe' },
  { wert: 'neu', label: 'Neu' },
] as const;

interface Props {
  treffer: readonly KarteTreffer[];
  /** Stellen, deren Ort noch nicht auf der Karte steht. */
  ohneOrt: readonly KarteTreffer[];
  sortierung: Sortierung;
  onSortierung: (s: Sortierung) => void;
  gewaehlt: number | null;
  onWaehlen: (id: number | null) => void;
  onPasstNicht: (t: KarteTreffer) => void;
  /** Stellen, die der Strahl der Suche gerade gezeigt hat: ihre Zeile gleitet von links herein. */
  ueberstrichen?: ReadonlySet<number>;
}

/** Die Stellen als aufklappbare Liste. Sie ist zugleich die Textalternative zur Karte. */
export function Trefferliste({ treffer, ohneOrt, sortierung, onSortierung, gewaehlt, onWaehlen, onPasstNicht, ueberstrichen }: Props) {
  // Zeilen, die dazukommen, gleiten herein; Zeilen, die verschwinden (Umkreis, «Passt nicht»), blenden aus.
  const zeilen = useErscheinen(treffer, DAUER.erscheinen);
  const ohneOrtZeilen = useErscheinen(ohneOrt, DAUER.erscheinen);
  return (
    <>
      <div className="karte-sortierung">
        <Segment legende="Sortieren nach" wert={sortierung} optionen={SORTIERUNGEN} onChange={onSortierung} />
      </div>
      {zeilen.length > 0 && (
        <ul className="liste">
          {zeilen.map((z) => (
            <Eintrag key={z.t.id} z={z} offen={z.t.id === gewaehlt} onWaehlen={onWaehlen} onPasstNicht={onPasstNicht} ueberstrichen={ueberstrichen} />
          ))}
        </ul>
      )}
      {ohneOrtZeilen.length > 0 && (
        <section aria-labelledby="ohne-ort">
          <h2 id="ohne-ort" className="liste-gruppe">
            Ort nicht auf der Karte ({ohneOrt.length})
          </h2>
          <ul className="liste">
            {ohneOrtZeilen.map((z) => (
              <Eintrag key={z.t.id} z={z} offen={z.t.id === gewaehlt} onWaehlen={onWaehlen} onPasstNicht={onPasstNicht} ueberstrichen={ueberstrichen} />
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

function Eintrag({ z, offen, onWaehlen, onPasstNicht, ueberstrichen }: { z: Zeile<KarteTreffer>; offen: boolean } & Pick<Props, 'onWaehlen' | 'onPasstNicht' | 'ueberstrichen'>) {
  const t = z.t;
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
      <button type="button" className="liste-kopf" aria-expanded={offen} aria-controls={offen ? detailId : undefined} onClick={() => onWaehlen(offen ? null : t.id)}>
        <span className={t.match === null ? 'liste-zahl liste-zahl-leer' : 'liste-zahl'} aria-hidden="true">
          {t.match ?? 'neu'}
        </span>
        <span className="liste-text">
          <span className="liste-titel">{t.titel}</span>
          {t.firma && <span className="liste-firma">{t.firma}</span>}
          <span className="liste-ort">
            {[t.ort, t.distanz_km === null ? '' : `${Math.round(t.distanz_km)} km`].filter(Boolean).join(', ') || 'Ort unbekannt'}
          </span>
          {t.vorfilter === 'vorbehalt' && <Vorbehalt grund={t.vorfilter_grund} />}
          <span className="nur-screenreader">{matchWort(t.match)}.</span>
        </span>
      </button>
      {offen && (
        <div id={detailId} className="liste-detail">
          <div className="liste-detail-innen">
            {t.match === null ? (
              <p>Claude hat diese Stelle noch nicht bewertet.</p>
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
