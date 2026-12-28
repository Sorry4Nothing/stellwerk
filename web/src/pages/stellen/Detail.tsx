import { useState } from 'react';
import { useLocation, useParams } from 'react-router';
import {
  jobAendern,
  jobLesen,
  quellenListe,
  useApi,
  useTakt,
  type JobDetail,
  type JobPatch,
  type Quelle,
  type Status,
} from '../../api';
import {
  Auswahl,
  Button,
  ButtonLink,
  FehlerZustand,
  Fehlerseite,
  MatchAnzeige,
  STATUS_ALLE,
  STATUS_NAMEN,
  Skeleton,
  TextBereich,
  Vorbehalt,
  datumCH,
  datumZeitCH,
  fehlerMeldung,
  useSeitentitel,
  useToast,
} from '../../ui';
import { AussenLink } from './Bausteine';
import { DossierKarte } from './DossierKarte';
import { DossierLesen, type Dokument } from './DossierLesen';
import { pensumText, sichereAdresse, textHinweis } from './filter';
import './stellen.css';

export default function StelleDetail() {
  const id = Number(useParams().id);
  useSeitentitel('Stelle');
  const stand = useApi((signal) => jobLesen(id, { signal }), [id]);
  // Quellennamen sind nur Beschriftung: fehlt die Liste, steht «Quelle 3».
  const quellen = useApi((signal) => quellenListe({ signal }));

  const nichtDa = !Number.isInteger(id) || id < 1 || (stand.zustand === 'fehler' && stand.fehler.status === 404);
  if (nichtDa) {
    return (
      <Fehlerseite
        code="404"
        gleis="ring"
        titel="Diese Stelle ist nicht mehr da"
        text="Sie wurde gelöscht oder nie gespeichert. Deine Bewerbungen sind davon nicht betroffen."
        aktionen={
          <>
            <ButtonLink to="/stellen" variante="primaer">
              Zu den Stellen
            </ButtonLink>
            <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
          </>
        }
      />
    );
  }
  if (stand.zustand === 'laden') {
    return (
      <>
        <div className="seitenkopf">
          <h1>Stelle</h1>
        </div>
        <Skeleton art="karte" anzahl={2} />
      </>
    );
  }
  if (stand.zustand === 'fehler') {
    return (
      <>
        <div className="seitenkopf">
          <h1>Stelle</h1>
        </div>
        <FehlerZustand titel="Stelle nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />
      </>
    );
  }
  return <Inhalt key={id} start={stand.daten} quellen={quellen.zustand === 'fertig' ? quellen.daten : []} />;
}

const fehlerText = fehlerMeldung;
const TEXTSUCHE_MS = 10_000;

function Inhalt({ start, quellen }: { start: JobDetail; quellen: Quelle[] }) {
  const [job, setJob] = useState(start);
  const [lesen, setLesen] = useState<Dokument | null>(null);
  const [fehler, setFehler] = useState('');
  const { zeige } = useToast();
  const { state } = useLocation() as { state: { liste?: string } | null };
  useSeitentitel(job.titel);

  const neuLesen = async () => setJob(await jobLesen(job.id));
  // Solange der Server den Text sucht, still nachsehen. Ein Fehler lässt stehen, was da ist.
  useTakt(job.text_suche === 'laeuft' && !job.text.trim() ? TEXTSUCHE_MS : undefined, () => void neuLesen().catch(() => undefined));

  async function aendern(patch: JobPatch): Promise<JobDetail | null> {
    setFehler('');
    try {
      const neu = await jobAendern(job.id, patch);
      setJob(neu);
      return neu;
    } catch (e) {
      setFehler(`${fehlerText(e, 'Der Server hat nicht geantwortet.')} Es wurde nichts geändert.`);
      return null;
    }
  }

  /** Status ändern, mit «Rückgängig» im Toast. */
  async function statusSetzen(nach: Status) {
    const vorher = job.status;
    if (nach === vorher) return;
    if (!(await aendern({ status: nach }))) return;
    zeige({
      text: `Status: ${STATUS_NAMEN[nach]}.`,
      aktion: { label: 'Rückgängig', onClick: () => void aendern({ status: vorher }) },
    });
  }

  /** Ein Klick: Status «Beworben» mit dem heutigen Datum, mit «Rückgängig». */
  async function beworbenMarkieren() {
    const vorher = job.status;
    if (!(await aendern({ status: 'beworben', beworben_am: new Date().toISOString() }))) return;
    zeige({
      text: 'Als beworben markiert.',
      aktion: { label: 'Rückgängig', onClick: () => void aendern({ status: vorher }) },
    });
  }

  if (lesen && job.dossiers[0]) {
    return (
      <DossierLesen
        titel={job.titel}
        dossier={job.dossiers[0]}
        dokument={lesen}
        onWechseln={setLesen}
        onZurueck={() => setLesen(null)}
      />
    );
  }

  const angaben = [job.firma, job.ort, pensumText(job)].filter(Boolean).join(', ');
  const nurAuswahl = (STATUS_ALLE as readonly Status[]).map((s) => ({ wert: s, label: STATUS_NAMEN[s] }));

  return (
    <div className="stellen-detail">
      <div className="stellen-hauptspalte">
        <div>
          <ButtonLink to={`/stellen${state?.liste ?? ''}`} state={{ zurueck: state?.liste !== undefined }}>Zurück zur Liste</ButtonLink>
        </div>

        <header className="stellen-titelzeile">
          <div>
            <h1>{job.titel}</h1>
            <p className="stellen-gedaempft">{angaben || 'Firma und Ort unbekannt'}</p>
          </div>
          <div className="stellen-match-gross">
            <MatchAnzeige match={job.match} />
          </div>
        </header>

        <div className="stellen-marken">
          {job.ist_vermittler && <span className="chip">Personalvermittler</span>}
          {job.vorfilter === 'aus' && <span className="chip">Aussortiert</span>}
          {job.abgelaufen && <span className="chip">Abgelaufen</span>}
        </div>

        {job.abgelaufen && (
          <p className="stellen-hinweisbox">
            Das Inserat ist seit dem {datumCH(job.zuletzt_gesehen)} nicht mehr online. Der Text bleibt hier gespeichert.
          </p>
        )}
        {job.ist_vermittler && (
          <p className="stellen-hinweisbox">Das Inserat kommt von einem Vermittler, nicht direkt von der Firma.</p>
        )}
        {job.vorfilter === 'vorbehalt' && (
          <div className="stellen-hinweisbox stellen-hinweisbox-vorbehalt">
            <Vorbehalt grund={job.vorfilter_grund} />
            <p>Der Vorfilter lässt die Stelle zu, ist sich aber nicht sicher. Prüfe sie selbst.</p>
          </div>
        )}
        {job.vorfilter === 'aus' && (
          <p className="stellen-hinweisbox">
            Der Vorfilter hat diese Stelle aussortiert{job.vorfilter_grund ? `: ${job.vorfilter_grund}` : ''}. Du kannst
            dich trotzdem bewerben.
          </p>
        )}
        {fehler && (
          <p className="stellen-dialogfehler" role="alert">
            {fehler}
          </p>
        )}

        <DossierKarte job={job} onLesen={setLesen} onBeworben={() => void beworbenMarkieren()} onGeaendert={neuLesen} />

        <div className="stellen-zweispaltig stellen-passt-fehlt">
          <section>
            <h2 className="stellen-klein stellen-passt">Das passt</h2>
            <p className="stellen-text">{job.match === null ? 'Noch nicht bewertet' : job.passt || 'Nichts angegeben'}</p>
          </section>
          <section>
            <h2 className="stellen-klein">Das fehlt</h2>
            <p className="stellen-text">{job.match === null ? 'Noch nicht bewertet' : job.fehlt || 'Nichts angegeben'}</p>
          </section>
        </div>

        <section>
          <h2 className="stellen-klein">Aus dem Inserat</h2>
          <InseratText job={job} />
        </section>

        <section>
          <h2 className="stellen-klein">Kontakt und Weg</h2>
          {job.kontakt || job.bewerbungsweg ? (
            <p className="stellen-text">{[job.kontakt, job.bewerbungsweg].filter(Boolean).join('\n')}</p>
          ) : (
            <p className="stellen-gedaempft">Noch nichts angegeben.</p>
          )}
        </section>

        {job.status !== 'passt_nicht' && (
          <div>
            <Button onClick={() => void statusSetzen('passt_nicht')}>Passt nicht</Button>
          </div>
        )}
      </div>

      <aside className="stellen-seitenspalte" aria-label="Verlauf, Fundorte und Notizen">
        <section className="karte stellen-block">
          <Auswahl label="Status ändern" wert={job.status} optionen={nurAuswahl} onChange={(s) => void statusSetzen(s)} />
        </section>

        <section className="karte stellen-block" aria-labelledby="stellen-fundorte">
          <h2 id="stellen-fundorte" className="stellen-klein">
            Fundorte
          </h2>
          <Fundorte job={job} quellen={quellen} />
          <p className="stellen-gedaempft stellen-klein-text">Zuletzt im Inserat gesehen am {datumCH(job.zuletzt_gesehen)}.</p>
          <Button onClick={() => void aendern({ abgelaufen: !job.abgelaufen })}>
            {job.abgelaufen ? 'Wieder als offen markieren' : 'Als abgelaufen markieren'}
          </Button>
        </section>

        <section className="karte stellen-block" aria-labelledby="stellen-verlauf">
          <h2 id="stellen-verlauf" className="stellen-klein">
            Verlauf
          </h2>
          {job.verlauf.length === 0 ? (
            <p className="stellen-gedaempft">Noch keine Änderung.</p>
          ) : (
            <ol className="stellen-verlauf">
              {job.verlauf.map((v) => (
                <li key={v.id}>
                  {/* Von und nach gleich: kein Statuswechsel, sondern eine Neubewertung (Notiz: «Match 65 → 78, Profil geändert»). */}
                  {v.von && v.von === v.nach ? (
                    <span>
                      <strong>Neu bewertet</strong>
                    </span>
                  ) : (
                    <span>
                      {v.von ? `${statusName(v.von)} → ` : ''}
                      <strong>{statusName(v.nach)}</strong>
                    </span>
                  )}
                  <time dateTime={v.zeit}>{datumZeitCH(v.zeit)}</time>
                  {v.notiz && v.notiz !== 'Stelle gefunden' && <span className="stellen-gedaempft">{v.notiz}</span>}
                </li>
              ))}
            </ol>
          )}
        </section>

        <Notizen job={job} aendern={aendern} />
      </aside>

    </div>
  );
}

const statusName = (s: string) => STATUS_NAMEN[s as Status] ?? s;

const LANG = 1500;

/** Inserat-Text als reiner Text: Zeilenumbrüche bleiben, HTML wird nie gerendert. */
function InseratText({ job }: { job: JobDetail }) {
  const { text } = job;
  const [ganz, setGanz] = useState(false);
  if (!text.trim()) {
    return (
      <div role="status">
        <p>
          <strong>{textHinweis(job)}</strong>
        </p>
        <p className="stellen-gedaempft">
          {job.text_suche === 'laeuft'
            ? 'Sobald er da ist, steht er hier.'
            : job.text_suche === 'nicht_gefunden' && job.fundorte?.length
              ? 'Lies das Inserat über den Link bei «Fundorte».'
              : 'Zu dieser Stelle ist kein Text gespeichert.'}
        </p>
      </div>
    );
  }
  const lang = text.length > LANG;
  return (
    <>
      <p id="stellen-inserat" className={`stellen-text${lang && !ganz ? ' stellen-gekuerzt' : ''}`}>
        {text}
      </p>
      {lang && (
        <Button aria-expanded={ganz} aria-controls="stellen-inserat" onClick={() => setGanz(!ganz)}>
          {ganz ? 'Weniger zeigen' : 'Ganzen Text zeigen'}
        </Button>
      )}
    </>
  );
}

function Fundorte({ job, quellen }: { job: JobDetail; quellen: Quelle[] }) {
  const orte = job.fundorte ?? [];
  if (orte.length === 0) return <p className="stellen-gedaempft">Ohne Link zum Inserat.</p>;
  return (
    <ul className="stellen-fundorte">
      {orte.map((f) => {
        const href = sichereAdresse(f.url);
        // quelle_id 0: ohne Quelle, dann steht nur der Link da.
        const name = f.quelle_id ? (quellen.find((q) => q.id === f.quelle_id)?.name ?? `Quelle ${f.quelle_id}`) : '';
        return (
          <li key={f.id}>
            {name && <span>{name}</span>}
            {href ? <AussenLink href={href}>{new URL(href).host}</AussenLink> : <span>{f.url}</span>}
          </li>
        );
      })}
    </ul>
  );
}

function Notizen({ job, aendern }: { job: JobDetail; aendern: (p: JobPatch) => Promise<JobDetail | null> }) {
  const [text, setText] = useState(job.notizen);
  const [gespeichert, setGespeichert] = useState(false);
  return (
    <section className="karte stellen-block">
      <form
        className="stellen-formular"
        onSubmit={(e) => {
          e.preventDefault();
          void aendern({ notizen: text }).then((neu) => setGespeichert(neu !== null));
        }}
      >
        <TextBereich
          label="Notizen"
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setGespeichert(false);
          }}
          placeholder="Gespräch, Eindruck, offene Fragen"
          rows={4}
          maxLength={20000}
        />
        <div className="stellen-aktionen">
          <Button type="submit" disabled={text === job.notizen}>
            Notiz speichern
          </Button>
          <span role="status" className="stellen-gedaempft">
            {gespeichert && text === job.notizen ? 'Gespeichert.' : ''}
          </span>
        </div>
      </form>
    </section>
  );
}
