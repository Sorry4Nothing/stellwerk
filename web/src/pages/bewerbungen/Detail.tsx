import { useEffect, useId, useLayoutEffect, useRef } from 'react';
import { Link } from 'react-router';
import { DAUER, KURVE_AUS, abbrechen, animiere, fertig } from '../../bewegung';
import { jobLesen, useApi, type Bewerbung, type Status, type Verlauf, type VersandKurz } from '../../api';
import {
  Button,
  Auswahl,
  ButtonLink,
  FehlerZustand,
  Skeleton,
  STATUS_NAMEN,
  VERSAND_NAMEN,
  VersandAnzeige,
  datumCH,
  datumZeitCH,
  schweizerZeitText,
  zeitCH,
} from '../../ui';
import { formularHost } from '../versand/formularLogik';
import { kannVonHand } from '../nachweis/logik';
import { NACHFASS_TAGE, SCHRITTE, SPALTEN, SPALTEN_NAMEN, firmaOderTitel, nachfassenTage, offenerVersand, tagMonat, tagMonatLang, wochentagLang } from './logik';

interface Props {
  b: Bewerbung;
  jetzt: Date;
  /** Zählt hoch, wenn sich die Stelle geändert hat: lädt den Verlauf neu. */
  version: number;
  onSchliessen: () => void;
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
  /** Selbst verschickt, mit Datum und Weg. Fehlt, solange der Nachweis ausgeschaltet ist. */
  onVonHand?: (b: Bewerbung) => void;
}

interface Hinweis {
  ton: 'akzent' | 'blau' | 'gruen' | 'still';
  titel: string;
  text: string;
}

function versandHinweis(v: VersandKurz): Hinweis {
  const titel = VERSAND_NAMEN[v.stand];
  switch (v.stand) {
    case 'entwurf':
      return { ton: 'akzent', titel, text: v.grund || 'Das Dossier ist da, aber noch nicht geprüft.' };
    case 'frage_offen':
      return { ton: 'akzent', titel, text: v.grund || 'Eine Angabe fehlt.' };
    case 'bereit':
      return { ton: 'akzent', titel, text: v.grund || 'Alles ist geprüft und wartet auf deine Freigabe.' };
    case 'geplant':
      return { ton: 'blau', titel, text: `Geht am ${schweizerZeitText(v.zeitpunkt)} raus. Du kannst es noch ändern oder abbrechen.` };
    case 'laeuft':
      return { ton: 'blau', titel, text: v.grund || 'Die Bewerbung ist gerade unterwegs.' };
    case 'verschickt':
      return { ton: 'gruen', titel, text: `Am ${schweizerZeitText(v.verschickt_am)}.` };
    case 'von_hand':
      return { ton: 'akzent', titel, text: v.grund || 'Bewirb dich hier selbst auf der Seite der Firma.' };
    case 'fehlgeschlagen':
      return { ton: 'akzent', titel, text: v.grund || 'Die Bewerbung ist nicht rausgegangen.' };
    case 'unklar':
      return { ton: 'akzent', titel, text: v.grund || (formularHost(v.empfaenger) ? 'Es ist nicht sicher, ob das Formular bei der Firma ankam. Sieh dir beim Versand die Belege an.' : 'Es ist nicht sicher, ob die Mail raus ist. Schau im Ordner «Gesendet» nach.') };
    case 'verpasst':
      return { ton: 'akzent', titel, text: v.grund || 'Zur geplanten Zeit ging nichts raus.' };
  }
}

function hinweis(b: Bewerbung, jetzt: Date): Hinweis {
  switch (b.status) {
    case 'gefunden':
      return { ton: 'still', titel: 'Dossier-Text liegt vor', text: 'Word und PDF sind noch nicht erzeugt. Markiere es als bereit, sobald das Dossier fertig ist.' };
    case 'dossier_bereit':
      return { ton: 'akzent', titel: 'Dossier abschicken', text: 'Das Dossier liegt bereit. Schick es selbst ab und markiere es danach als beworben.' };
    case 'beworben': {
      const tage = nachfassenTage(b, jetzt);
      if (tage !== null) {
        return { ton: 'akzent', titel: 'Nachfassen', text: `Seit ${tage} Tagen keine Antwort. Ein kurzes Mail genügt.` };
      }
      const frist = b.beworben_am ? new Date(new Date(b.beworben_am).getTime() + NACHFASS_TAGE * 86_400_000) : null;
      return {
        ton: 'blau',
        titel: 'Auf Antwort warten',
        text: frist ? `Am ${tagMonatLang(frist)} erscheint hier der Hinweis zum Nachfassen.` : 'Es ist noch keine Antwort da.',
      };
    }
    case 'antwort':
      return { ton: 'blau', titel: 'Antwort erhalten', text: `Am ${datumCH(b.antwort_am)}. Markiere, wie es weitergeht.` };
    case 'gespraech': {
      if (!b.gespraech_am) return { ton: 'gruen', titel: 'Gespräch', text: 'Der Termin folgt, sobald er bekannt ist.' };
      const d = new Date(b.gespraech_am);
      return {
        ton: 'gruen',
        titel: `Gespräch am ${tagMonatLang(d)}`,
        text: `${wochentagLang(d)}, ${zeitCH(d)} Uhr${b.gespraech_ort ? `, ${b.gespraech_ort}` : ''}.`,
      };
    }
    case 'zusage':
      return { ton: 'gruen', titel: 'Zusage, gratuliere', text: 'Den Starttermin klärst du mit der Firma.' };
    default:
      return { ton: 'still', titel: 'Abgeschlossen: Absage', text: 'Die Stelle bleibt im Verlauf.' };
  }
}

function verlaufText(v: Verlauf): string {
  if (!v.von) return v.notiz || 'Stelle gefunden';
  if (v.von === v.nach) return `Neu bewertet: ${v.notiz}`; // Neubewertung vor der Bewerbung, kein Statuswechsel
  const name = STATUS_NAMEN[v.nach as Status] ?? v.nach;
  return v.notiz ? `${name}: ${v.notiz}` : name;
}

/** Seitenpanel mit Hinweis, nächsten Schritten, Verlauf. Nicht modal: die Tafel dahinter bleibt erreichbar. */
export function Detail({ b, jetzt, version, onSchliessen, onVerschieben, onVonHand }: Props) {
  const titelId = useId();
  const panel = useRef<HTMLElement>(null);
  const stand = useApi((signal) => jobLesen(b.id, { signal }), [b.id, version]);
  const versand = offenerVersand(b);
  const h = versand ? versandHinweis(versand) : hinweis(b, jetzt);
  const schritte = SCHRITTE[b.status] ?? [];
  const schleier = useRef<HTMLDivElement>(null);
  const vorher = useRef<HTMLElement | null>(null);
  const laufend = useRef<(Animation | null)[]>([]);
  const zu = useRef(false);
  const da = useRef(true);
  const aktuell = (el: Element | null, eigenschaft: 'transform' | 'opacity') => (el ? getComputedStyle(el)[eigenschaft] : undefined);

  // Öffnen: das Panel fährt von rechts herein, der Rest dunkelt ab, die Inhalte kommen gestaffelt nach.
  useLayoutEffect(() => {
    const el = panel.current;
    if (!el) return;
    laufend.current = [
      animiere(el, [{ transform: 'translateX(100%)' }, { transform: 'none' }], DAUER.einblenden),
      animiere(schleier.current!, [{ opacity: 0 }, { opacity: 1 }], 400),
      ...[...el.children].map((k, i) =>
        animiere(k, [{ opacity: 0, transform: 'translateY(14px)' }, { opacity: 1, transform: 'none' }], DAUER.einblenden, { delay: 120 + i * 45, fill: 'backwards' }),
      ),
    ];
    return () => laufend.current.forEach(abbrechen);
  }, []);

  // Schliessen: Fokus und Sperre gelten sofort, erst danach fährt das Panel weg (Austrittskurve). Auch mitten im Öffnen.
  function beenden() {
    const el = panel.current;
    if (zu.current || !el) return;
    zu.current = true;
    if (vorher.current?.isConnected) vorher.current.focus({ preventScroll: true });
    el.setAttribute('inert', '');
    const von = { transform: aktuell(el, 'transform'), opacity: aktuell(schleier.current, 'opacity') };
    laufend.current.forEach(abbrechen);
    const aus = { easing: KURVE_AUS, fill: 'forwards' } as const;
    const a = animiere(el, [{ transform: von.transform ?? 'none' }, { transform: 'translateX(100%)' }], DAUER.schliessen, aus);
    const b = animiere(schleier.current!, [{ opacity: von.opacity ?? 1 }, { opacity: 0 }], DAUER.schliessen, aus);
    laufend.current = [a, b];
    if (!a) return onSchliessen(); // ohne Bewegung (reduziert, Tests) sofort zu
    void fertig(a).then(() => {
      if (da.current) onSchliessen();
    });
  }
  const schliessen = useRef(beenden);
  useEffect(() => {
    schliessen.current = beenden;
  });

  useEffect(() => {
    da.current = true;
    vorher.current = document.activeElement as HTMLElement | null;
    panel.current?.focus({ preventScroll: true });
    function taste(e: KeyboardEvent) {
      if (e.key === 'Escape') schliessen.current();
    }
    document.addEventListener('keydown', taste);
    return () => {
      da.current = false;
      document.removeEventListener('keydown', taste);
      if (!zu.current && vorher.current?.isConnected) vorher.current.focus();
    };
  }, []);

  // Verschwindet der gedrückte Knopf mit dem neuen Status, bleibt der Fokus im Panel statt auf der Seite.
  useEffect(() => {
    if (!zu.current && document.activeElement === document.body) panel.current?.focus();
  }, [b.status]);

  return (
    <>
      <div ref={schleier} className="bw-schleier" aria-hidden="true" onClick={beenden} />
      <aside ref={panel} className="bw-detail" aria-labelledby={titelId} tabIndex={-1}>
        <header className="bw-detail-kopf">
          <div>
            <h2 id={titelId}>{b.titel}</h2>
            <p className="bw-firma">{firmaOderTitel(b)}</p>
          </div>
          <button type="button" className="bw-zu" onClick={beenden} aria-label="Details schliessen">
            <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" focusable="false">
              <path d="M3 3l10 10M13 3L3 13" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
          </button>
        </header>

        <section className={`bw-box bw-box-${h.ton}`} aria-label="Nächster Schritt">
          <h3>{h.titel}</h3>
          <p>{h.text}</p>
          {versand ? (
            <ButtonLink to={`/bewerbungen/${b.id}/versand`} className="bw-box-knopf">
              Versand ansehen
            </ButtonLink>
          ) : schritte[0] ? (
            <Button className="bw-box-knopf" onClick={() => onVerschieben(b, schritte[0]!.ziel)}>
              {schritte[0].label}
            </Button>
          ) : (
            <Button className="bw-box-knopf" onClick={beenden}>
              Schliessen
            </Button>
          )}
        </section>

        {b.versand && !versand && (
          <section aria-labelledby={`${titelId}-versand`}>
            <h3 id={`${titelId}-versand`}>Versand</h3>
            <VersandAnzeige versand={b.versand} />
            {b.versand.grund && <p>{b.versand.grund}</p>}
            <p>
              <Link to={`/bewerbungen/${b.id}/versand`}>Versand ansehen</Link>
            </p>
          </section>
        )}

        <section aria-labelledby={`${titelId}-verlauf`}>
          <h3 id={`${titelId}-verlauf`}>Verlauf</h3>
          {stand.zustand === 'laden' && <Skeleton anzahl={2} />}
          {stand.zustand === 'fehler' && <FehlerZustand titel="Verlauf nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />}
          {stand.zustand === 'fertig' && (
            <ol className="bw-verlauf">
              {stand.daten.verlauf.map((v) => (
                <li key={v.id}>
                  <time dateTime={v.zeit} title={datumZeitCH(v.zeit)}>
                    {tagMonat(new Date(v.zeit))}
                  </time>
                  <span>{verlaufText(v)}</span>
                </li>
              ))}
            </ol>
          )}
        </section>

        {stand.zustand === 'fertig' && stand.daten.notizen && (
          <section aria-labelledby={`${titelId}-notizen`}>
            <h3 id={`${titelId}-notizen`}>Notizen</h3>
            <p className="bw-notizen">{stand.daten.notizen}</p>
          </section>
        )}

        <div className="bw-detail-aktionen">
          <ButtonLink to={`/stellen/${b.id}`}>Zur Stelle</ButtonLink>
          {onVonHand && kannVonHand(b) && <Button onClick={() => onVonHand(b)}>Selbst verschickt eintragen</Button>}
          {schritte.slice(versand ? 0 : 1).map((s) => (
            <Button key={s.ziel} onClick={() => onVerschieben(b, s.ziel)}>
              {s.label}
            </Button>
          ))}
        </div>

        <Auswahl
          label="Status ändern"
          wert={b.status}
          optionen={SPALTEN.map((s) => ({ wert: s, label: SPALTEN_NAMEN[s] }))}
          onChange={(s) => onVerschieben(b, s)}
        />
      </aside>
    </>
  );
}
