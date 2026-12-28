import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router';
import { laufStarten, type Job, type JobsZahlen } from '../../api';
import {
  Auswahl,
  Button,
  ButtonLink,
  FehlerZustand,
  Haken,
  LeerZustand,
  MatchAnzeige,
  NeueStellenHinweis,
  Skeleton,
  StatusChip,
  SuchFeld,
  Vorbehalt,
  datumCH,
  fehlerMeldung,
  useSeitentitel,
  useToast,
  zahl,
} from '../../ui';
import {
  filterAusAdresse,
  filterInAdresse,
  istStandard,
  listenfilter,
  mitAnsicht,
  pensumText,
  textHinweis,
  zahlenfilter,
  type Ansicht,
  type Filter,
  type MatchFilter,
  type PensumFilter,
  type Sortierung,
  type StatusFilter,
  type VermittlerFilter,
  type VorbehaltFilter,
} from './filter';
import { herkunftText, type MitHerkunft } from './herkunft';
import { InitiativListe } from './InitiativListe';
import { SEITE, gemerktFuer, merken, useStellenListe, useZahlen } from './useStellen';
import { VorfilterBlock } from './VorfilterBlock';
import './stellen.css';

/** Beim Tippen wartet die Suche so lange auf den nächsten Buchstaben. */
const ENTPRELLEN_MS = 250;
/** Kurz nach «Jetzt suchen» schauen wir einmal früher nach. */
const NACH_SUCHE_MS = 5000;

const STATUS_OPTIONEN: readonly { wert: StatusFilter; label: string }[] = [
  { wert: 'offen', label: 'Noch nicht beworben' },
  { wert: 'alle', label: 'Alle' },
  { wert: 'gefunden', label: 'Gefunden' },
  { wert: 'dossier_bereit', label: 'Dossier bereit' },
  { wert: 'beworben', label: 'Beworben' },
  { wert: 'antwort', label: 'Antwort erhalten' },
  { wert: 'gespraech', label: 'Gespräch' },
  { wert: 'zusage', label: 'Zusage' },
  { wert: 'absage', label: 'Absage' },
  { wert: 'passt_nicht', label: 'Passt nicht' },
];
const MATCH_OPTIONEN: readonly { wert: MatchFilter; label: string }[] = [
  { wert: 'alle', label: 'Alle' },
  { wert: '80', label: 'ab 80 %' },
  { wert: '70', label: 'ab 70 %' },
  { wert: '50', label: 'ab 50 %' },
];
const VERMITTLER_OPTIONEN: readonly { wert: VermittlerFilter; label: string }[] = [
  { wert: 'alle', label: 'Alle' },
  { wert: 'direkt', label: 'Direkt von der Firma' },
  { wert: 'vermittler', label: 'Von Vermittlern' },
];
const PENSUM_OPTIONEN: readonly { wert: PensumFilter; label: string }[] = [
  { wert: 'alle', label: 'Alle' },
  { wert: '60', label: 'ab 60 %' },
  { wert: '80', label: 'ab 80 %' },
  { wert: '100', label: '100 %' },
];
const VORBEHALT_OPTIONEN: readonly { wert: VorbehaltFilter; label: string }[] = [
  { wert: 'zeigen', label: 'Zeigen' },
  { wert: 'nur', label: 'Nur mit Vorbehalt' },
  { wert: 'ausblenden', label: 'Ausblenden' },
];
const SORT_OPTIONEN: readonly { wert: Sortierung; label: string }[] = [
  { wert: 'match', label: 'Höchster Match zuerst' },
  { wert: 'neu', label: 'Neueste zuerst' },
  { wert: 'titel', label: 'Titel A bis Z' },
];

/** Wie viele der selteneren Filter (Firma, Vermittler, Pensum, Vorbehalt, Aussortierte, Abgelaufene) gesetzt sind. */
const weitereAktiv = (f: Filter) =>
  [f.firma !== '', f.vermittler !== 'alle', f.pensum !== 'alle', f.vorbehalt !== 'zeigen', f.aussortierte, f.abgelaufene].filter(Boolean).length;

const REITER: readonly { ansicht: Ansicht; label: string; anzahl: (z: JobsZahlen) => number }[] = [
  { ansicht: 'bewertet', label: 'Bewertet', anzahl: (z) => z.bewertet },
  { ansicht: 'unbewertet', label: 'Noch nicht bewertet', anzahl: (z) => z.wartet + z.ohne_text },
  { ansicht: 'initiativ', label: 'Initiativ möglich', anzahl: (z) => z.initiativ },
];

const stellenWort = (n: number) => `${zahl(n)} ${n === 1 ? 'Stelle' : 'Stellen'}`;

/** «312 warten auf Bewertung, bei 88 fehlt der Inserat-Text». Sind Aussortierte dabei, warten nicht alle: sie werden nie bewertet. */
function wartendText({ wartet, ohne_text }: JobsZahlen, mitAussortierten = false): string {
  const teile = [];
  if (mitAussortierten) teile.push(`${stellenWort(wartet + ohne_text)} ohne Match, Aussortierte werden nie bewertet`);
  else if (wartet > 0) teile.push(`${zahl(wartet)} ${wartet === 1 ? 'wartet' : 'warten'} auf Bewertung`);
  if (ohne_text > 0) teile.push(`bei ${zahl(ohne_text)} fehlt der Inserat-Text`);
  const satz = teile.join(', ');
  return satz.charAt(0).toUpperCase() + satz.slice(1);
}

function useEntprellt(wert: string): string {
  const [spaeter, setSpaeter] = useState(wert);
  useEffect(() => {
    const t = setTimeout(() => setSpaeter(wert), ENTPRELLEN_MS);
    return () => clearTimeout(t);
  }, [wert]);
  return wert && spaeter; // leeren wirkt sofort
}

export default function StellenSeite() {
  useSeitentitel('Stellen');
  const ort = useLocation();
  // Fährt das Panel zur Karte hin zu, zeigt es noch diese Seite, die Adresse ist aber schon eine andere.
  const [search, setSearch] = useState(ort.search);
  if (ort.pathname === '/stellen' && ort.search !== search) setSearch(ort.search);
  const navigation = useNavigationType();
  const kommtZurueck = navigation === 'POP' || (ort.state as { zurueck?: boolean } | null)?.zurueck === true;
  // Aus dem Detail zurück: dieselben Stellen stehen sofort wieder da, danach frischt die Liste still auf.
  const [vorher] = useState(() => (kommtZurueck ? gemerktFuer(search) : null));
  const [, setParams] = useSearchParams();
  const filter = useMemo(() => filterAusAdresse(new URLSearchParams(search)), [search]);
  const suche = useEntprellt(filter.suche);
  const anfrage = { ...filter, suche };
  const initiativ = filter.ansicht === 'initiativ';
  /** Hochzählen lädt Liste und Zahlen neu, ab der ersten Seite. */
  const [fassung, setFassung] = useState(0);
  const neuLaden = () => setFassung((f) => f + 1);
  const liste = useStellenListe(listenfilter(anfrage), !initiativ, fassung, vorher?.geladen ?? null);
  const zahlen = useZahlen(zahlenfilter(anfrage), fassung, vorher?.zahlen ?? null);
  const z = zahlen.daten;
  const { stand } = liste;

  const { zeige } = useToast();
  const weitereId = useId();
  // Die selteneren Filter sind eingeklappt, damit die Liste früh beginnt. Wer sie schon benutzt, sieht sie offen.
  const [weitere, setWeitere] = useState(() => weitereAktiv(filter) > 0);
  const [sucheLaeuft, setSucheLaeuft] = useState(false);
  const [sucheFehler, setSucheFehler] = useState('');
  const nachlader = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(nachlader.current), []);
  const anzahlZeile = useRef<HTMLParagraphElement>(null);

  // Die Scrollposition der Liste setzen wir selbst: der Browser würde sie suchen, bevor die Zeilen stehen. Gilt nur für diesen Eintrag im Verlauf.
  useLayoutEffect(() => {
    history.scrollRestoration = 'manual';
    return () => {
      history.scrollRestoration = 'auto';
    };
  }, []);
  useLayoutEffect(() => {
    const zeile = vorher && document.getElementById(zeilenId(vorher.id));
    if (zeile) window.scrollTo(0, window.scrollY + zeile.getBoundingClientRect().top - vorher.oben);
    else if (kommtZurueck) window.scrollTo(0, 0);
    // nur beim Öffnen der Seite
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // Erst nach dem Rahmen, der den Fokus beim Seitenwechsel auf den Inhalt setzt.
  useEffect(() => {
    if (vorher) document.getElementById(zeilenId(vorher.id))?.focus({ preventScroll: true });
  }, [vorher]);

  const aendern = (teil: Partial<Filter>) => setParams(filterInAdresse({ ...filter, ...teil }), { replace: true });
  const zuruecksetzen = () => setParams(filterInAdresse(mitAnsicht(filterAusAdresse(new URLSearchParams()), filter.ansicht)), { replace: true });
  const adresseVon = (ansicht: Ansicht) => {
    const p = filterInAdresse(mitAnsicht(filter, ansicht)).toString();
    return p ? `/stellen?${p}` : '/stellen';
  };

  function neueZeigen() {
    neuLaden();
    anzahlZeile.current?.focus(); // der Knopf verschwindet
  }

  function oeffnen(id: number, oben: number) {
    if (stand && !liste.veraltet) merken({ adresse: search, geladen: stand, zahlen: z ? { ...z, neu: 0 } : null, id, oben });
  }

  /** «Jetzt suchen»: startet den Lauf aller Quellen. Die Suche läuft sonst von selbst. */
  async function jetztSuchen() {
    setSucheLaeuft(true);
    setSucheFehler('');
    try {
      await laufStarten();
      zeige({ text: 'Die Suche läuft. Neue Stellen erscheinen hier, sobald sie gefunden sind.' });
      clearTimeout(nachlader.current);
      nachlader.current = setTimeout(neuLaden, NACH_SUCHE_MS);
    } catch (e) {
      setSucheFehler(fehlerMeldung(e));
    } finally {
      setSucheLaeuft(false);
    }
  }

  const kopf = (
    <div className="seitenkopf">
      <h1>Stellen</h1>
    </div>
  );

  // Beim ersten Laden betrifft ein Fehler die ganze Seite; später bleiben Reiter und Filter stehen.
  if (liste.fehler && !stand && !z) {
    return (
      <div className="stellen-seite">
        {kopf}
        <FehlerZustand titel="Stellen nicht geladen" fehler={liste.fehler} onNochmals={neuLaden} ganzeSeite />
      </div>
    );
  }
  if (z?.gespeichert === 0 && !z.initiativ && (initiativ || stand?.jobs.length === 0)) {
    return (
      <div className="stellen-seite">
        {kopf}
        <LeerZustand
          titel="Noch keine Stelle gefunden"
          text="Die Suche läuft automatisch zu festen Zeiten. Sobald eine Quelle Stellen findet, erscheinen sie hier."
          aktion={
            <>
              <Button variante="primaer" onClick={() => void jetztSuchen()} disabled={sucheLaeuft}>
                {sucheLaeuft ? 'Suche wird gestartet' : 'Jetzt suchen'}
              </Button>
              {sucheFehler && (
                <p className="stellen-dialogfehler" role="alert">
                  {sucheFehler}
                </p>
              )}
            </>
          }
        />
      </div>
    );
  }

  const unbewertet = filter.ansicht === 'unbewertet';
  const firmenListe = z?.firmen ?? [];

  function leer(): ReactNode {
    const wartend = z ? z.wartet + z.ohne_text : 0;
    const zumReiter = !unbewertet && z && wartend > 0;
    if (!istStandard(filter)) {
      return (
        <LeerZustand
          titel="Keine Stelle passt zu deinen Filtern"
          text={zumReiter ? `Noch nicht bewertet sind ${stellenWort(wartend)}, die zu den übrigen Filtern passen.` : z && `Gespeichert: ${stellenWort(z.gespeichert)}.`}
          aktion={
            <div className="stellen-aktionen">
              <Button onClick={zuruecksetzen}>Filter zurücksetzen</Button>
              {zumReiter && <ButtonLink to={adresseVon('unbewertet')}>Noch nicht bewertete zeigen</ButtonLink>}
            </div>
          }
        />
      );
    }
    if (unbewertet) return <LeerZustand titel="Keine Stelle wartet auf Bewertung" text="Neue Stellen stehen hier, bis sie einen Match haben." />;
    if (zumReiter) {
      return (
        <LeerZustand
          titel="Noch keine Stelle bewertet"
          text={`${wartendText(z)}.`}
          aktion={
            <ButtonLink variante="primaer" to={adresseVon('unbewertet')}>
              Noch nicht bewertete zeigen
            </ButtonLink>
          }
        />
      );
    }
    return (
      <LeerZustand
        titel="Keine offene Stelle"
        text={`${z ? `Gespeichert: ${stellenWort(z.gespeichert)}. ` : ''}Hier stehen nur Stellen, auf die du dich noch nicht beworben hast, ohne Aussortierte und Abgelaufene.`}
      />
    );
  }

  return (
    <div className="stellen-seite">
      {kopf}
      <nav className="stellen-reiter" aria-label="Ansicht der Stellen">
        {REITER.map((r) => (
          <Link key={r.ansicht} to={adresseVon(r.ansicht)} aria-current={r.ansicht === filter.ansicht ? 'page' : undefined}>
            {r.label}
            {z && <span className="stellen-reiter-zahl">{zahl(r.anzahl(z))}</span>}
          </Link>
        ))}
      </nav>

      {initiativ ? (
        <InitiativListe />
      ) : (
        <>
          <form className="stellen-filter karte" role="search" aria-label="Stellen filtern" onSubmit={(e) => e.preventDefault()}>
            <div className={unbewertet ? 'stellen-filter-haupt stellen-filter-ohne-match' : 'stellen-filter-haupt'}>
              <SuchFeld
                label="Suche"
                placeholder="Titel, Firma, Ort oder Inserat"
                value={filter.suche}
                onChange={(q) => aendern({ suche: q })}
                autoComplete="off"
              />
              <Auswahl label="Status" wert={filter.status} optionen={STATUS_OPTIONEN} onChange={(status) => aendern({ status })} />
              {!unbewertet && <Auswahl label="Match" wert={filter.match} optionen={MATCH_OPTIONEN} onChange={(match) => aendern({ match })} />}
              <Button aria-expanded={weitere} aria-controls={weitereId} onClick={() => setWeitere((w) => !w)}>
                {weitere ? 'Weniger Filter' : `Weitere Filter${weitereAktiv(filter) > 0 ? ` (${weitereAktiv(filter)})` : ''}`}
              </Button>
            </div>
            <div id={weitereId} className="stellen-filter-weitere" hidden={!weitere}>
              <Auswahl
                label="Firma"
                wert={filter.firma}
                optionen={[
                  { wert: '', label: 'Alle' },
                  // Die Firma aus der Adresse steht immer zur Wahl, auch solange die Liste der Firmen fehlt.
                  ...(filter.firma && !firmenListe.includes(filter.firma) ? [filter.firma] : []).concat(firmenListe).map((f) => ({ wert: f, label: f })),
                ]}
                onChange={(firma) => aendern({ firma })}
              />
              <Auswahl label="Vermittler" wert={filter.vermittler} optionen={VERMITTLER_OPTIONEN} onChange={(vermittler) => aendern({ vermittler })} />
              <Auswahl label="Pensum" wert={filter.pensum} optionen={PENSUM_OPTIONEN} onChange={(pensum) => aendern({ pensum })} />
              <Auswahl label="Vorbehalt" wert={filter.vorbehalt} optionen={VORBEHALT_OPTIONEN} onChange={(vorbehalt) => aendern({ vorbehalt })} />
              <Auswahl
                label="Sortieren nach"
                wert={filter.sortierung}
                optionen={unbewertet ? SORT_OPTIONEN.filter((o) => o.wert !== 'match') : SORT_OPTIONEN}
                onChange={(sortierung) => aendern({ sortierung })}
              />
              <div className="stellen-haken-gruppe">
                <Haken checked={filter.aussortierte} onChange={(aussortierte) => aendern({ aussortierte })}>
                  Aussortierte zeigen
                </Haken>
                <Haken checked={filter.abgelaufene} onChange={(abgelaufene) => aendern({ abgelaufene })}>
                  Abgelaufene zeigen
                </Haken>
              </div>
            </div>
          </form>

          <VorfilterBlock
            aussortierteZeigen={filter.aussortierte}
            onAussortierteZeigen={(aussortierte) => aendern({ aussortierte })}
            vorbehalt={filter.vorbehalt}
            onVorbehalt={(vorbehalt) => aendern({ vorbehalt })}
          />
          <NeueStellenHinweis anzahl={zahlen.neu} onZeigen={neueZeigen} />
          {unbewertet && z && z.wartet + z.ohne_text > 0 && <p className="stellen-satz">{wartendText(z, filter.aussortierte)}.</p>}

          <div className="stellen-anzahl-zeile">
            <p className="stellen-anzahl" role="status" ref={anzahlZeile} tabIndex={-1}>
              {stand && !liste.fehler && stellenWort(stand.gesamt)}
            </p>
            {!istStandard(filter) && <Button onClick={zuruecksetzen}>Filter zurücksetzen</Button>}
          </div>
          {liste.fehler ? (
            <FehlerZustand titel="Stellen nicht geladen" fehler={liste.fehler} onNochmals={neuLaden} />
          ) : !stand || (stand.jobs.length === 0 && (liste.veraltet || !zahlen.fertig)) ? (
            <Skeleton anzahl={6} />
          ) : stand.jobs.length === 0 ? (
            leer()
          ) : (
            <Liste liste={liste} jobs={stand.jobs} gesamt={stand.gesamt} mehr={stand.mehr} onOeffnen={oeffnen} />
          )}
        </>
      )}
    </div>
  );
}

const zeilenId = (id: number) => `stelle-${id}`;

interface ListeProps {
  liste: Pick<ReturnType<typeof useStellenListe>, 'veraltet' | 'nachladen' | 'mehrLaden'>;
  jobs: readonly Job[];
  gesamt: number;
  mehr: boolean;
  onOeffnen: (id: number, oben: number) => void;
}

/** Die geladenen Stellen. Kurz vor dem Ende lädt sie von selbst nach, der Knopf geht immer. */
function Liste({ liste: { veraltet, nachladen, mehrLaden }, jobs, gesamt, mehr, onOeffnen }: ListeProps) {
  const ende = useRef<HTMLDivElement>(null);
  const { laedt, fehler } = nachladen;

  // Nach einem Fehler lädt nur noch der Knopf.
  const vonSelbst = mehr && !veraltet && !laedt && !fehler;
  useEffect(() => {
    const el = ende.current;
    if (!vonSelbst || !el || typeof IntersectionObserver === 'undefined') return;
    const beobachter = new IntersectionObserver((e) => e.some((x) => x.isIntersecting) && void mehrLaden(), { rootMargin: '600px' });
    beobachter.observe(el);
    return () => beobachter.disconnect();
  }, [vonSelbst, mehrLaden, jobs.length]);

  // Steht der Fokus auf dem Knopf, geht er auf die erste neue Stelle: der Knopf rückt weit nach unten oder verschwindet.
  const anzahl = useRef({ jobs: jobs.length, knopf: false });
  useLayoutEffect(() => {
    const vor = anzahl.current;
    const erste = jobs[vor.jobs];
    const frei = document.activeElement === document.body || ende.current?.contains(document.activeElement);
    if (vor.knopf && erste && frei) document.getElementById(zeilenId(erste.id))?.focus();
    anzahl.current = { jobs: jobs.length, knopf: laedt && (vor.knopf || ende.current?.contains(document.activeElement) === true) };
  });

  return (
    <>
      <ul className={veraltet ? 'stellen-liste stellen-liste-alt' : 'stellen-liste'} aria-busy={veraltet || undefined}>
        {jobs.map((j) => (
          <li key={j.id}>
            <Zeile job={j} onOeffnen={onOeffnen} />
          </li>
        ))}
      </ul>
      <div ref={ende} className="stellen-mehr">
        {mehr && (
          <>
            {fehler && !laedt && (
              <p className="stellen-dialogfehler" role="alert">
                Weitere Stellen nicht geladen. {fehlerMeldung(fehler)}
              </p>
            )}
            <Button aria-disabled={laedt || veraltet || undefined} onClick={() => !veraltet && void mehrLaden()}>
              {laedt ? 'Wird geladen' : fehler ? 'Nochmals versuchen' : 'Mehr laden'}
            </Button>
          </>
        )}
      </div>
      <p className="nur-screenreader" role="status">
        {jobs.length > SEITE && !veraltet && `${zahl(jobs.length)} von ${stellenWort(gesamt)} geladen`}
      </p>
    </>
  );
}

function ohneMatchGrund(j: Job): string {
  if (j.vorfilter === 'aus') return j.vorfilter_grund || 'Aussortiert';
  return textHinweis(j) || 'wartet auf Bewertung';
}

function Zeile({ job: j, onOeffnen }: { job: Job; onOeffnen: ListeProps['onOeffnen'] }) {
  const { search } = useLocation();
  const herkunft = herkunftText((j as MitHerkunft).quellen);
  const angaben = [j.firma, j.ort, pensumText(j)].filter(Boolean).join(', ');
  return (
    <Link
      id={zeilenId(j.id)}
      to={`/stellen/${j.id}`}
      state={{ liste: search }}
      className="stellen-zeile"
      onClick={(e) => onOeffnen(j.id, e.currentTarget.getBoundingClientRect().top)}
    >
      <span className="stellen-zeile-match">
        {j.match === null ? <span className="match-leer">{ohneMatchGrund(j)}</span> : <MatchAnzeige match={j.match} />}
      </span>
      <span className="stellen-zeile-text">
        <span className="stellen-zeile-titel">{j.titel}</span>
        <span className="stellen-zeile-angaben">{angaben || 'Firma und Ort unbekannt'}</span>
        {j.vorfilter === 'vorbehalt' && <Vorbehalt grund={j.vorfilter_grund} />}
      </span>
      <span className="stellen-zeile-marken">
        {j.status !== 'gefunden' && <StatusChip status={j.status} />}
        {/* Ohne Match steht der Hinweis schon links. */}
        {(j.match !== null || j.vorfilter === 'aus') && textHinweis(j) && <span className="chip">{textHinweis(j)}</span>}
        {j.ist_vermittler && <span className="chip">Personalvermittler</span>}
        {j.vorfilter === 'aus' && <span className="chip">Aussortiert</span>}
        {j.abgelaufen && <span className="chip">Abgelaufen</span>}
        <span className="stellen-zeile-datum">Gefunden am {datumCH(j.erstmals_gesehen)}</span>
        {herkunft && <span className="stellen-zeile-datum stellen-zeile-herkunft">{herkunft}</span>}
      </span>
    </Link>
  );
}
