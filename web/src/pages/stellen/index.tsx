import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useSearchParams } from 'react-router';
import { jobsListe, laufStarten, useApi, useNeueStellen, type Job } from '../../api';
import {
  Auswahl,
  Button,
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
} from '../../ui';
import {
  filterAusAdresse,
  filterInAdresse,
  filtern,
  firmen,
  istStandard,
  pensumText,
  type Filter,
  type MatchFilter,
  type PensumFilter,
  type Sortierung,
  type StatusFilter,
  type VermittlerFilter,
  type VorbehaltFilter,
} from './filter';
import { VorfilterBlock } from './VorfilterBlock';
import './stellen.css';

/** So viele Stellen holt die Liste auf einmal (Obergrenze der API). */
const LIMIT = 500;
/** Wie oft die Liste still nachlädt; neue Stellen werden nur gemeldet, nicht eingefügt. */
const NACHLADEN_MS = 60_000;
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
  { wert: 'ohne', label: 'noch nicht bewertet' },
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

export default function StellenSeite() {
  useSeitentitel('Stellen');
  const stand = useApi((signal) => jobsListe({ limit: LIMIT, sortierung: 'neu' }, { signal }), [], { intervallMs: NACHLADEN_MS });
  const [params, setParams] = useSearchParams();
  const filter = useMemo(() => filterAusAdresse(params), [params]);
  const { zeige } = useToast();
  const weitereId = useId();
  // Die selteneren Filter sind eingeklappt, damit die Liste früh beginnt. Wer sie schon benutzt, sieht sie offen.
  const [weitere, setWeitere] = useState(() => weitereAktiv(filter) > 0);
  const [sucheLaeuft, setSucheLaeuft] = useState(false);
  const [sucheFehler, setSucheFehler] = useState('');
  const nachlader = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(nachlader.current), []);

  const geladen = stand.zustand === 'fertig' ? stand.daten : undefined;
  const { bekannte: alle, neu, zeigen: neueZeigen } = useNeueStellen(geladen);
  const treffer = useMemo(() => (geladen ? filtern(alle, filter) : []), [geladen, alle, filter]);
  const firmenListe = useMemo(() => (geladen ? firmen(alle) : []), [geladen, alle]);

  const aendern = (teil: Partial<Filter>) => setParams(filterInAdresse({ ...filter, ...teil }), { replace: true });
  const zuruecksetzen = () => setParams(new URLSearchParams(), { replace: true });

  /** «Jetzt suchen»: startet den Lauf aller Quellen. Die Suche läuft sonst von selbst. */
  async function jetztSuchen() {
    setSucheLaeuft(true);
    setSucheFehler('');
    try {
      await laufStarten();
      zeige({ text: 'Die Suche läuft. Neue Stellen erscheinen hier, sobald sie gefunden sind.' });
      clearTimeout(nachlader.current);
      nachlader.current = setTimeout(stand.neuLaden, NACH_SUCHE_MS);
    } catch (e) {
      setSucheFehler(fehlerMeldung(e));
    } finally {
      setSucheLaeuft(false);
    }
  }

  return (
    <div className="stellen-seite">
      <div className="seitenkopf">
        <h1>Stellen</h1>
      </div>

      {stand.zustand === 'laden' && <Skeleton anzahl={6} />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Stellen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />
      )}
      {geladen && <NeueStellenHinweis anzahl={neu.length} onZeigen={neueZeigen} />}
      {geladen && alle.length === 0 && neu.length === 0 && (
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
      )}
      {geladen && alle.length > 0 && (
        <>
          <form className="stellen-filter karte" role="search" aria-label="Stellen filtern" onSubmit={(e) => e.preventDefault()}>
            <div className="stellen-filter-haupt">
              <SuchFeld
                label="Suche"
                placeholder="Titel, Firma, Ort oder Inserat"
                value={filter.suche}
                onChange={(suche) => aendern({ suche })}
                autoComplete="off"
              />
              <Auswahl label="Status" wert={filter.status} optionen={STATUS_OPTIONEN} onChange={(status) => aendern({ status })} />
              <Auswahl label="Match" wert={filter.match} optionen={MATCH_OPTIONEN} onChange={(match) => aendern({ match })} />
              <Button aria-expanded={weitere} aria-controls={weitereId} onClick={() => setWeitere((w) => !w)}>
                {weitere ? 'Weniger Filter' : `Weitere Filter${weitereAktiv(filter) > 0 ? ` (${weitereAktiv(filter)})` : ''}`}
              </Button>
            </div>
            <div id={weitereId} className="stellen-filter-weitere" hidden={!weitere}>
              <Auswahl
                label="Firma"
                wert={filter.firma}
                optionen={[{ wert: '', label: 'Alle' }, ...firmenListe.map((f) => ({ wert: f, label: f }))]}
                onChange={(firma) => aendern({ firma })}
              />
              <Auswahl label="Vermittler" wert={filter.vermittler} optionen={VERMITTLER_OPTIONEN} onChange={(vermittler) => aendern({ vermittler })} />
              <Auswahl label="Pensum" wert={filter.pensum} optionen={PENSUM_OPTIONEN} onChange={(pensum) => aendern({ pensum })} />
              <Auswahl label="Vorbehalt" wert={filter.vorbehalt} optionen={VORBEHALT_OPTIONEN} onChange={(vorbehalt) => aendern({ vorbehalt })} />
              <Auswahl label="Sortieren nach" wert={filter.sortierung} optionen={SORT_OPTIONEN} onChange={(sortierung) => aendern({ sortierung })} />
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

          <div className="stellen-anzahl-zeile">
            <p className="stellen-anzahl" role="status">
              {treffer.length} von {alle.length} {alle.length === 1 ? 'Stelle' : 'Stellen'}
              {alle.length >= LIMIT && ` (die neuesten ${LIMIT}, mehr lädt die Liste nicht)`}
            </p>
            {!istStandard(filter) && <Button onClick={zuruecksetzen}>Filter zurücksetzen</Button>}
          </div>
          {treffer.length === 0 ? (
            <LeerZustand
              titel="Keine Stelle passt zu deinen Filtern"
              text={`${alle.length} ${alle.length === 1 ? 'Stelle ist' : 'Stellen sind'} gespeichert, aber durch die Filter ausgeblendet.`}
              aktion={<Button onClick={zuruecksetzen}>Filter zurücksetzen</Button>}
            />
          ) : (
            <ul className="stellen-liste">
              {treffer.map((j) => (
                <li key={j.id}>
                  <Zeile job={j} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

function Zeile({ job: j }: { job: Job }) {
  const { search } = useLocation();
  const angaben = [j.firma, j.ort, pensumText(j)].filter(Boolean).join(', ');
  return (
    <Link to={`/stellen/${j.id}`} state={{ liste: search }} className="stellen-zeile">
      <span className="stellen-zeile-match">
        <MatchAnzeige match={j.match} />
      </span>
      <span className="stellen-zeile-text">
        <span className="stellen-zeile-titel">{j.titel}</span>
        <span className="stellen-zeile-angaben">{angaben || 'Firma und Ort unbekannt'}</span>
        {j.vorfilter === 'vorbehalt' && <Vorbehalt grund={j.vorfilter_grund} />}
      </span>
      <span className="stellen-zeile-marken">
        {j.status !== 'gefunden' && <StatusChip status={j.status} />}
        {j.ist_vermittler && <span className="chip">Vermittler</span>}
        {j.vorfilter === 'aus' && <span className="chip">Aussortiert</span>}
        {j.abgelaufen && <span className="chip">Abgelaufen</span>}
        <span className="stellen-zeile-datum">Gefunden am {datumCH(j.erstmals_gesehen)}</span>
      </span>
    </Link>
  );
}
