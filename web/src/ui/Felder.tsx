import { useId, useRef, type ComponentProps, type ReactNode } from 'react';

interface FeldProps {
  label: string;
  /** Label nur für Bildschirmleser, wenn die Umgebung das Feld schon erklärt. */
  labelVersteckt?: boolean;
  fehler?: string;
  hinweis?: string;
  /** Bekommt id und aria-Attribute für das Eingabeelement. */
  children: (p: { id: string; 'aria-describedby'?: string; 'aria-invalid'?: true }) => ReactNode;
}

/** Label, Eingabe, Hinweis und Fehlertext, sauber verknüpft. */
export function Feld({ label, labelVersteckt, fehler, hinweis, children }: FeldProps) {
  const id = useId();
  const ids = [hinweis && `${id}-hinweis`, fehler && `${id}-fehler`].filter(Boolean).join(' ');
  return (
    <div className="feld" data-fehler={fehler ? '' : undefined}>
      <label htmlFor={id} className={labelVersteckt ? 'nur-screenreader' : undefined}>
        {label}
      </label>
      {children({ id, 'aria-describedby': ids || undefined, 'aria-invalid': fehler ? true : undefined })}
      {hinweis && (
        <p className="feld-hinweis" id={`${id}-hinweis`}>
          {hinweis}
        </p>
      )}
      {fehler && (
        <p className="feld-fehler" id={`${id}-fehler`}>
          {fehler}
        </p>
      )}
    </div>
  );
}

/** Feld-Attribute (aria-describedby, aria-invalid) mit den vom Aufrufer mitgegebenen zusammenführen. */
function verknuepft<P extends { 'aria-describedby'?: string; 'aria-invalid'?: true }>(
  p: P,
  rest: { 'aria-describedby'?: string; 'aria-invalid'?: boolean | 'true' | 'false' | 'grammar' | 'spelling' },
) {
  return {
    ...p,
    'aria-describedby': [p['aria-describedby'], rest['aria-describedby']].filter(Boolean).join(' ') || undefined,
    'aria-invalid': p['aria-invalid'] ?? rest['aria-invalid'],
  };
}

type Basis = { label: string; labelVersteckt?: boolean; fehler?: string; hinweis?: string };

export function TextFeld({ label, labelVersteckt, fehler, hinweis, ...rest }: Basis & ComponentProps<'input'>) {
  return (
    <Feld label={label} labelVersteckt={labelVersteckt} fehler={fehler} hinweis={hinweis}>
      {(p) => <input {...rest} {...verknuepft(p, rest)} />}
    </Feld>
  );
}

export function TextBereich({ label, labelVersteckt, fehler, hinweis, ...rest }: Basis & ComponentProps<'textarea'>) {
  return (
    <Feld label={label} labelVersteckt={labelVersteckt} fehler={fehler} hinweis={hinweis}>
      {(p) => <textarea {...rest} {...verknuepft(p, rest)} />}
    </Feld>
  );
}

type SuchFeldProps = Omit<Basis & ComponentProps<'input'>, 'type' | 'value' | 'onChange'> & {
  value: string;
  onChange: (wert: string) => void;
};

/** Suchfeld mit Lupe und «Löschen»-Knopf; Escape leert es. Gibt den Text zurück, nicht das Ereignis. */
export function SuchFeld({ label, labelVersteckt, fehler, hinweis, value, onChange, ...rest }: SuchFeldProps) {
  const eingabe = useRef<HTMLInputElement>(null);
  const leeren = () => {
    onChange('');
    eingabe.current?.focus();
  };
  return (
    <Feld label={label} labelVersteckt={labelVersteckt} fehler={fehler} hinweis={hinweis}>
      {(p) => (
        <div className="suchfeld">
          <svg className="suchfeld-lupe" viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
            <circle cx="8.5" cy="8.5" r="5.5" />
            <path d="m13 13 4 4" />
          </svg>
          <input
            {...rest}
            {...p}
            ref={eingabe}
            type="search"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape' && value) {
                e.preventDefault();
                leeren();
              }
            }}
          />
          {value && (
            <button type="button" className="suchfeld-loeschen" aria-label={`${label} löschen`} onClick={leeren}>
              <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
                <path d="m5 5 10 10M15 5 5 15" />
              </svg>
            </button>
          )}
        </div>
      )}
    </Feld>
  );
}

interface SegmentProps<T extends string> {
  legende: string;
  /** Legende nur für Bildschirmleser. */
  legendeVersteckt?: boolean;
  hinweis?: string;
  fehler?: string;
  wert: T;
  optionen: readonly { wert: T; label: string }[];
  onChange: (wert: T) => void;
}

/** Wenige Werte zur Auswahl (z. B. Portal, E-Mail, Post). Echte Radiobuttons: Pfeiltasten gehen. */
export function Segment<T extends string>({ legende, legendeVersteckt, hinweis, fehler, wert, optionen, onChange }: SegmentProps<T>) {
  const name = useId();
  return (
    <fieldset className="segment" aria-describedby={[hinweis && `${name}-hinweis`, fehler && `${name}-fehler`].filter(Boolean).join(' ') || undefined}>
      <legend className={legendeVersteckt ? 'nur-screenreader' : undefined}>{legende}</legend>
      <div className="segment-optionen">
        {optionen.map((o) => (
          <label key={o.wert}>
            <input type="radio" name={name} value={o.wert} checked={o.wert === wert} onChange={() => onChange(o.wert)} />
            {o.label}
          </label>
        ))}
      </div>
      {hinweis && (
        <p className="feld-hinweis" id={`${name}-hinweis`}>
          {hinweis}
        </p>
      )}
      {fehler && (
        <p className="feld-fehler" id={`${name}-fehler`}>
          {fehler}
        </p>
      )}
    </fieldset>
  );
}
