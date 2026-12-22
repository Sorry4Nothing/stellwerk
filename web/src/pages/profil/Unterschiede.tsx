import { useId, useState } from 'react';
import type { Unterschied } from '../../api';
import { Button } from '../../ui';
import { ART_NAMEN } from './logik';

interface Props {
  unterschiede: Unterschied[];
  /** ids der gewählten Unterschiede; leer = nichts übernehmen */
  onEntscheiden: (ids: string[]) => Promise<void>;
}

/** «Neues aus deinem Lebenslauf»: alles vorgewählt, Abwählen einzeln, Übernehmen mit einem Klick. */
export function Unterschiede({ unterschiede, onEntscheiden }: Props) {
  const id = useId();
  const [abgewaehlt, setAbgewaehlt] = useState<ReadonlySet<string>>(new Set());
  const [arbeitet, setArbeitet] = useState(false);
  const gewaehlt = unterschiede.filter((u) => !abgewaehlt.has(u.id));

  async function entscheiden(ids: string[]) {
    setArbeitet(true);
    try {
      await onEntscheiden(ids);
    } finally {
      setArbeitet(false);
    }
  }

  function umschalten(uid: string) {
    const n = new Set(abgewaehlt);
    if (n.has(uid)) n.delete(uid);
    else n.add(uid);
    setAbgewaehlt(n);
  }

  return (
    <section className="karte pr-unterschiede" aria-labelledby={`${id}-titel`}>
      <h2 id={`${id}-titel`}>Neues aus deinem Lebenslauf</h2>
      <p className="pr-leise">Was davon soll ins Profil? Es wird nichts überschrieben und nichts gelöscht.</p>
      <ul>
        {unterschiede.map((u) => (
          <li key={u.id}>
            <label>
              <input type="checkbox" checked={!abgewaehlt.has(u.id)} onChange={() => umschalten(u.id)} />
              <span className="pr-u-text">{u.text}</span>
              <span className="pr-u-art">{ART_NAMEN[u.art]}</span>
            </label>
          </li>
        ))}
      </ul>
      <div className="pr-u-aktionen">
        <Button variante="primaer" disabled={arbeitet || gewaehlt.length === 0} onClick={() => void entscheiden(gewaehlt.map((u) => u.id))}>
          {gewaehlt.length === unterschiede.length && unterschiede.length > 1 ? `Alle ${gewaehlt.length} übernehmen` : `${gewaehlt.length} übernehmen`}
        </Button>
        <button type="button" className="pr-link pr-u-nichts" disabled={arbeitet} onClick={() => void entscheiden([])}>
          Nichts übernehmen
        </button>
      </div>
    </section>
  );
}
