import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react';
import { Feld } from './Felder';

export interface AuswahlOption<T extends string> {
  wert: T;
  label: string;
}

interface AuswahlProps<T extends string> {
  label: string;
  wert: T;
  optionen: readonly AuswahlOption<T>[];
  onChange: (wert: T) => void;
  /** Formularname: dann geht der Wert über ein verstecktes Feld mit. */
  name?: string;
  hinweis?: string;
  fehler?: string;
  disabled?: boolean;
  /** Text, wenn `wert` keiner Option entspricht. */
  platzhalter?: string;
}

const MAX_HOEHE = 288; // px, passt zu max-height in ui.css (18rem)

/**
 * Eigene Auswahlliste nach dem WAI-ARIA-Muster «Select-Only Combobox»: Der Fokus bleibt auf dem Knopf
 * (`role="combobox"`), die Liste (`role="listbox"`) zeigt per `aria-activedescendant` auf den Eintrag.
 * Pfeile, Pos1/Ende, Enter, Leertaste, Escape, Tab und Tippen springen zum Eintrag.
 * Keine native `select`, damit Aussehen und Verhalten überall gleich sind.
 */
export function Auswahl<T extends string>({ label, wert, optionen, onChange, name, hinweis, fehler, disabled, platzhalter = 'Bitte wählen' }: AuswahlProps<T>) {
  const listeId = useId();
  const wurzel = useRef<HTMLDivElement>(null);
  const knopf = useRef<HTMLButtonElement>(null);
  const liste = useRef<HTMLDivElement>(null);
  const puffer = useRef({ text: '', timer: undefined as ReturnType<typeof setTimeout> | undefined });
  const [offen, setOffen] = useState(false);
  const [aktiv, setAktiv] = useState(0);
  const gewaehlt = optionen.findIndex((o) => o.wert === wert);
  const letzte = optionen.length - 1;
  const optionId = (i: number) => `${listeId}-${i}`;

  // Passt die Liste unten nicht hin, aber oben mehr Platz hat: nach oben öffnen (nur per Klasse, kein Inline-Style, CSP).
  useLayoutEffect(() => {
    if (!offen || !knopf.current || !liste.current) return;
    const r = knopf.current.getBoundingClientRect();
    const unten = window.innerHeight - r.bottom;
    const hoehe = Math.min(liste.current.scrollHeight, MAX_HOEHE);
    liste.current.classList.toggle('auswahl-liste-oben', unten < hoehe + 8 && r.top > unten);
  }, [offen]);

  useEffect(() => {
    if (offen) (liste.current?.children[aktiv] as HTMLElement | undefined)?.scrollIntoView?.({ block: 'nearest' });
  }, [offen, aktiv]);

  useEffect(() => {
    if (!offen) return;
    const aussen = (e: PointerEvent) => {
      if (!wurzel.current?.contains(e.target as Node)) setOffen(false);
    };
    document.addEventListener('pointerdown', aussen);
    return () => document.removeEventListener('pointerdown', aussen);
  }, [offen]);

  useEffect(() => () => clearTimeout(puffer.current.timer), []);

  function oeffnen(i = gewaehlt) {
    setAktiv(Math.max(0, Math.min(i, letzte)));
    setOffen(true);
  }

  function waehlen(i: number, fokus = true) {
    const o = optionen[i];
    if (o && o.wert !== wert) onChange(o.wert);
    setOffen(false);
    if (fokus) knopf.current?.focus();
  }

  function tippen(zeichen: string) {
    const p = puffer.current;
    clearTimeout(p.timer);
    p.text += zeichen.toLowerCase();
    p.timer = setTimeout(() => (p.text = ''), 700);
    const start = offen ? aktiv : Math.max(gewaehlt, 0);
    // Derselbe Buchstabe mehrfach springt reihum, verschiedene Buchstaben suchen den Anfang ab dem aktuellen Eintrag.
    const reihum = [...p.text].every((c) => c === p.text[0]);
    const suche = reihum ? p.text[0]! : p.text;
    for (let k = 0; k < optionen.length; k++) {
      const i = (start + (reihum ? 1 : 0) + k) % optionen.length;
      if (optionen[i]?.label.toLowerCase().startsWith(suche)) {
        if (offen) setAktiv(i);
        else oeffnen(i);
        return;
      }
    }
  }

  function taste(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey) return;
    const gehe = (i: number) => {
      e.preventDefault();
      if (offen) setAktiv(Math.max(0, Math.min(i, letzte)));
      else oeffnen(i);
    };
    switch (e.key) {
      case 'ArrowDown':
        return e.altKey ? gehe(aktiv) : gehe(offen ? aktiv + 1 : gewaehlt);
      case 'ArrowUp':
        return gehe(offen ? aktiv - 1 : gewaehlt);
      case 'Home':
        return gehe(0);
      case 'End':
        return gehe(letzte);
      case 'PageDown':
        return gehe(aktiv + 10);
      case 'PageUp':
        return gehe(aktiv - 10);
      case 'Escape':
        if (offen) {
          e.preventDefault();
          e.stopPropagation(); // schliesst nur die Liste, nicht einen Dialog darum
          setOffen(false);
        }
        return;
      case 'Tab':
        if (offen) waehlen(aktiv, false);
        return;
      default:
        if (e.key.length === 1 && e.key !== ' ' && !e.altKey) tippen(e.key);
    }
  }

  return (
    <Feld label={label} hinweis={hinweis} fehler={fehler}>
      {(p) => (
        <div className="auswahl" ref={wurzel}>
          <button
            {...p}
            ref={knopf}
            type="button"
            role="combobox"
            className="auswahl-knopf"
            disabled={disabled}
            aria-haspopup="listbox"
            aria-expanded={offen}
            aria-controls={offen ? listeId : undefined}
            aria-activedescendant={offen ? optionId(aktiv) : undefined}
            onKeyDown={taste}
            onBlur={() => setOffen(false)}
            // Maus: auf/zu. Tastatur (Enter, Leertaste lösen click mit detail 0 aus): öffnen oder den aktiven Eintrag wählen.
            onClick={(e) => {
              knopf.current?.focus(); // Safari fokussiert Knöpfe beim Klick nicht
              if (!offen) oeffnen();
              else if (e.detail === 0) waehlen(aktiv);
              else setOffen(false);
            }}
          >
            <span className={gewaehlt < 0 ? 'auswahl-text auswahl-platzhalter' : 'auswahl-text'}>
              {optionen[gewaehlt]?.label ?? platzhalter}
            </span>
            <svg className="auswahl-pfeil" viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="m5 8 5 5 5-5" />
            </svg>
          </button>
          {name && <input type="hidden" name={name} value={wert} />}
          {offen && (
            <div
              ref={liste}
              id={listeId}
              role="listbox"
              aria-label={label}
              className="auswahl-liste"
              onMouseDown={(e) => e.preventDefault()} // der Fokus bleibt auf dem Knopf
            >
              {optionen.map((o, i) => (
                <div
                  key={o.wert}
                  id={optionId(i)}
                  role="option"
                  aria-selected={i === gewaehlt}
                  data-aktiv={i === aktiv ? '' : undefined}
                  className="auswahl-option"
                  onClick={() => waehlen(i)}
                  onMouseMove={() => i !== aktiv && setAktiv(i)}
                >
                  <span>{o.label}</span>
                  {i === gewaehlt && (
                    <svg viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="m4.5 10.5 3.5 3.5 7.5-8" />
                    </svg>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </Feld>
  );
}
