import { useEffect, useMemo, useRef, useState } from 'react';
import { ApiFehler, dossierAnsichtUrl, dossierDatei, dossierErzeugen, type Dossier } from '../../api';
import { Button, useToast } from '../../ui';
import { dossierLesen, type Brief, type CvAbschnitt } from './dossierInhalt';

export type Dokument = 'anschreiben' | 'lebenslauf';

interface Props {
  titel: string;
  dossier: Dossier;
  dokument: Dokument;
  onWechseln: (d: Dokument) => void;
  onZurueck: () => void;
}

function speichern(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.rel = 'noopener';
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

/** Datei laden. Gibt es sie noch nicht (404), wird sie erst erzeugt und dann geladen. */
export async function dossierHerunterladen(d: Dossier, format: 'docx' | 'pdf') {
  let blob: Blob;
  try {
    blob = await dossierDatei(d.job_id, d.version, format);
  } catch (e) {
    if (!(e instanceof ApiFehler) || e.status !== 404) throw e;
    await dossierErzeugen(d.job_id, d.version);
    blob = await dossierDatei(d.job_id, d.version, format);
  }
  speichern(blob, `Dossier_${d.job_id}_v${d.version}.${format}`);
}

/** Leseansicht: Anschreiben und Lebenslauf als Blatt, dazu Word und PDF laden. */
export function DossierLesen({ titel, dossier, dokument, onWechseln, onZurueck }: Props) {
  const { zeige } = useToast();
  const inhalt = useMemo(() => dossierLesen(dossier.json), [dossier.json]);
  const ohneWord = dossier.word === false;
  const nurPdf = ohneWord && !(dokument === 'anschreiben' ? inhalt.brief : inhalt.cv);
  const kopf = useRef<HTMLHeadingElement>(null);
  const [laedt, setLaedt] = useState<'docx' | 'pdf' | null>(null);

  useEffect(() => kopf.current?.focus(), []);

  async function laden(format: 'docx' | 'pdf') {
    setLaedt(format);
    try {
      await dossierHerunterladen(dossier, format);
    } catch {
      zeige({
        text: `${format === 'pdf' ? 'PDF' : 'Word'} konnte nicht geladen werden.`,
        aktion: { label: 'Nochmals', onClick: () => void laden(format) },
      });
    } finally {
      setLaedt(null);
    }
  }

  return (
    <div className="stellen-lesen">
      <h1 className="nur-screenreader" tabIndex={-1} ref={kopf}>
        Dossier zu «{titel}», Version {dossier.version}
      </h1>
      <div className="stellen-lesen-leiste">
        <Button onClick={onZurueck}>Zurück</Button>
        <div role="group" aria-label="Dokument" className="stellen-lesen-wahl">
          <Button aria-pressed={dokument === 'anschreiben'} onClick={() => onWechseln('anschreiben')}>
            Anschreiben
          </Button>
          <Button aria-pressed={dokument === 'lebenslauf'} onClick={() => onWechseln('lebenslauf')}>
            Lebenslauf
          </Button>
        </div>
        <div className="stellen-lesen-laden">
          {!ohneWord && (
            <Button disabled={laedt !== null} onClick={() => void laden('docx')}>
              {laedt === 'docx' ? 'Word wird geladen' : 'Word laden'}
            </Button>
          )}
          <Button variante="primaer" disabled={laedt !== null} onClick={() => void laden('pdf')}>
            {laedt === 'pdf' ? 'PDF wird geladen' : 'PDF laden'}
          </Button>
        </div>
      </div>
      <article className="stellen-papier" aria-label={dokument === 'anschreiben' ? 'Anschreiben' : 'Lebenslauf'}>
        {nurPdf ? (
          <iframe className="stellen-pdf" src={dossierAnsichtUrl(dossier.job_id, dossier.version)} title={`Dossier als PDF, Version ${dossier.version}`} />
        ) : dokument === 'anschreiben' ? (
          inhalt.brief ? <BriefBlatt b={inhalt.brief} /> : <Rohtext json={dossier.json} />
        ) : inhalt.cv ? (
          <LebenslaufBlatt abschnitte={inhalt.cv} untertitel={inhalt.untertitel} />
        ) : (
          <Rohtext json={dossier.json} />
        )}
      </article>
    </div>
  );
}

function Rohtext({ json }: { json: string }) {
  return (
    <>
      <p className="stellen-papier-hinweis">Der Text hat nicht das erwartete Format. Hier steht er unverändert.</p>
      <pre className="stellen-roh">{json}</pre>
    </>
  );
}

function BriefBlatt({ b }: { b: Brief }) {
  return (
    <>
      {b.empfaenger.length > 0 && (
        <p className="stellen-papier-empfaenger">
          {b.empfaenger.map((z, i) => (
            <span key={i}>{z}</span>
          ))}
        </p>
      )}
      {b.ortDatum && <p>{b.ortDatum}</p>}
      {b.betreff && <h2>{b.betreff}</h2>}
      {b.anrede && <p>{b.anrede}</p>}
      {b.absaetze.map((a, i) => (
        <p key={i}>{a}</p>
      ))}
      {b.gruss && <p>{b.gruss}</p>}
    </>
  );
}

function LebenslaufBlatt({ abschnitte, untertitel }: { abschnitte: CvAbschnitt[]; untertitel: string }) {
  return (
    <>
      <h2>Lebenslauf</h2>
      {untertitel && <p className="stellen-papier-untertitel">{untertitel}</p>}
      {abschnitte.map((a, i) => (
        <section key={i}>
          {a.titel && <h3>{a.titel}</h3>}
          {a.eintraege.map((e, k) => (
            <div key={k} className="stellen-cv-eintrag">
              <p>
                {e.zeit && <span className="stellen-cv-zeit">{e.zeit}</span>} {e.was}
                {e.wo && `, ${e.wo}`}
              </p>
              {e.text && <p className="stellen-cv-text">{e.text}</p>}
            </div>
          ))}
          {a.zeilen.map((z, k) => (
            <p key={k}>
              <span className="stellen-cv-zeit">{z.links}</span> {z.rechts}
            </p>
          ))}
        </section>
      ))}
    </>
  );
}
