import { useId, type ComponentProps, type ReactNode } from 'react';

interface FeldProps {
  label: string;
  fehler?: string;
  hinweis?: string;
  /** Bekommt id und aria-Attribute für das Eingabeelement. */
  children: (p: { id: string; 'aria-describedby'?: string; 'aria-invalid'?: true }) => ReactNode;
}

/** Label, Eingabe, Hinweis und Fehlertext, sauber verknüpft. */
export function Feld({ label, fehler, hinweis, children }: FeldProps) {
  const id = useId();
  const ids = [hinweis && `${id}-hinweis`, fehler && `${id}-fehler`].filter(Boolean).join(' ');
  return (
    <div className="feld" data-fehler={fehler ? '' : undefined}>
      <label htmlFor={id}>{label}</label>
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

type Basis = { label: string; fehler?: string; hinweis?: string };

export function TextFeld({ label, fehler, hinweis, ...rest }: Basis & ComponentProps<'input'>) {
  return <Feld label={label} fehler={fehler} hinweis={hinweis}>{(p) => <input {...rest} {...p} />}</Feld>;
}

export function TextBereich({ label, fehler, hinweis, ...rest }: Basis & ComponentProps<'textarea'>) {
  return <Feld label={label} fehler={fehler} hinweis={hinweis}>{(p) => <textarea {...rest} {...p} />}</Feld>;
}

interface SegmentProps<T extends string> {
  legende: string;
  wert: T;
  optionen: readonly { wert: T; label: string }[];
  onChange: (wert: T) => void;
}

/** Wenige Werte zur Auswahl (z. B. Portal, E-Mail, Post). Echte Radiobuttons: Pfeiltasten gehen. */
export function Segment<T extends string>({ legende, wert, optionen, onChange }: SegmentProps<T>) {
  const name = useId();
  return (
    <fieldset className="segment">
      <legend>{legende}</legend>
      <div className="segment-optionen">
        {optionen.map((o) => (
          <label key={o.wert}>
            <input type="radio" name={name} value={o.wert} checked={o.wert === wert} onChange={() => onChange(o.wert)} />
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
