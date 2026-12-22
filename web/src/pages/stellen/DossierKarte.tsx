import { useState } from 'react';
import { ApiFehler, dossierErzeugen, type JobDetail } from '../../api';
import { Button, ButtonLink, datumCH } from '../../ui';
import { AussenLink } from './Bausteine';
import type { Dokument } from './DossierLesen';
import { sichereAdresse } from './filter';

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

const fehlerText = (e: unknown, standard: string) =>
  e instanceof ApiFehler && !e.keineAntwort ? e.message : standard;

export function DossierKarte({ job, onLesen, onBeworben, onGeaendert }: Props) {
  const neuestes = job.dossiers[0];
  const [laeuft, setLaeuft] = useState(false);
  const [fehler, setFehler] = useState('');

  const beworben = (BEWORBEN as readonly string[]).includes(job.status);
  const bewerbbar = job.status === 'gefunden' || job.status === 'dossier_bereit';
  const seite = job.fundorte?.map((f) => sichereAdresse(f.url)).find((u): u is string => u !== null);

  async function erzeugen() {
    if (!neuestes) return;
    setLaeuft(true);
    setFehler('');
    try {
      await dossierErzeugen(job.id, neuestes.version);
      await onGeaendert();
    } catch (e) {
      setFehler(fehlerText(e, 'Der Server hat nicht geantwortet.'));
    } finally {
      setLaeuft(false);
    }
  }

  let titel: string;
  let text: string | undefined;
  if (laeuft) {
    titel = 'Dossier wird erzeugt';
    text = 'Word und PDF entstehen gerade. Das dauert ein paar Sekunden.';
  } else if (fehler) {
    titel = 'Word und PDF konnten nicht erstellt werden';
    text = `${fehler} Der Text ist gespeichert, nur die Umwandlung ist gescheitert.`;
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
    text = 'Claude legt Anschreiben und Lebenslauf für genau diese Stelle ab.';
  }

  return (
    <section className="karte stellen-dossier" aria-labelledby="stellen-dossier-titel">
      <h2 id="stellen-dossier-titel" className={fehler ? 'stellen-dossier-fehler' : undefined}>
        {laeuft && <span className="stellen-dreher" aria-hidden="true" />}
        {titel}
      </h2>
      {text && (
        <p className="stellen-gedaempft" role={laeuft || fehler ? 'status' : undefined}>
          {text}
        </p>
      )}

      {neuestes && !laeuft && (
        <div className="stellen-dokumente">
          <button type="button" className="stellen-dokument" onClick={() => onLesen('anschreiben')}>
            <span>Anschreiben</span>
            <small>Lesen, Word und PDF laden</small>
          </button>
          <button type="button" className="stellen-dokument" onClick={() => onLesen('lebenslauf')}>
            <span>Lebenslauf</span>
            <small>Lesen, Word und PDF laden</small>
          </button>
        </div>
      )}

      <div className="stellen-aktionen">
        {bewerbbar && (
          <Button variante="primaer" onClick={onBeworben}>
            Als beworben markieren
          </Button>
        )}
        {beworben && <ButtonLink to="/bewerbungen">Im Tracker ansehen</ButtonLink>}
        {seite && <AussenLink href={seite} className="btn">Bewerbungsseite öffnen</AussenLink>}
        {neuestes && (
          <Button onClick={() => void erzeugen()} disabled={laeuft}>
            {fehler ? 'Nochmals erstellen' : 'Word und PDF neu erzeugen'}
          </Button>
        )}
      </div>
    </section>
  );
}
