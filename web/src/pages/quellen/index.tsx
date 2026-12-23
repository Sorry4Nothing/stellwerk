import { useEffect, useRef } from 'react';
import { laufStarten, quelleAendern, quelleFortsetzen, quellenListe, useApi, type Quelle } from '../../api';
import { Button, FehlerZustand, LeerZustand, Skeleton, fehlerMeldung, useSeitentitel, useToast } from '../../ui';
import { BewertungBlock } from './BewertungBlock';
import { FirmenBlock } from './FirmenBlock';
import { QuelleZeile } from './QuelleZeile';
import './quellen.css';

const echteUhr = () => new Date();

const fehlerText = (e: unknown) => fehlerMeldung(e);

/** `uhr` ist nur für Tests. */
export default function QuellenSeite({ uhr = echteUhr }: { uhr?: () => Date }) {
  useSeitentitel('Quellen');
  const toast = useToast();
  const stand = useApi((signal) => quellenListe({ signal }), [], { intervallMs: 30_000 });
  const jetzt = uhr();
  const nachlader = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(nachlader.current), []);

  const liste = stand.daten ?? [];
  const alleAus = liste.length > 0 && liste.every((q) => !q.aktiv);

  /** Ein Lauf braucht etwas Zeit: einmal kurz danach nachladen, damit Anzahl und Zustand stimmen. */
  function suchen(quelleId?: number) {
    return laufStarten(quelleId).then(() => {
      toast.zeige({ text: 'Die Suche läuft. Neue Stellen erscheinen unter «Stellen».' });
      clearTimeout(nachlader.current);
      nachlader.current = setTimeout(stand.neuLaden, 5000);
    });
  }

  /** Meldet einen Fehler als Toast, statt die Seite zu ersetzen. */
  const melden = (was: string) => (e: unknown) => toast.zeige({ text: `${was} ${fehlerText(e)}` });

  async function aktiv(q: Quelle, an: boolean) {
    try {
      await quelleAendern(q.id, an);
      stand.neuLaden();
    } catch (e) {
      melden(`«${q.name}» konnte nicht ${an ? 'eingeschaltet' : 'ausgeschaltet'} werden.`)(e);
    }
  }

  async function fortsetzen(q: Quelle) {
    try {
      await quelleFortsetzen(q.id);
      stand.neuLaden();
      toast.zeige({ text: `«${q.name}» ist fortgesetzt. Der nächste Lauf liest die Seite wieder.` });
    } catch (e) {
      melden(`«${q.name}» konnte nicht fortgesetzt werden.`)(e);
    }
  }

  return (
    <>
      <div className="seitenkopf">
        <h1>Quellen</h1>
        {stand.zustand === 'fertig' && liste.length > 0 && (
          <Button disabled={alleAus} onClick={() => suchen().catch(melden('Die Suche konnte nicht starten.'))}>
            Jetzt suchen
          </Button>
        )}
      </div>

      <FirmenBlock jetzt={jetzt} />
      <BewertungBlock jetzt={jetzt} />

      {stand.zustand === 'laden' && <Skeleton art="zeile" anzahl={6} />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Quellen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />
      )}
      {stand.zustand === 'fertig' && (
        <>
          {alleAus && (
            <div className="qu-banner karte" role="status">
              <h2>Alle Quellen sind ausgeschaltet</h2>
              <p>Es wird nichts gesucht, bis du eine Quelle einschaltest.</p>
            </div>
          )}
          {liste.length === 0 ? (
            <LeerZustand
              titel="Noch keine Quelle"
              text="Quellen kommen aus der Firmenliste auf dem Server (daten/firmen.yaml). Du musst hier nichts eintragen."
            />
          ) : (
            <ul className="qu-liste" aria-label="Quellen">
              {liste.map((q) => (
                <QuelleZeile
                  key={q.id}
                  q={q}
                  jetzt={jetzt}
                  onAktiv={aktiv}
                  onFortsetzen={fortsetzen}
                  onSuchen={(x) => suchen(x.id).catch(melden('Die Suche konnte nicht starten.'))}
                />
              ))}
            </ul>
          )}
        </>
      )}
    </>
  );
}
