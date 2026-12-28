import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { istReduziert } from '../../bewegung';
import { anschreibenLesen, dossierErzeugen, useApi, versandLesen, type JobDetail } from '../../api';
import { Button, ButtonLink, VersandAnzeige, datumCH, fehlerMeldung, zeitCH } from '../../ui';
import { AussenLink } from './Bausteine';
import { BeilagenBlock } from './Beilagen';
import type { Dokument } from './DossierLesen';
import { DossierSchrift } from './DossierSchrift';
import { sichereAdresse } from './filter';
import { zurFreigabeText } from '../freigabe/logik';

interface Props {
  job: JobDetail;
  onLesen: (d: Dokument) => void;
  onBeworben: () => void;
  /** Nach jeder Änderung am Dossier die Stelle neu lesen. */
  onGeaendert: () => Promise<void>;
}

const BEWORBEN = ['beworben', 'antwort', 'gespraech', 'zusage', 'absage'] as const;

function plusTage(iso: string, tage: number): Date {
  const d = new Date(iso);
  d.setDate(d.getDate() + tage);
  return d;
}

const fehlerText = fehlerMeldung;

/** Beilagen und Dossier ändern den Stand auf dem Server, darum still nachsehen. */
const VERSAND_MS = 10_000;

/** Stand des Versands. 404: für diese Stelle gibt es keinen. */
function VersandBlock({ jobId, status, version, offen }: { jobId: number; status: string; version: number; offen: boolean }) {
  const stand = useApi((signal) => versandLesen(jobId, { signal }), [jobId, status, version], { intervallMs: VERSAND_MS });
  if (stand.zustand === 'laden' || (stand.zustand === 'fehler' && stand.fehler.status === 404)) return null;
  // Schon beworben oder abgelaufen: ein Entwurf lädt nicht zu einem zweiten Versand ein.
  if (!offen && stand.daten?.stand === 'entwurf') return null;
  return (
    <section className="stellen-beilagen" aria-labelledby="stellen-versand-titel">
      <h3 id="stellen-versand-titel">Versand</h3>
      {stand.zustand === 'fehler' ? (
        <p className="stellen-gedaempft">Stand des Versands nicht geladen. {fehlerMeldung(stand.fehler)}</p>
      ) : (
        <>
          <VersandAnzeige versand={stand.daten} />
          {stand.daten.grund && <p>{stand.daten.grund}</p>}
          {stand.daten.modus === 'test' && <p className="stellen-gedaempft">Testbetrieb: {stand.daten.formular ? 'Das Formular der Firma wird ausgefüllt, aber nicht abgesendet.' : 'Mails gehen nur an deine eigene Adresse, nicht an die Firma.'}</p>}
          {!offen && (
            <p>
              <Link to={`/bewerbungen/${jobId}/versand`}>Versand ansehen</Link>
            </p>
          )}
        </>
      )}
    </section>
  );
}

export function DossierKarte({ job, onLesen, onBeworben, onGeaendert }: Props) {
  const neuestes = job.dossiers[0];
  const [laeuft, setLaeuft] = useState(false);
  const [fehler, setFehler] = useState('');
  // Meldung für Screenreader und die kleine Schreib-Bewegung: beides nur nach einer Erzeugung, die diese Person
  // hier gestartet hat und die gelungen ist. Nicht beim Laden der Stelle, nicht bei Fehlern, nicht wenn
  // das Dossier anderswo fertig wurde.
  const [meldung, setMeldung] = useState('');
  const [schreibt, setSchreibt] = useState(false);
  const schreibFertig = useCallback(() => setSchreibt(false), []);
  const knopf = useRef<HTMLButtonElement>(null);
  const fokusZurueck = useRef(false);

  const beworben = (BEWORBEN as readonly string[]).includes(job.status);
  const bewerbbar = job.status === 'gefunden' || job.status === 'dossier_bereit';
  // Ein abgelaufenes Inserat lässt sich nicht mehr bewerben: keine Hauptaktion, und ohne Dossier gar keine Karte.
  const offen = bewerbbar && !job.abgelaufen;
  const seite = job.fundorte?.map((f) => sichereAdresse(f.url)).find((u): u is string => u !== null);

  const ohneWord = neuestes?.word === false;
  // Ist der Stand nicht lesbar, führt der Knopf trotzdem hin: die Seite dahinter erklärt den Fehler.
  const anschreiben = useApi((signal) => anschreibenLesen(job.id, { signal }), [job.id, job.status, neuestes?.version]);
  const zustand = anschreiben.daten?.zustand ?? '';
  /** Zuerst das Anschreiben, ausser es ist freigegeben oder das Dossier kam auf anderem Weg. */
  const zuerstAnschreiben = zustand === 'freigegeben' ? false : zustand === '' || zustand === 'verworfen' ? !neuestes : true;

  async function erzeugen() {
    if (!neuestes) return;
    fokusZurueck.current = document.activeElement === knopf.current;
    setLaeuft(true);
    setFehler('');
    setMeldung('');
    setSchreibt(false);
    try {
      await dossierErzeugen(job.id, neuestes.version);
      await onGeaendert();
      setMeldung('Dossier bereit. Word und PDF sind erzeugt.');
      setSchreibt(!istReduziert());
    } catch (e) {
      setFehler(fehlerText(e, 'Der Server hat nicht geantwortet.'));
    } finally {
      setLaeuft(false);
    }
  }

  // Der Knopf war gesperrt, solange es lief: der Fokus kommt zurück, damit Tastatur und Screenreader nicht ins Leere fallen.
  useEffect(() => {
    if (!laeuft && fokusZurueck.current) {
      fokusZurueck.current = false;
      knopf.current?.focus();
    }
  }, [laeuft]);

  if (job.abgelaufen && bewerbbar && !neuestes) return null;

  let titel: string;
  let text: string | undefined;
  if (laeuft) {
    titel = 'Dossier wird erzeugt';
    text = 'Word und PDF entstehen gerade. Das dauert ein paar Sekunden.';
  } else if (fehler) {
    titel = 'Word und PDF konnten nicht erstellt werden';
    text = `${fehler} Der Text ist gespeichert, nur die Umwandlung ist gescheitert.`;
  } else if (job.status === 'gespraech') {
    const d = job.gespraech_am ? new Date(job.gespraech_am) : null;
    titel = d ? `Gespräch am ${new Intl.DateTimeFormat('de-CH', { day: 'numeric', month: 'long' }).format(d)}` : 'Gespräch';
    text = d
      ? `${new Intl.DateTimeFormat('de-CH', { weekday: 'long' }).format(d)}, ${zeitCH(d)} Uhr${job.gespraech_ort ? `, ${job.gespraech_ort}` : ''}.`
      : 'Der Termin folgt, sobald er bekannt ist.';
  } else if (beworben && job.beworben_am) {
    titel = `Beworben am ${datumCH(job.beworben_am)}`;
    text =
      job.status === 'beworben'
        ? `Ich erinnere dich am ${datumCH(plusTage(job.beworben_am, 10))}, falls bis dann keine Antwort kommt.`
        : undefined;
  } else if (neuestes) {
    titel = 'Dossier bereit';
    text = `Version ${neuestes.version}, gespeichert am ${datumCH(neuestes.erstellt)}.`;
  } else {
    titel = 'Noch kein Dossier';
    text = 'Stellwerk schreibt es aus dem Inserat und deinen Angaben. Claude kann es auch über den MCP-Server ablegen.';
  }

  return (
    <section className="karte stellen-dossier" aria-labelledby="stellen-dossier-titel">
      <h2 id="stellen-dossier-titel" className={fehler ? 'stellen-dossier-fehler' : undefined}>
        {laeuft && <span className="stellen-dreher" aria-hidden="true" />}
        {titel}
      </h2>
      <p className="nur-screenreader" role="status">
        {meldung}
      </p>
      {schreibt && <DossierSchrift onFertig={schreibFertig} />}
      {text && (
        <p className="stellen-gedaempft" role={laeuft || fehler ? 'status' : undefined}>
          {text}
        </p>
      )}

      {neuestes && !laeuft && (
        <div className="stellen-dokumente">
          <button type="button" className="stellen-dokument" onClick={() => onLesen('anschreiben')}>
            <span>Anschreiben</span>
            <small>{ohneWord ? 'Lesen und PDF laden' : 'Lesen, Word und PDF laden'}</small>
          </button>
          <button type="button" className="stellen-dokument" onClick={() => onLesen('lebenslauf')}>
            <span>Lebenslauf</span>
            <small>{ohneWord ? 'Lesen und PDF laden' : 'Lesen, Word und PDF laden'}</small>
          </button>
        </div>
      )}
      {neuestes && !laeuft && <BeilagenBlock jobId={job.id} version={neuestes.version} />}

      {neuestes && !laeuft && <VersandBlock jobId={job.id} status={job.status} version={neuestes.version} offen={offen} />}

      <div className="stellen-aktionen">
        {offen && anschreiben.zustand !== 'laden' && (
          <ButtonLink to={`/freigabe/${job.id}`} variante={zuerstAnschreiben ? 'primaer' : 'sekundaer'}>
            {zurFreigabeText(zustand)}
          </ButtonLink>
        )}
        {neuestes && offen && (
          <ButtonLink to={`/bewerbungen/${job.id}/versand`} variante={zuerstAnschreiben ? 'sekundaer' : 'primaer'}>
            Versand prüfen
          </ButtonLink>
        )}
        {offen && (
          <Button onClick={onBeworben}>Als beworben markieren</Button>
        )}
        {beworben && <ButtonLink to="/bewerbungen">Im Tracker ansehen</ButtonLink>}
        {seite && !(job.abgelaufen && bewerbbar) && <AussenLink href={seite} className="btn">Bewerbungsseite öffnen</AussenLink>}
        {neuestes && !ohneWord && (
          <Button ref={knopf} onClick={() => void erzeugen()} disabled={laeuft}>
            {fehler ? 'Nochmals erstellen' : 'Word und PDF neu erzeugen'}
          </Button>
        )}
      </div>
    </section>
  );
}
