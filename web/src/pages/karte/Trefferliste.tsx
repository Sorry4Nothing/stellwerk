import type { KarteTreffer } from '../../api';
import { Button, ButtonLink, Segment } from '../../ui';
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
}

/** Die Stellen als aufklappbare Liste. Sie ist zugleich die Textalternative zur Karte. */
export function Trefferliste({ treffer, ohneOrt, sortierung, onSortierung, gewaehlt, onWaehlen, onPasstNicht }: Props) {
  return (
    <>
      <div className="karte-sortierung">
        <Segment legende="Sortieren nach" wert={sortierung} optionen={SORTIERUNGEN} onChange={onSortierung} />
      </div>
      {treffer.length > 0 && (
        <ul className="liste">
          {treffer.map((t) => (
            <Eintrag key={t.id} t={t} offen={t.id === gewaehlt} onWaehlen={onWaehlen} onPasstNicht={onPasstNicht} />
          ))}
        </ul>
      )}
      {ohneOrt.length > 0 && (
        <section aria-labelledby="ohne-ort">
          <h2 id="ohne-ort" className="liste-gruppe">
            Ort nicht auf der Karte ({ohneOrt.length})
          </h2>
          <ul className="liste">
            {ohneOrt.map((t) => (
              <Eintrag key={t.id} t={t} offen={t.id === gewaehlt} onWaehlen={onWaehlen} onPasstNicht={onPasstNicht} />
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

function Eintrag({ t, offen, onWaehlen, onPasstNicht }: { t: KarteTreffer; offen: boolean } & Pick<Props, 'onWaehlen' | 'onPasstNicht'>) {
  const detailId = `liste-detail-${t.id}`;
  return (
    <li id={`liste-${t.id}`} className={offen ? 'liste-eintrag liste-eintrag-offen' : 'liste-eintrag'}>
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
          <span className="nur-screenreader">{matchWort(t.match)}.</span>
        </span>
      </button>
      {offen && (
        <div id={detailId} className="liste-detail">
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
      )}
    </li>
  );
}
