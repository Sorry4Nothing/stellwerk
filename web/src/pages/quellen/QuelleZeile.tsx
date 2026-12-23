import { useState } from 'react';
import { quelleLaeufe, useApi, type Quelle } from '../../api';
import { Button, FehlerZustand, Skeleton, Toggle, datumZeitCH } from '../../ui';
import { fehlerText, nichtEingerichtet, taktText, zeilenText } from './logik';

function Laeufe({ id, art }: { id: number; art: Quelle['art'] }) {
  const stand = useApi((signal) => quelleLaeufe(id, 5, { signal }), [id]);
  if (stand.zustand === 'laden') return <Skeleton anzahl={2} />;
  if (stand.zustand === 'fehler') return <FehlerZustand titel="Läufe nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />;
  if (stand.daten.length === 0) return <p className="qu-leise">Diese Quelle ist noch nie gelaufen.</p>;
  return (
    <ul className="qu-laeufe">
      {stand.daten.map((l) => (
        <li key={l.id}>
          <time dateTime={l.start}>{datumZeitCH(l.start)}</time>
          <span>
            {l.ende ? `${l.gefunden} gefunden, ${l.neu} neu` : 'läuft noch'}
            {l.fehler && <span className="qu-fehler-text">. Fehler: {fehlerText(art, l.fehler)}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

interface Props {
  q: Quelle;
  jetzt: Date;
  onAktiv: (q: Quelle, aktiv: boolean) => Promise<void>;
  onFortsetzen: (q: Quelle) => Promise<void>;
  onSuchen: (q: Quelle) => Promise<void>;
}

/** Eine Quelle: Name, Zustand, Anzahl, Schalter, dazu Fortsetzen bei Sperre und die letzten Läufe. */
export function QuelleZeile({ q, jetzt, onAktiv, onFortsetzen, onSuchen }: Props) {
  const [laeuft, setLaeuft] = useState(false);
  const [laeufeOffen, setLaeufeOffen] = useState(false);
  const z = zeilenText(q, jetzt);
  const ohneZugang = nichtEingerichtet(q);
  const takt = q.aktiv && q.zustand === 'ok' ? taktText(q, jetzt) : null;

  async function tun(f: () => Promise<void>) {
    setLaeuft(true);
    try {
      await f();
    } finally {
      setLaeuft(false);
    }
  }

  return (
    <li className="qu-zeile" data-zustand={q.zustand}>
      <div className="qu-info">
        <h3 className="qu-name">{q.name}</h3>
        <p className={`qu-status${z.ton === 'warn' ? ' qu-status-warn' : ''}`}>{z.text}</p>
        {takt && <p className="qu-takt">{takt}</p>}
      </div>
      <div className="qu-aktionen">
        {q.zustand === 'angehalten' && (
          <Button variante="primaer" disabled={laeuft} onClick={() => void tun(() => onFortsetzen(q))} aria-label={`Fortsetzen: ${q.name}`}>
            Fortsetzen
          </Button>
        )}
        {q.zustand === 'fehler' && q.aktiv && !ohneZugang && (
          <Button disabled={laeuft} onClick={() => void tun(() => onSuchen(q))} aria-label={`Nochmals suchen: ${q.name}`}>
            Nochmals suchen
          </Button>
        )}
        <button type="button" className="qu-link" aria-expanded={laeufeOffen} onClick={() => setLaeufeOffen((o) => !o)} aria-label={`Letzte Läufe von ${q.name}`}>
          {laeufeOffen ? 'Läufe ausblenden' : 'Letzte Läufe'}
        </button>
      </div>
      <span className="qu-anzahl" aria-label={q.letzter_lauf ? `${q.letzte_anzahl} Stellen beim letzten Lauf` : 'Noch keine Stellen'}>
        <span className="qu-zahl" aria-hidden="true">
          {q.letzter_lauf ? q.letzte_anzahl : '–'}
        </span>
        <span className="qu-einheit" aria-hidden="true">
          {q.letzter_lauf ? (q.letzte_anzahl === 1 ? 'Stelle' : 'Stellen') : 'kein Lauf'}
        </span>
      </span>
      <Toggle label={q.name} checked={q.aktiv} disabled={laeuft} onChange={(aktiv) => void tun(() => onAktiv(q, aktiv))} />
      {laeufeOffen && (
        <div className="qu-laeufe-feld">
          <Laeufe id={q.id} art={q.art} />
        </div>
      )}
    </li>
  );
}
