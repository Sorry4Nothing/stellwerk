import { useId, useState } from 'react';
import { vorfilterStand, useApi, type VorfilterArt, type VorfilterVorbehaltArt } from '../../api';
import { Button, Skeleton } from '../../ui';
import type { VorbehaltFilter } from './filter';

const zahl = (n: unknown) => (typeof n === 'number' && Number.isFinite(n) ? n : 0).toLocaleString('de-CH');

/** Namen der Gründe. Eine Art, die der Server später dazubringt, heisst «Anderer Grund». */
const GRUND_TEXT: Record<VorfilterArt, string> = {
  abgelaufen: 'Inserat abgelaufen',
  titel: 'Ausschlusswort im Titel',
  pensum: 'Pensum zu tief',
  ort: 'Ort ausserhalb der Region',
  stichwort: 'Kein Stichwort aus dem Suchprofil im Inserat',
  andere: 'Anderer Grund',
};
const grundText = (art: string) => (art in GRUND_TEXT ? GRUND_TEXT[art as VorfilterArt] : GRUND_TEXT.andere);

/** Namen der Vorbehalt-Gründe. Die Stelle bleibt in der Liste, der Grund steht bei ihr. */
const VORBEHALT_TEXT: Record<VorfilterVorbehaltArt, string> = {
  it_ohne_stichwort: 'IT, aber kein Stichwort',
  pensum: 'Pensum zu tief',
};
const vorbehaltText = (art: string) => (art in VORBEHALT_TEXT ? VORBEHALT_TEXT[art as VorfilterVorbehaltArt] : GRUND_TEXT.andere);

interface Props {
  /** Zeigt die Liste gerade die Aussortierten mit? */
  aussortierteZeigen: boolean;
  onAussortierteZeigen: (an: boolean) => void;
  /** Zeigt die Liste Stellen mit Vorbehalt normal, nur diese oder gar nicht? */
  vorbehalt: VorbehaltFilter;
  onVorbehalt: (v: VorbehaltFilter) => void;
}

/**
 * «12 von 31 Stellen aussortiert, 5 mit Vorbehalt», die Gründe nach Häufigkeit klappen auf. Gezählt sind die Stellen im Status
 * «Gefunden»; wer schon beworben hat, steht nicht mehr zur Wahl. Lädt mit der Liste nach.
 */
export function VorfilterBlock({ aussortierteZeigen, onAussortierteZeigen, vorbehalt: vorbehaltFilter, onVorbehalt }: Props) {
  const stand = useApi((signal) => vorfilterStand({ signal }), [], { intervallMs: 60_000 });
  const [offen, setOffen] = useState(false);
  const listeId = useId();

  if (stand.zustand === 'laden') return <Skeleton art="zeile" anzahl={1} />;
  if (stand.zustand === 'fehler' || typeof stand.daten?.aus !== 'number' || typeof stand.daten.ok !== 'number') {
    return (
      <div className="stellen-vorfilter" role="status">
        <p className="stellen-gedaempft stellen-klein-text">Die Zahlen des Vorfilters sind gerade nicht lesbar.</p>
        <Button onClick={stand.neuLaden}>Nochmals versuchen</Button>
      </div>
    );
  }
  const { ok, aus } = stand.daten;
  const vorbehalt = typeof stand.daten.vorbehalt === 'number' ? stand.daten.vorbehalt : 0;
  const gruende = Array.isArray(stand.daten.gruende) ? stand.daten.gruende.filter((g) => g.anzahl > 0) : [];
  const vorbehaltGruende = Array.isArray(stand.daten.vorbehalt_gruende) ? stand.daten.vorbehalt_gruende.filter((g) => g.anzahl > 0) : [];
  const gesamt = ok + vorbehalt + aus;
  if (gesamt === 0) return <p className="stellen-vorfilter stellen-gedaempft stellen-klein-text">Der Vorfilter hat noch keine Stelle geprüft.</p>;
  if (aus === 0 && vorbehalt === 0) return <p className="stellen-vorfilter stellen-gedaempft stellen-klein-text">Der Vorfilter hat keine der {zahl(gesamt)} Stellen aussortiert.</p>;

  return (
    <section className="stellen-vorfilter" aria-label="Vorfilter">
      <div className="stellen-vorfilter-kopf">
        <p className="stellen-vorfilter-satz">
          <strong>{zahl(aus)}</strong> von {zahl(gesamt)} {gesamt === 1 ? 'Stelle' : 'Stellen'} aussortiert
          {vorbehalt > 0 && (
            <>
              , <strong>{zahl(vorbehalt)}</strong> mit Vorbehalt
            </>
          )}
        </p>
        <Button aria-expanded={offen} aria-controls={listeId} onClick={() => setOffen((o) => !o)}>
          {offen ? 'Gründe ausblenden' : 'Gründe zeigen'}
        </Button>
      </div>
      <div id={listeId} className="stellen-vorfilter-gruende" hidden={!offen}>
        {aus > 0 && (
          <div className="stellen-vorfilter-gruppe">
            {vorbehalt > 0 && <h2 className="stellen-klein">Aussortierte Stellen</h2>}
            <ul aria-label="Gründe des Vorfilters">
              {gruende.map((g) => (
                <li key={g.art}>
                  <span>{grundText(g.art)}</span>
                  <span className="stellen-vorfilter-zahl">{zahl(g.anzahl)}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
        {vorbehalt > 0 && (
          <div className="stellen-vorfilter-gruppe">
            <h2 className="stellen-klein">Stellen mit Vorbehalt</h2>
            <ul aria-label="Gründe für Vorbehalte">
              {vorbehaltGruende.map((g) => (
                <li key={g.art}>
                  <span>{vorbehaltText(g.art)}</span>
                  <span className="stellen-vorfilter-zahl">{zahl(g.anzahl)}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
        <p className="stellen-gedaempft stellen-klein-text">
          Gezählt sind Stellen im Status «Gefunden». Aussortierte bleiben gespeichert und lassen sich jederzeit zeigen.
        </p>
        <div className="stellen-aktionen">
          {aus > 0 && (
            <Button onClick={() => onAussortierteZeigen(!aussortierteZeigen)}>
              {aussortierteZeigen ? 'Aussortierte ausblenden' : 'Aussortierte in der Liste zeigen'}
            </Button>
          )}
          {vorbehalt > 0 && (
            <Button onClick={() => onVorbehalt(vorbehaltFilter === 'nur' ? 'zeigen' : 'nur')}>
              {vorbehaltFilter === 'nur' ? 'Alle Stellen zeigen' : 'Nur Stellen mit Vorbehalt zeigen'}
            </Button>
          )}
        </div>
      </div>
    </section>
  );
}
