import { useEffect, useId, useRef } from 'react';
import { jobLesen, useApi, type Bewerbung, type Status, type Verlauf } from '../../api';
import {
  Button,
  Auswahl,
  ButtonLink,
  FehlerZustand,
  Skeleton,
  STATUS_NAMEN,
  datumCH,
  datumZeitCH,
  zeitCH,
} from '../../ui';
import { NACHFASS_TAGE, SCHRITTE, SPALTEN, SPALTEN_NAMEN, firmaOderTitel, nachfassenTage, tagMonat, tagMonatLang, wochentagLang } from './logik';

interface Props {
  b: Bewerbung;
  jetzt: Date;
  /** Zählt hoch, wenn sich die Stelle geändert hat: lädt den Verlauf neu. */
  version: number;
  onSchliessen: () => void;
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
}

interface Hinweis {
  ton: 'akzent' | 'blau' | 'gruen' | 'still';
  titel: string;
  text: string;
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
  const name = STATUS_NAMEN[v.nach as Status] ?? v.nach;
  return v.notiz ? `${name}: ${v.notiz}` : name;
}

/** Seitenpanel mit Hinweis, nächsten Schritten, Verlauf. Nicht modal: die Tafel dahinter bleibt erreichbar. */
export function Detail({ b, jetzt, version, onSchliessen, onVerschieben }: Props) {
  const titelId = useId();
  const panel = useRef<HTMLElement>(null);
  const stand = useApi((signal) => jobLesen(b.id, { signal }), [b.id, version]);
  const h = hinweis(b, jetzt);
  const schritte = SCHRITTE[b.status] ?? [];
  const schliessen = useRef(onSchliessen);
  useEffect(() => {
    schliessen.current = onSchliessen;
  });

  useEffect(() => {
    const vorher = document.activeElement as HTMLElement | null;
    panel.current?.focus();
    function taste(e: KeyboardEvent) {
      if (e.key === 'Escape') schliessen.current();
    }
    document.addEventListener('keydown', taste);
    return () => {
      document.removeEventListener('keydown', taste);
      if (vorher?.isConnected) vorher.focus();
    };
  }, []);

  // Verschwindet der gedrückte Knopf mit dem neuen Status, bleibt der Fokus im Panel statt auf der Seite.
  useEffect(() => {
    if (document.activeElement === document.body) panel.current?.focus();
  }, [b.status]);

  return (
    <>
      <div className="bw-schleier" aria-hidden="true" onClick={onSchliessen} />
      <aside ref={panel} className="bw-detail" aria-labelledby={titelId} tabIndex={-1}>
        <header className="bw-detail-kopf">
          <div>
            <h2 id={titelId}>{b.titel}</h2>
            <p className="bw-firma">{firmaOderTitel(b)}</p>
          </div>
          <button type="button" className="bw-zu" onClick={onSchliessen} aria-label="Details schliessen">
            <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" focusable="false">
              <path d="M3 3l10 10M13 3L3 13" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
          </button>
        </header>

        <section className={`bw-box bw-box-${h.ton}`} aria-label="Nächster Schritt">
          <h3>{h.titel}</h3>
          <p>{h.text}</p>
          {schritte[0] ? (
            <Button className="bw-box-knopf" onClick={() => onVerschieben(b, schritte[0]!.ziel)}>
              {schritte[0].label}
            </Button>
          ) : (
            <Button className="bw-box-knopf" onClick={onSchliessen}>
              Schliessen
            </Button>
          )}
        </section>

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
          {schritte.slice(1).map((s) => (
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
