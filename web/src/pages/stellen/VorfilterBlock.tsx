import { useId, useState } from 'react';
import { vorfilterStand, useApi, type VorfilterArt } from '../../api';
import { Button, Skeleton } from '../../ui';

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

interface Props {
  /** Zeigt die Liste gerade die Aussortierten mit? */
  aussortierteZeigen: boolean;
  onAussortierteZeigen: (an: boolean) => void;
}

/**
 * «12 von 26 Stellen aussortiert», die Gründe nach Häufigkeit klappen auf. Gezählt sind die Stellen im Status
 * «Gefunden»; wer schon beworben hat, steht nicht mehr zur Wahl. Lädt mit der Liste nach.
 */
export function VorfilterBlock({ aussortierteZeigen, onAussortierteZeigen }: Props) {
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
  const gruende = Array.isArray(stand.daten.gruende) ? stand.daten.gruende.filter((g) => g.anzahl > 0) : [];
  const gesamt = ok + aus;
  if (gesamt === 0) return <p className="stellen-vorfilter stellen-gedaempft stellen-klein-text">Der Vorfilter hat noch keine Stelle geprüft.</p>;
  if (aus === 0) return <p className="stellen-vorfilter stellen-gedaempft stellen-klein-text">Der Vorfilter hat keine der {zahl(gesamt)} Stellen aussortiert.</p>;

  return (
    <section className="stellen-vorfilter" aria-label="Vorfilter">
      <div className="stellen-vorfilter-kopf">
        <p className="stellen-vorfilter-satz">
          <strong>{zahl(aus)}</strong> von {zahl(gesamt)} {gesamt === 1 ? 'Stelle' : 'Stellen'} aussortiert
        </p>
        <Button aria-expanded={offen} aria-controls={listeId} onClick={() => setOffen((o) => !o)}>
          {offen ? 'Gründe ausblenden' : 'Gründe zeigen'}
        </Button>
      </div>
      <div id={listeId} className="stellen-vorfilter-gruende" hidden={!offen}>
        <ul aria-label="Gründe des Vorfilters">
          {gruende.map((g) => (
            <li key={g.art}>
              <span>{grundText(g.art)}</span>
              <span className="stellen-vorfilter-zahl">{zahl(g.anzahl)}</span>
            </li>
          ))}
        </ul>
        <p className="stellen-gedaempft stellen-klein-text">
          Gezählt sind Stellen im Status «Gefunden». Aussortierte bleiben gespeichert und lassen sich jederzeit zeigen.
        </p>
        <Button onClick={() => onAussortierteZeigen(!aussortierteZeigen)}>
          {aussortierteZeigen ? 'Aussortierte ausblenden' : 'Aussortierte in der Liste zeigen'}
        </Button>
      </div>
    </section>
  );
}
