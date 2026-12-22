import { useState } from 'react';
import { bewerbungen, jobAendern, useApi, type Bewerbung, type JobPatch, type Status } from '../../api';
import { ButtonLink, FehlerZustand, LeerZustand, Segment, Skeleton, fehlerMeldung, useSeitentitel, useToast } from '../../ui';
import './bewerbungen.css';
import { Detail } from './Detail';
import { JetztDran } from './JetztDran';
import { Tafel } from './Tafel';
import { Zeitachse } from './Zeitachse';
import { SPALTEN_NAMEN, firmaOderTitel, patchFuerStatus } from './logik';

type Ansicht = 'tafel' | 'zeitachse';
const ANSICHTEN = [
  { wert: 'tafel', label: 'Tafel' },
  { wert: 'zeitachse', label: 'Zeitachse' },
] as const;

/** Die Tafel lädt still nach, damit sie nach Änderungen auf anderem Weg (Mail, Stelle) nicht veraltet. */
const NACHLADEN_MS = 60_000;

const echteUhr = () => new Date();

const fehlerText = (e: unknown) => fehlerMeldung(e);

const spaltenName = (s: Status) => SPALTEN_NAMEN[s as keyof typeof SPALTEN_NAMEN] ?? s;

/** `uhr` ist nur für Tests: sie friert die Zeit ein. */
export default function BewerbungenSeite({ uhr = echteUhr }: { uhr?: () => Date }) {
  useSeitentitel('Bewerbungen');
  const toast = useToast();
  const stand = useApi((signal) => bewerbungen({ signal }), [], { intervallMs: NACHLADEN_MS });
  const [ansicht, setAnsicht] = useState<Ansicht>('tafel');
  const [offenId, setOffenId] = useState<number | null>(null);
  const [version, setVersion] = useState(0);
  const jetzt = uhr(); // bei jedem Zeichnen neu, damit «seit 12 Tagen» stimmt

  const liste = stand.daten ?? [];
  const offen = liste.find((b) => b.id === offenId);

  function neuLaden() {
    setVersion((v) => v + 1);
    stand.neuLaden();
  }

  /** Speichert und bietet «Rückgängig» an. Wirft ApiFehler. */
  async function speichern(b: Bewerbung, patch: JobPatch) {
    const alt = b.status;
    await jobAendern(b.id, patch);
    neuLaden();
    if (patch.status && patch.status !== alt) {
      toast.zeige({
        text: `${firmaOderTitel(b)} ist jetzt bei «${spaltenName(patch.status)}».`,
        aktion: {
          label: 'Rückgängig',
          onClick: () => {
            jobAendern(b.id, { status: alt, status_notiz: 'Rückgängig gemacht' })
              .then(neuLaden)
              .catch((e: unknown) => toast.zeige({ text: `Rückgängig hat nicht geklappt. ${fehlerText(e)}` }));
          },
        },
      });
    }
  }

  /** Ein Klick oder Ziehen: Status wechseln, Datum ist jetzt, danach «Rückgängig». */
  function verschieben(b: Bewerbung, ziel: Status) {
    if (ziel === b.status) return;
    speichern(b, patchFuerStatus(ziel, b, jetzt)).catch((e: unknown) =>
      toast.zeige({ text: `${firmaOderTitel(b)} konnte nicht verschoben werden. ${fehlerText(e)}` }),
    );
  }

  return (
    <>
      <div className="seitenkopf">
        <h1>Bewerbungen</h1>
        <div className="bw-ansicht">
          <Segment legende="Ansicht" wert={ansicht} optionen={ANSICHTEN} onChange={setAnsicht} />
        </div>
      </div>

      {stand.zustand === 'laden' && (
        <div className="bw-laden">
          <Skeleton art="karte" anzahl={6} />
        </div>
      )}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Bewerbungen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />
      )}
      {stand.zustand === 'fertig' && liste.length === 0 && (
        <LeerZustand
          titel="Noch keine Bewerbung unterwegs"
          text="Bestell zu einer passenden Stelle ein Dossier, dann erscheint sie hier."
          aktion={
            <ButtonLink to="/stellen" variante="primaer">
              Matches ansehen
            </ButtonLink>
          }
        />
      )}
      {stand.zustand === 'fertig' && liste.length > 0 && (
        <>
          <JetztDran liste={liste} jetzt={jetzt} />
          {ansicht === 'tafel' ? (
            <Tafel liste={liste} jetzt={jetzt} onOeffnen={(b) => setOffenId(b.id)} onVerschieben={verschieben} />
          ) : (
            <Zeitachse liste={liste} jetzt={jetzt} onOeffnen={(b) => setOffenId(b.id)} />
          )}
        </>
      )}

      {offen && (
        <Detail key={offen.id} b={offen} jetzt={jetzt} version={version} onSchliessen={() => setOffenId(null)} onVerschieben={verschieben} />
      )}
    </>
  );
}
