// Verlangt das Inserat Beilagen, steht hier die Textstelle mit passenden Dateien aus der Ablage. Dazu kommt nur, was der Nutzer ankreuzt.
import { useRef, useState } from 'react';
import { Link } from 'react-router';
import { ablageLesen, beilagenLesen, useApi, type Ablage, type AnschreibenDetail, type BeilagenWahl } from '../../api';
import { FehlerZustand, Haken, Skeleton, fehlerMeldung } from '../../ui';
import { beilagenErgaenzen } from '../stellen/beilagenLogik';

const HERKUNFT: Record<BeilagenWahl['herkunft'], string> = { eigene: 'Von dir für diese Stelle gewählt', standard: 'Standard aus den Einstellungen', keine: '' };

interface Props {
  a: AnschreibenDetail;
  /** Nichts mehr zu wählen, z. B. schon beworben. */
  nurLesen: boolean;
  onGeaendert: () => void;
}

export function Beilagen({ a, nurLesen, onGeaendert }: Props) {
  const ablage = useApi((signal) => ablageLesen({ signal }));
  const wahl = useApi((signal) => beilagenLesen(a.job_id, { signal }), [a.job_id]);
  const verlangt = a.beilagen?.verlangt ?? false;
  const ohneAblage = (ablage.zustand === 'fertig' && !ablage.daten.eingerichtet) || (ablage.zustand === 'fehler' && ablage.fehler.status === 501);
  if (ohneAblage && !verlangt) return null;

  return (
    <section className="karte fg-stapel" aria-labelledby="fg-beilagen">
      <h2 id="fg-beilagen">{verlangt ? 'Das Inserat verlangt Beilagen' : 'Beilagen'}</h2>
      {verlangt && (
        // Fremder Text aus dem Inserat: nur als Text.
        <figure className="fg-beleg">
          <figcaption>Textstelle im Inserat</figcaption>
          <blockquote>{a.beilagen.stelle}</blockquote>
        </figure>
      )}
      {ohneAblage ? (
        <p className="fg-warnung">Auf dem Server ist keine Ablage eingerichtet. Darum kann Stellwerk keine Beilagen mitschicken.</p>
      ) : ablage.zustand === 'fehler' ? (
        <FehlerZustand titel="Beilagen nicht geladen" fehler={ablage.fehler} onNochmals={ablage.neuLaden} />
      ) : wahl.zustand === 'fehler' ? (
        <FehlerZustand titel="Beilagen nicht geladen" fehler={wahl.fehler} onNochmals={wahl.neuLaden} />
      ) : ablage.zustand === 'laden' || wahl.zustand === 'laden' ? (
        <Skeleton anzahl={1} />
      ) : (
        <Wahl jobId={a.job_id} ablage={ablage.daten} start={wahl.daten} vorschlag={verlangt && !nurLesen ? (a.beilagen.vorschlag ?? []) : null} onGeaendert={onGeaendert} />
      )}
      {!nurLesen && !ohneAblage && (
        <p>
          <Link to={`/stellen/${a.job_id}`}>Beilagen in der Stelle ändern</Link>
        </p>
      )}
    </section>
  );
}

function Wahl({ jobId, ablage, start, vorschlag, onGeaendert }: { jobId: number; ablage: Ablage; start: BeilagenWahl; vorschlag: readonly string[] | null; onGeaendert: () => void }) {
  const [wahl, setWahl] = useState(start);
  /** Hier angekreuzt: bleibt als Haken stehen, auch wenn der Server die Datei nicht mehr vorschlägt. */
  const [hier, setHier] = useState<string[]>([]);
  const [speichert, setSpeichert] = useState<string | null>(null);
  const [fehler, setFehler] = useState('');
  const sperre = useRef(false);
  const angebot = [...new Set([...hier, ...(vorschlag ?? [])])].filter((n) => hier.includes(n) || !start.namen.includes(n));
  const gewaehlt = wahl.namen.filter((n) => !angebot.includes(n));

  async function setzen(name: string, an: boolean) {
    if (sperre.current) return;
    sperre.current = true;
    setSpeichert(name);
    setFehler('');
    setHier((h) => [...new Set([...h, name])]);
    try {
      setWahl(await beilagenErgaenzen(jobId, an ? [name] : [], an ? undefined : name));
      onGeaendert();
    } catch (e) {
      setFehler(`${fehlerMeldung(e)} Die letzte Änderung ist nicht gespeichert.`);
    } finally {
      sperre.current = false;
      setSpeichert(null);
    }
  }

  return (
    <>
      <div>
        {wahl.namen.length === 0 ? (
          <p>Es geht keine Beilage mit.</p>
        ) : (
          gewaehlt.length > 0 && (
            <>
              <p>Diese Beilagen gehen mit:</p>
              <ul className="fg-sperren">
                {gewaehlt.map((n) => (
                  <li key={n}>
                    {n}
                    {ablage.erreichbar && !ablage.beilagen.some((b) => b.name === n) && <span className="fg-warnung"> liegt nicht mehr in der Ablage</span>}
                  </li>
                ))}
              </ul>
            </>
          )
        )}
        {HERKUNFT[wahl.herkunft] && <p className="fg-leise">{HERKUNFT[wahl.herkunft]}</p>}
      </div>
      {!ablage.erreichbar && <p className="fg-warnung">Die Ablage ist nicht erreichbar. Beilagen kannst du gerade nicht wählen.</p>}
      {vorschlag && ablage.erreichbar && angebot.length > 0 && (
        <fieldset className="fg-gruppe-felder">
          <legend>Passt dazu und geht nur mit, wenn du es ankreuzt</legend>
          {angebot.map((n) => (
            <Haken key={n} checked={speichert === n ? !wahl.namen.includes(n) : wahl.namen.includes(n)} onChange={(an) => void setzen(n, an)}>
              {n}
            </Haken>
          ))}
        </fieldset>
      )}
      {vorschlag && ablage.erreichbar && angebot.length === 0 && (
        <p className="fg-warnung">
          {wahl.namen.length > 0
            ? 'Eine weitere passende Datei liegt nicht in der Ablage. Prüf, ob deine Wahl genügt.'
            : 'In der Ablage liegt keine passende Datei. Leg sie in den Ordner «Beilagen» oder wähl selbst eine aus.'}
        </p>
      )}
      <p className="nur-screenreader" role="status">
        {speichert ? 'Wird gespeichert.' : hier.length > 0 && !fehler ? 'Beilagen gespeichert.' : ''}
      </p>
      {fehler && (
        <p className="fg-fehler" role="alert">
          {fehler}
        </p>
      )}
    </>
  );
}
