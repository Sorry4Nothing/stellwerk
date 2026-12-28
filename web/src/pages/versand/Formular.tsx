// Karte «Online-Formular» der Prüfansicht: Adresse, Fragen, ausgefüllte Angaben und Bilder.
// Beschriftungen, Optionen und Links stammen von der Seite der Firma und erscheinen nur als Text.
import { useRef, useState, type FormEvent, type ReactNode } from 'react';
import { ablageLesen, beilagenLesen, formularBildUrl, useApi, type Ablage, type Formular, type FormularEingabe, type FormularFeld, type VersandDetail } from '../../api';
import { Auswahl, Button, DatumFeld, Haken, Segment, Skeleton, TextBereich, TextFeld, dateigroesse, fehlerMeldung } from '../../ui';
import { AussenLink } from '../stellen/Bausteine';
import { sichereAdresse } from '../stellen/filter';
import {
  DATEI_NAMEN,
  alsText,
  antwortVon,
  eingabeVon,
  feldFehler,
  formularHost,
  formularPhase,
  herkunft,
  istGeaendert,
  istGemerkt,
  istMerkbar,
  istZugestimmt,
  nachSchritt,
  offeneZuerst,
  ohneBeilage,
  vorgabe,
  type Entwurf,
} from './formularLogik';

interface Props {
  v: VersandDetail;
  f: Formular;
  jobId: number;
  /** id des Formulars: der Knopf dazu steht rechts beim nächsten Schritt. */
  formId: string;
  /** start: Adresse bestätigen. fragen: Felder beantworten. ansehen: nichts zu ändern. */
  ansicht: 'start' | 'fragen' | 'ansehen';
  gesperrt: boolean;
  entwurf: Entwurf;
  onEntwurf: (e: Entwurf) => void;
  onBeilagen: (namen: string[]) => void;
  adresseOk: boolean;
  onAdresseOk: (ok: boolean) => void;
  onPruefen: (eingabe: FormularEingabe) => void;
}

export function FormularKarte({ v, f, jobId, formId, ansicht, gesperrt, entwurf, onEntwurf, onBeilagen, adresseOk, onAdresseOk, onPruefen }: Props) {
  const [versucht, setVersucht] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const brauchtHaken = !v.weg.aus_inserat && !v.weg_bestaetigt;
  const hakenFehlt = brauchtHaken && !adresseOk;
  const felder = ansicht === 'fragen' ? f.felder : [];
  const fragen = offeneZuerst(felder.filter((x) => !x.einwilligung));
  const einwilligungen = felder.filter((x) => x.einwilligung);

  const brauchtBeilage = felder.some(ohneBeilage);
  const ablage = useApi(
    async (signal) => {
      if (!brauchtBeilage) return null;
      const [ablage, wahl] = await Promise.all([ablageLesen({ signal }), beilagenLesen(jobId, { signal })]);
      return { ablage, gewaehlt: wahl.namen };
    },
    [jobId, brauchtBeilage],
  );
  const schon = ablage.daten?.gewaehlt.filter((n) => !entwurf.geschickt.includes(n)) ?? [];
  const fehlerVon = (x: FormularFeld) => feldFehler(x, entwurf, entwurf.beilagen.length > 0 || schon.length > 0);

  function absenden(e: FormEvent) {
    e.preventDefault();
    setVersucht(true);
    // In der Reihenfolge auf dem Bildschirm, damit der Fokus auf den ersten Fehler geht.
    const erstes = hakenFehlt ? 'adresse' : [...fragen.flatMap(([, liste]) => liste), ...einwilligungen].find((x) => fehlerVon(x))?.id;
    if (erstes !== undefined) {
      const block = [...(form.current?.querySelectorAll<HTMLElement>('[data-feld]') ?? [])].find((el) => el.dataset.feld === erstes);
      block?.querySelector<HTMLElement>('input, textarea, button')?.focus();
      return;
    }
    setVersucht(false);
    onPruefen(eingabeVon(felder, entwurf, brauchtHaken && adresseOk));
  }

  const eingabe = (x: FormularFeld) => (
    <Eingabe key={x.id} f={x} entwurf={entwurf} onEntwurf={onEntwurf} fehler={versucht ? fehlerVon(x) || undefined : undefined}>
      {ohneBeilage(x) && <BeilagenWaehlen stand={ablage} schon={schon} feld={nameVon(x)} gewaehlt={entwurf.beilagen} onChange={onBeilagen} />}
    </Eingabe>
  );

  return (
    <section className="karte vs-stapel" aria-labelledby={`${formId}-titel`}>
      <h2 id={`${formId}-titel`}>Online-Formular</h2>
      <Adresse v={v} />
      {f.grund && f.grund !== v.grund && <p>{f.grund}</p>}

      {ansicht === 'ansehen' ? (
        <Angaben felder={f.felder} />
      ) : (
        <form id={formId} ref={form} onSubmit={absenden} noValidate>
          <fieldset className="vs-gruppe vs-fragen" disabled={gesperrt}>
            <legend className="nur-screenreader">Angaben zum Formular</legend>
            {brauchtHaken && (
              <div data-feld="adresse">
                <Haken checked={adresseOk} onChange={onAdresseOk} aria-describedby={versucht && hakenFehlt ? `${formId}-haken` : undefined}>
                  Ich habe die Adresse geprüft, Bewerbungen dürfen dorthin
                </Haken>
                {versucht && hakenFehlt && (
                  <p id={`${formId}-haken`} className="feld-fehler">
                    Bestätige zuerst die Adresse.
                  </p>
                )}
              </div>
            )}
            {ansicht === 'start' && (
              <div className="vs-stapel vs-leise">
                <p>
                  Mit «{formularPhase(v, f) === 'von_hand' ? 'Nochmals versuchen' : 'Formular ausfüllen'}» öffnet Stellwerk die Seite der Firma, füllt das Formular aus und hält vor dem Absenden an.
                </p>
                <p>Hat das Formular mehrere Schritte, sieht die Firma die Angaben der früheren Schritte schon beim Ausfüllen. Dateien gehen dabei nicht mit.</p>
              </div>
            )}
            {fragen.map(([schritt, liste]) => (
              <fieldset key={schritt} className="vs-gruppe vs-schritt">
                <legend>{fragen.length > 1 ? `Schritt ${schritt}` : 'Angaben'}</legend>
                {liste.map(eingabe)}
              </fieldset>
            ))}
            {einwilligungen.length > 0 && (
              <fieldset className="vs-gruppe vs-schritt">
                <legend>Einwilligungen</legend>
                <p className="vs-leise">Lies sie und entscheide selbst. Stellwerk kreuzt hier nie etwas für dich an.</p>
                {einwilligungen.map(eingabe)}
              </fieldset>
            )}
          </fieldset>
        </form>
      )}

      <Bilder jobId={jobId} titel="So sieht das ausgefüllte Formular aus" alt="Ausgefülltes Formular" namen={ansicht === 'start' ? [] : f.bilder} schritte={nachSchritt(f.felder).length} />
      <Bilder jobId={jobId} titel="Belege nach dem Absenden" alt="Seite der Firma nach dem Absenden" namen={f.belege} />
    </section>
  );
}

function Adresse({ v }: { v: VersandDetail }) {
  const { adresse, fundstelle, aus_inserat } = v.weg;
  const ziel = sichereAdresse(adresse);
  const fund = sichereAdresse(fundstelle);
  return (
    <div className="vs-stapel-eng">
      <p>
        <strong>{formularHost(adresse) ?? 'Adresse unbekannt'}</strong>
      </p>
      <p className="vs-adresse vs-leise">{ziel ? <AussenLink href={ziel}>{adresse}</AussenLink> : adresse}</p>
      {!aus_inserat && <p className="vs-warnung">Diese Adresse stammt nicht aus dem Original-Inserat</p>}
      <p className="vs-leise">Fundstelle: {fund ? <AussenLink href={fund}>{new URL(fund).host}</AussenLink> : fundstelle || 'unbekannt'}</p>
    </div>
  );
}

const gross = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const nameVon = (f: FormularFeld) => f.beschriftung || 'Feld ohne Beschriftung';

interface EingabeProps {
  f: FormularFeld;
  entwurf: Entwurf;
  onEntwurf: (e: Entwurf) => void;
  fehler?: string;
  children?: ReactNode;
}

function Eingabe({ f, entwurf, onEntwurf, fehler, children }: EingabeProps) {
  if (f.einwilligung) return <Einwilligung f={f} entwurf={entwurf} onEntwurf={onEntwurf} fehler={fehler} />;

  const wert = antwortVon(f, entwurf);
  const setzen = (neu: string) => onEntwurf({ ...entwurf, antworten: { ...entwurf.antworten, [f.id]: neu } });
  const seite = vorgabe(f);
  const label = f.pflicht ? nameVon(f) : `${nameVon(f)} (freiwillig)`;
  const hinweis = !istGeaendert(f, entwurf) && f.wert && !seite && f.art !== 'haken' ? gross(herkunft(f)) : undefined;
  const allgemein = { label, fehler, hinweis };

  return (
    <div className="vs-frage" data-feld={f.id}>
      <Bedienelement f={f} wert={wert} setzen={setzen} {...allgemein} />
      {children}
      {seite &&
        !wert &&
        (seite.persoenlich ? (
          <p className="vs-leise">Die Seite hat hier etwas vorgewählt. Das zählt nicht, antworte selbst.</p>
        ) : (
          <div className="vs-vorgabe">
            <p className="vs-leise">
              Im Formular steht «{seite.text}». Stimmt das?
            </p>
            <Button onClick={() => setzen(seite.text)} aria-label={`«${seite.text}» übernehmen für ${nameVon(f)}`}>
              Übernehmen
            </Button>
          </div>
        ))}
      {istMerkbar(f, entwurf) && (
        <Haken checked={istGemerkt(f, entwurf)} onChange={(an) => onEntwurf({ ...entwurf, merken: { ...entwurf.merken, [f.id]: an } })} aria-label={`Für spätere Formulare merken: ${nameVon(f)}`}>
          Für spätere Formulare merken
        </Haken>
      )}
    </div>
  );
}

/** Ein Pflichtfeld für eine Datei, die im Dossier fehlt: der Nutzer kreuzt selbst an, was aus der Ablage dazukommt. */
function BeilagenWaehlen({
  stand,
  schon,
  feld,
  gewaehlt,
  onChange,
}: {
  stand: ReturnType<typeof useApi<{ ablage: Ablage } | null>>;
  /** Schon bei der Bewerbung, nicht von hier. */
  schon: readonly string[];
  feld: string;
  gewaehlt: readonly string[];
  onChange: (namen: string[]) => void;
}) {
  if (stand.zustand === 'laden' || stand.daten === null) return <Skeleton anzahl={1} />;
  if (stand.zustand === 'fehler') {
    return (
      <div className="vs-stapel-eng">
        <p className="vs-leise">Beilagen nicht geladen. {fehlerMeldung(stand.fehler)}</p>
        <Button onClick={stand.neuLaden}>Beilagen nochmals laden</Button>
      </div>
    );
  }
  const { ablage } = stand.daten;
  const frei = ablage.beilagen.filter((b) => !schon.includes(b.name));
  if (!ablage.eingerichtet) return <p className="vs-leise">Auf dem Server ist keine Ablage für Beilagen eingerichtet.</p>;
  if (!ablage.erreichbar) {
    return (
      <div className="vs-stapel-eng">
        <p className="vs-leise">Die Ablage ist nicht erreichbar. Beilagen kannst du gerade nicht wählen.</p>
        <Button onClick={stand.neuLaden}>Ablage nochmals prüfen</Button>
      </div>
    );
  }
  return (
    <div className="vs-stapel-eng">
      {schon.length > 0 && <p className="vs-leise">Schon bei der Bewerbung: {schon.join(', ')}.</p>}
      {frei.length === 0 ? (
        <p className="vs-leise">In der Ablage liegt keine weitere Datei. Leg sie in den Ordner «Beilagen».</p>
      ) : (
        <fieldset className="vs-gruppe">
          <legend>Beilage aus der Ablage für «{feld}»</legend>
          {frei.map((b) => (
            <Haken key={b.name} checked={gewaehlt.includes(b.name)} onChange={(an) => onChange(an ? [...gewaehlt, b.name] : gewaehlt.filter((n) => n !== b.name))}>
              <span>
                {b.name} <small>{dateigroesse(b.groesse)}</small>
              </span>
            </Haken>
          ))}
          <p className="vs-leise">Was du ankreuzt, kommt beim nächsten Ausfüllen zur Bewerbung. Deine Antworten bleiben.</p>
        </fieldset>
      )}
    </div>
  );
}

interface BedienProps {
  f: FormularFeld;
  wert: string;
  setzen: (wert: string) => void;
  label: string;
  fehler?: string;
  hinweis?: string;
}

function Bedienelement({ f, wert, setzen, ...rest }: BedienProps) {
  // Gleiche Texte lassen sich nicht unterscheiden, auch der Browser-Dienst nimmt sie nicht an.
  const optionen = [...new Set(f.optionen)].map((o) => ({ wert: o, label: f.art === 'datei' ? (DATEI_NAMEN[o] ?? o) : o }));
  // «Keine Angabe» nur, wo sie stimmt: eine Vorgabe der Seite bliebe trotzdem stehen.
  const wahl = f.pflicht || (f.quelle === 'offen' && f.wert) || f.art === 'datei' ? optionen : [{ wert: '', label: 'Keine Angabe' }, ...optionen];
  switch (f.art) {
    case 'haken':
      return (
        <Haken checked={wert === 'ja'} onChange={(an) => setzen(an ? 'ja' : 'nein')}>
          {rest.label}
        </Haken>
      );
    case 'datei':
      if (optionen.length === 0) {
        return (
          <div>
            <p>{rest.label}</p>
            <p className="vs-warnung">Dafür gibt es im Dossier keine passende Datei.</p>
          </div>
        );
      }
      return <Auswahl {...rest} wert={wert} optionen={wahl} onChange={setzen} platzhalter={wert || undefined} />;
    case 'radio':
      if (optionen.length <= 4) return <Segment {...rest} legende={rest.label} wert={wert} optionen={wahl} onChange={setzen} />;
      return <Auswahl {...rest} wert={wert} optionen={wahl} onChange={setzen} />;
    case 'auswahl':
      return <Auswahl {...rest} wert={wert} optionen={wahl} onChange={setzen} />;
    case 'datum':
      return <DatumFeld {...rest} value={wert} onChange={setzen} />;
    case 'mehrzeilig':
      return <TextBereich {...rest} rows={5} maxLength={20000} value={wert} onChange={(e) => setzen(e.target.value)} />;
    default:
      return <TextFeld {...rest} type="text" inputMode={f.art === 'zahl' ? 'decimal' : undefined} autoComplete="off" maxLength={2000} value={wert} onChange={(e) => setzen(e.target.value)} />;
  }
}

function Einwilligung({ f, entwurf, onEntwurf, fehler }: Omit<EingabeProps, 'children'>) {
  const link = sichereAdresse(f.link);
  const vorgewaehlt = f.quelle === 'offen' && f.wert === 'ja';
  const id = `vs-einwilligung-${f.id}`;
  return (
    <div className="vs-frage" data-feld={f.id}>
      <Haken
        checked={istZugestimmt(f, entwurf)}
        onChange={(an) => onEntwurf({ ...entwurf, einwilligungen: { ...entwurf.einwilligungen, [f.id]: an } })}
        aria-describedby={fehler ? id : undefined}
      >
        {f.pflicht ? nameVon(f) : `${nameVon(f)} (freiwillig)`}
      </Haken>
      {fehler && (
        <p id={id} className="feld-fehler">
          {fehler}
        </p>
      )}
      {link && (
        <p className="vs-leise">
          Zum Nachlesen: <AussenLink href={link}>{link}</AussenLink>
        </p>
      )}
      {vorgewaehlt && <p className="vs-leise">Die Seite hat diesen Haken schon gesetzt. Lässt du ihn hier leer, nimmt Stellwerk ihn weg.</p>}
    </div>
  );
}

/** Alles, was im Formular steht, mit der Herkunft in Worten. */
function Angaben({ felder }: { felder: readonly FormularFeld[] }) {
  const schritte = nachSchritt(felder);
  return schritte.map(([schritt, liste]) => (
    <div key={schritt} className="vs-stapel">
      <h3>{schritte.length > 1 ? `Schritt ${schritt}` : 'Angaben'}</h3>
      <dl className="vs-angaben">
        {liste.map((f) => (
          <div key={f.id}>
            <dt>{nameVon(f)}</dt>
            <dd>
              {f.art === 'haken' ? (f.wert === 'ja' ? 'Ja' : 'Nein') : f.wert ? <span className="vs-text">{alsText(f)}</span> : 'Leer'}
              <small>{gross(herkunft(f))}</small>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  ));
}

function Bilder({ jobId, titel, alt, namen, schritte }: { jobId: number; titel: string; alt: string; namen: readonly string[]; schritte?: number }) {
  if (namen.length === 0) return null;
  // Ein Bild kann fehlen. Dann ist nicht sicher, zu welchem Schritt die anderen gehören.
  const wort = schritte === namen.length ? 'Schritt' : 'Bild';
  return (
    <div className="vs-stapel">
      <h3>{titel}</h3>
      <ul className="vs-bilder">
        {namen.map((name, i) => (
          <li key={name}>
            <Bild src={formularBildUrl(jobId, name)} alt={namen.length > 1 ? `${alt}, ${wort} ${i + 1} von ${namen.length}` : alt} />
          </li>
        ))}
      </ul>
    </div>
  );
}

function Bild({ src, alt }: { src: string; alt: string }) {
  const [fehlt, setFehlt] = useState(false);
  if (fehlt) return <p className="vs-warnung">{alt}: Bild nicht geladen.</p>;
  return (
    <AussenLink href={src}>
      <img src={src} alt={alt} loading="lazy" onError={() => setFehlt(true)} />
      <span aria-hidden="true">Gross öffnen</span>
    </AussenLink>
  );
}
