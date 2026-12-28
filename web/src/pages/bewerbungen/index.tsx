import { useMemo, useRef, useState } from 'react';
import { anschreibenListe, bewerbungen, jobAendern, useApi, versandUebersicht, type Bewerbung, type JobPatch, type Status } from '../../api';
import { Button, ButtonLink, FehlerZustand, LeerZustand, Segment, Skeleton, fehlerMeldung, useSeitentitel, useToast } from '../../ui';
import { VonHandDialog } from '../nachweis/Dialoge';
import { ModusHinweis } from '../versand/Modus';
import { Sammelfreigabe } from '../versand/Sammelfreigabe';
import './bewerbungen.css';
import { Detail } from './Detail';
import { JetztDran } from './JetztDran';
import { Monatsstand } from './Monatsstand';
import { Tafel } from './Tafel';
import { Zusage } from './Zusage';
import { Zeitachse } from './Zeitachse';
import { SPALTEN_NAMEN, firmaOderTitel, istBereit, patchFuerStatus } from './logik';

type Ansicht = 'tafel' | 'zeitachse';
const ANSICHTEN = [
  { wert: 'tafel', label: 'Tafel' },
  { wert: 'zeitachse', label: 'Zeitachse' },
] as const;

/** Die Tafel lädt still nach, damit sie nach Änderungen auf anderem Weg (Mail, Stelle) nicht veraltet. */
const NACHLADEN_MS = 60_000;
/** Solange eine Mail unterwegs ist. */
const UNTERWEGS_MS = 5000;

const echteUhr = () => new Date();

const fehlerText = (e: unknown) => fehlerMeldung(e);

const spaltenName = (s: Status) => SPALTEN_NAMEN[s as keyof typeof SPALTEN_NAMEN] ?? s;

/** `uhr` ist nur für Tests: sie friert die Zeit ein. */
export default function BewerbungenSeite({ uhr = echteUhr }: { uhr?: () => Date }) {
  useSeitentitel('Bewerbungen');
  const toast = useToast();
  const [takt, setTakt] = useState(NACHLADEN_MS);
  const stand = useApi((signal) => bewerbungen({ signal }), [], { intervallMs: takt });
  const versand = useApi((signal) => versandUebersicht({ signal }), [], { intervallMs: takt });
  const anschreiben = useApi((signal) => anschreibenListe({ signal }), [], { intervallMs: NACHLADEN_MS });
  const zurFreigabe = anschreiben.daten?.stellen?.filter((s) => s.zustand === 'entwurf').length ?? 0;
  const soll = stand.daten?.some((b) => b.versand?.stand === 'laeuft') ? UNTERWEGS_MS : NACHLADEN_MS;
  if (soll !== takt) setTakt(soll);
  const [sammelt, setSammelt] = useState(false);
  const [ansicht, setAnsicht] = useState<Ansicht>('tafel');
  const [offenId, setOffenId] = useState<number | null>(null);
  const [vonHand, setVonHand] = useState<Bewerbung | null>(null);
  const [version, setVersion] = useState(0);
  const jetzt = uhr(); // bei jedem Zeichnen neu, damit «seit 12 Tagen» stimmt
  // Verschobene Karten stehen sofort am Ziel (optimistisch). Fehlschlag: Eintrag weg, die Karte gleitet zurück.
  // Gilt, solange das Speichern läuft, und danach nur bis die Liste neu geladen ist (`basis` ist dann überholt).
  const [ziele, setZiele] = useState<ReadonlyMap<number, { ziel: Status; basis: unknown; gespeichert: boolean }>>(new Map());
  // Wessen Statuswechsel diese Person ausgelöst hat: nur dafür bewegt sich die Tafel, nie beim stillen Nachladen.
  const [ausgeloest] = useState(() => new Set<number>());
  const [zusage, setZusage] = useState<{ b: Bewerbung; vorher: Status; nr: number } | null>(null);
  const zusagen = useRef(0);

  const liste = useMemo(
    () =>
      (stand.daten ?? []).map((b) => {
        const z = ziele.get(b.id);
        return z && (!z.gespeichert || z.basis === stand.daten) ? { ...b, status: z.ziel } : b;
      }),
    [stand.daten, ziele],
  );
  const bereit = liste.filter(istBereit);
  const offen = liste.find((b) => b.id === offenId);

  function neuLaden() {
    setVersion((v) => v + 1);
    stand.neuLaden();
    versand.neuLaden();
  }

  function vonHandOeffnen(b: Bewerbung) {
    setOffenId(null); // sonst schlösse Escape Panel und Dialog zugleich
    setVonHand(b);
  }

  /** Speichert und bietet «Rückgängig» an. Wirft ApiFehler. */
  async function speichern(b: Bewerbung, patch: JobPatch) {
    const alt = b.status;
    await jobAendern(b.id, patch);
    setZiele((m) => {
      const z = m.get(b.id);
      return z ? new Map(m).set(b.id, { ...z, gespeichert: true }) : m;
    });
    neuLaden();
    // Erst jetzt, wo der Status gespeichert ist; nie beim Laden.
    if (patch.status === 'zusage' && alt !== 'zusage') setZusage({ b, vorher: alt, nr: ++zusagen.current });
    if (patch.status && patch.status !== alt) {
      toast.zeige({
        text: `${firmaOderTitel(b)} ist jetzt bei «${spaltenName(patch.status)}».`,
        aktion: {
          label: 'Rückgängig',
          onClick: () => {
            ausgeloest.add(b.id); // die Karte gleitet auch beim Rückgängig zurück
            jobAendern(b.id, { status: alt, status_notiz: 'Rückgängig gemacht' })
              .then(neuLaden)
              .catch((e: unknown) => {
                ausgeloest.delete(b.id);
                toast.zeige({ text: `Rückgängig hat nicht geklappt. ${fehlerText(e)}` });
              });
          },
        },
      });
    }
  }

  /** Ein Klick oder Ziehen: Status wechseln, Datum ist jetzt, danach «Rückgängig». */
  function verschieben(b: Bewerbung, ziel: Status) {
    if (ziel === b.status) return;
    ausgeloest.add(b.id);
    setZiele((m) => new Map(m).set(b.id, { ziel, basis: stand.daten, gespeichert: false }));
    speichern(b, patchFuerStatus(ziel, b, jetzt)).catch((e: unknown) => {
      ausgeloest.add(b.id); // auch das Zurückgleiten zeigt sich
      setZiele((m) => {
        const n = new Map(m);
        n.delete(b.id);
        return n;
      });
      toast.zeige({ text: `${firmaOderTitel(b)} konnte nicht verschoben werden. ${fehlerText(e)}` });
    });
  }

  return (
    <>
      <div className="seitenkopf">
        <div>
          <h1>Bewerbungen</h1>
          <Monatsstand stand={versand} />
        </div>
        <div className="bw-ansicht">
          <ButtonLink to="/freigabe">Zur Freigabe</ButtonLink>
          <Segment legende="Ansicht" wert={ansicht} optionen={ANSICHTEN} onChange={setAnsicht} />
        </div>
      </div>

      {zurFreigabe > 0 && (
        <div className="bw-sammeln">
          <p>{zurFreigabe === 1 ? '1 Anschreiben wartet auf deine Freigabe.' : `${zurFreigabe} Anschreiben warten auf deine Freigabe.`}</p>
          <ButtonLink to="/freigabe">{zurFreigabe === 1 ? 'Anschreiben prüfen' : 'Anschreiben der Reihe nach prüfen'}</ButtonLink>
        </div>
      )}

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
          {versand.zustand === 'fertig' && (versand.daten.modus === 'test' || bereit.length > 0) && (
            <ModusHinweis modus={versand.daten.modus} eingerichtet={versand.daten.eingerichtet} />
          )}
          <JetztDran liste={liste} jetzt={jetzt} />
          {bereit.length > 1 && versand.zustand === 'fertig' && versand.daten.modus !== 'aus' && versand.daten.eingerichtet && (
            <div className="bw-sammeln">
              <p>{bereit.length} Bewerbungen sind geprüft und bereit zur Freigabe.</p>
              <Button onClick={() => setSammelt(true)}>Zusammen freigeben</Button>
            </div>
          )}
          {ansicht === 'tafel' ? (
            <Tafel liste={liste} jetzt={jetzt} onOeffnen={(b) => setOffenId(b.id)} onVerschieben={verschieben} ausgeloest={ausgeloest} />
          ) : (
            <Zeitachse liste={liste} jetzt={jetzt} onOeffnen={(b) => setOffenId(b.id)} />
          )}
        </>
      )}

      {offen && (
        <Detail key={offen.id} b={offen} jetzt={jetzt} version={version} onSchliessen={() => setOffenId(null)} onVerschieben={verschieben} onVonHand={versand.zustand === 'fertig' && versand.daten.nachweis ? vonHandOeffnen : undefined} />
      )}

      {vonHand && <VonHandDialog jobId={vonHand.id} name={firmaOderTitel(vonHand)} onSchliessen={() => setVonHand(null)} onGespeichert={neuLaden} uhr={uhr} />}

      {sammelt && versand.zustand === 'fertig' && (
        <Sammelfreigabe liste={bereit} uebersicht={versand.daten} onSchliessen={() => setSammelt(false)} onFreigegeben={neuLaden} uhr={uhr} />
      )}

      {zusage && <Zusage key={`zusage-${zusage.nr}`} b={zusage.b} vorher={zusage.vorher} onZu={() => setZusage(null)} />}
    </>
  );
}
