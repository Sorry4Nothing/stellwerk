// Felder und Listen, die über einen Pfad auf den Entwurf einer Datei zeigen.
import { createContext, useContext, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Button, TextBereich, TextFeld, useToast } from '../../ui';
import { lesen, schluessel, type Pfad } from './logik';

interface Kontext {
  wert: unknown;
  /** `struktur`: Einträge verschieben sich, darum gelten die Fehler dieser Liste nicht mehr. */
  aendern: (pfad: Pfad, tun: (alt: unknown) => unknown, struktur?: boolean) => void;
  fehler: ReadonlyMap<string, string>;
  gesperrt: boolean;
  /** Aufgeklappter Eintrag je Liste, höchstens einer. */
  offen: Readonly<Record<string, number | null>>;
  oeffnen: (liste: string, i: number | null) => void;
  /** Zählt hoch, wenn der Entwurf durch einen anderen Stand ersetzt ist: ein altes «Rückgängig» gilt dann nicht mehr. */
  epoche: RefObject<number>;
  /** Führt etwas aus, sobald nicht mehr gespeichert wird. */
  wennFrei: (tun: () => void) => void;
}

const FormularKontext = createContext<Kontext | null>(null);
export const FormularProvider = FormularKontext.Provider;

function useFormular(): Kontext {
  const k = useContext(FormularKontext);
  if (!k) throw new Error('Feld ausserhalb von FormularProvider');
  return k;
}

interface EingabeProps {
  pfad: Pfad;
  label: string;
  labelVersteckt?: boolean;
  hinweis?: string;
  /** Mehrzeilig mit so vielen Zeilen */
  zeilen?: number;
}

export function Eingabe({ pfad, label, labelVersteckt, hinweis, zeilen }: EingabeProps) {
  const { wert, aendern, fehler, gesperrt } = useFormular();
  const name = schluessel(pfad);
  const p = {
    name,
    label,
    labelVersteckt,
    hinweis,
    fehler: fehler.get(name),
    value: (lesen(wert, pfad) as string | undefined) ?? '',
    readOnly: gesperrt,
    autoComplete: 'off',
    onChange: (e: { target: { value: string } }) => aendern(pfad, () => e.target.value),
  };
  return zeilen ? <TextBereich {...p} rows={zeilen} /> : <TextFeld {...p} type="text" />;
}

/** Ganze Zahl ab 1. Solange die Eingabe keine ist, steht im Entwurf 0, und das nimmt der Server nicht an. */
export function ZahlEingabe({ pfad, label, hinweis }: { pfad: Pfad; label: string; hinweis?: string }) {
  const { wert, aendern, fehler, gesperrt } = useFormular();
  const name = schluessel(pfad);
  const zahl = (lesen(wert, pfad) as number | undefined) ?? 0;
  const [text, setText] = useState(String(zahl));
  return (
    <TextFeld
      name={name}
      label={label}
      hinweis={hinweis}
      type="text"
      inputMode="numeric"
      autoComplete="off"
      maxLength={4}
      value={text}
      readOnly={gesperrt}
      fehler={zahl < 1 ? 'Schreib eine ganze Zahl ab 1.' : fehler.get(name)}
      onChange={(e) => {
        setText(e.target.value);
        aendern(pfad, () => (/^\d{1,4}$/.test(e.target.value.trim()) ? Number(e.target.value) : 0));
      }}
    />
  );
}

interface ListeProps<T> {
  pfad: Pfad;
  titel: string;
  /** «Station»: für Knöpfe und Namen */
  einzahl: string;
  hinweis?: string;
  neu: T;
  /** Überschrift und zweite Zeile des zugeklappten Eintrags. Ohne steht jeder Eintrag offen da (kurze Einträge). */
  kopf?: (e: T) => { titel: string; unter?: string };
  children: (pfad: Pfad, eintrag: T, nr: number) => ReactNode;
  /** Überschrift: 2 direkt auf der Seite, 3 in einem Abschnitt, 4 in einem Eintrag */
  ebene?: 2 | 3 | 4;
}

export function Liste<T>({ pfad, titel, einzahl, hinweis, neu, kopf, children, ebene = 3 }: ListeProps<T>) {
  const { wert, aendern, fehler, gesperrt, offen, oeffnen, epoche, wennFrei } = useFormular();
  const { zeige } = useToast();
  const [ansage, setAnsage] = useState('');
  const wurzel = useRef<HTMLElement>(null);
  /** Wohin der Fokus nach dem nächsten Zeichnen geht: der Knopf, der eben gedrückt war, ist oft weg oder woanders. */
  const ziel = useRef<string | null>(null);
  const liste = schluessel(pfad);
  const eintraege = (lesen(wert, pfad) as T[] | null | undefined) ?? [];
  const letzter = eintraege.length - 1;
  const auf = offen[liste] ?? null;
  const nameVon = (e: T, i: number) => (kopf && kopf(e).titel) || `${einzahl} ${i + 1}`;
  const Titel = `h${ebene}` as const;

  useEffect(() => {
    if (!ziel.current) return;
    wurzel.current?.querySelector<HTMLElement>(ziel.current)?.focus();
    ziel.current = null;
  });

  const listeAendern = (tun: (l: T[]) => T[]) => aendern(pfad, (l) => tun((l as T[] | null) ?? []), true);

  function verschieben(i: number, nach: number) {
    const e = eintraege[i]!;
    listeAendern((l) => {
      const n = [...l];
      n.splice(nach, 0, ...n.splice(i, 1));
      return n;
    });
    if (auf === i) oeffnen(liste, nach);
    else if (auf === nach) oeffnen(liste, i);
    // Am Rand ist der gedrückte Knopf gesperrt: dann zum anderen.
    const hoch = nach < i ? nach > 0 : nach === letzter;
    ziel.current = `[data-ziel="${hoch ? 'hoch' : 'runter'}-${nach}"]`;
    setAnsage(`${nameVon(e, i)}: jetzt an Stelle ${nach + 1} von ${eintraege.length}.`);
  }

  function loeschen(i: number) {
    const e = eintraege[i]!;
    const damals = epoche.current;
    listeAendern((l) => l.filter((_, k) => k !== i));
    if (auf !== null) oeffnen(liste, auf === i ? null : auf > i ? auf - 1 : auf);
    ziel.current = letzter > 0 ? `[data-ziel="weg-${Math.min(i, letzter - 1)}"]` : '[data-ziel="neu"]';
    zeige({
      text: `${nameVon(e, i)} gelöscht.`,
      aktion: {
        label: 'Rückgängig',
        onClick: () =>
          wennFrei(() => {
            if (epoche.current !== damals) return;
            // shortcut: eine Zeile kehrt an ihren alten Platz zurück; wurde ihre Gruppe inzwischen verschoben, landet sie in der Gruppe, die jetzt dort steht. Eigene ids je Eintrag, falls das stört.
            listeAendern((l) => [...l.slice(0, i), e, ...l.slice(i)]);
            oeffnen(liste, null);
            ziel.current = `[data-ziel="weg-${i}"]`;
          }),
      },
    });
  }

  function hinzufuegen() {
    const i = eintraege.length;
    listeAendern((l) => [...l, neu]);
    if (kopf) oeffnen(liste, i);
    ziel.current = `[data-eintrag="${i}"] :is(input, textarea)`;
  }

  return (
    <section className="an-liste" ref={wurzel} aria-label={titel}>
      <Titel>{titel}</Titel>
      {hinweis && <p className="an-leise">{hinweis}</p>}
      {fehler.get(liste) && <p className="feld-fehler">{fehler.get(liste)}</p>}
      <p className="nur-screenreader" role="status">
        {ansage}
      </p>
      {eintraege.length === 0 && <p className="an-leise">Noch nichts eingetragen.</p>}
      <ol className="an-eintraege">
        {eintraege.map((e, i) => {
          const name = nameVon(e, i);
          const zeigt = !kopf || auf === i;
          const k = kopf?.(e);
          const hatFehler = [...fehler.keys()].some((f) => f.startsWith(`${liste}[${i}]`));
          return (
            // Einträge haben keine id. Alle Felder sind gesteuert, darum genügt die Stelle als Schlüssel.
            <li key={i} data-eintrag={i} className={kopf ? 'an-eintrag' : 'an-eintrag an-eintrag-flach'}>
              {k && (
                <button type="button" className="an-kopf" aria-expanded={zeigt} onClick={() => oeffnen(liste, zeigt ? null : i)}>
                  <svg viewBox="0 0 12 12" aria-hidden="true">
                    <path d="m4 2 4 4-4 4" />
                  </svg>
                  <span>
                    <span className="an-kopf-titel">{k.titel || `${einzahl} ${i + 1}, ohne Titel`}</span>
                    {k.unter && <span className="an-leise">{k.unter}</span>}
                    {hatFehler && !zeigt && <span className="feld-fehler">Hier stimmt etwas noch nicht</span>}
                  </span>
                </button>
              )}
              {!kopf && (
                <div className="an-felder" role="group" aria-label={`${einzahl} ${i + 1}`}>
                  {children([...pfad, i], e, i + 1)}
                </div>
              )}
              <div className="an-knoepfe">
                <Zeichen ziel={`hoch-${i}`} label={`${name} nach oben`} d="M6 10V2M2.5 5.5 6 2l3.5 3.5" disabled={gesperrt || i === 0} onClick={() => verschieben(i, i - 1)} />
                <Zeichen ziel={`runter-${i}`} label={`${name} nach unten`} d="M6 2v8M2.5 6.5 6 10l3.5-3.5" disabled={gesperrt || i === letzter} onClick={() => verschieben(i, i + 1)} />
                <Zeichen ziel={`weg-${i}`} label={`${name} löschen`} d="m2.5 2.5 7 7M9.5 2.5l-7 7" disabled={gesperrt} onClick={() => loeschen(i)} />
              </div>
              {kopf && zeigt && <div className="an-felder an-felder-auf">{children([...pfad, i], e, i + 1)}</div>}
            </li>
          );
        })}
      </ol>
      <Button data-ziel="neu" onClick={hinzufuegen} disabled={gesperrt}>
        {einzahl} hinzufügen
      </Button>
    </section>
  );
}

function Zeichen({ ziel, label, d, disabled, onClick }: { ziel: string; label: string; d: string; disabled: boolean; onClick: () => void }) {
  return (
    <button type="button" className="an-zeichen" data-ziel={ziel} aria-label={label} title={label} disabled={disabled} onClick={onClick}>
      <svg viewBox="0 0 12 12" aria-hidden="true">
        <path d={d} />
      </svg>
    </button>
  );
}
