import { useId, useLayoutEffect, useRef, type ComponentProps } from 'react';

type ReglerProps = Omit<ComponentProps<'input'>, 'type' | 'value' | 'min' | 'max' | 'step' | 'onChange' | 'children'> & {
  /** Zugänglicher Name des Reglers. */
  label: string;
  wert: number;
  min: number;
  max: number;
  schritt?: number;
  onChange: (wert: number) => void;
  /** Sichtbarer Wert links vom Regler («18 km»). Ohne Angabe steht dort nur die Zahl. */
  anzeige?: string;
  /** Für Bildschirmleser, z. B. «18 Kilometer». */
  wertText?: string;
};

/**
 * Schieberegler nach dem Design: Füllung und Griff in der Akzentfarbe. Echtes `input type="range"`
 * (Pfeile, Pos1/Ende, Bild auf/ab, Name und Wert gratis), gezeichnet mit `appearance: none`.
 * Die Füllung kommt über die CSS-Variable `--anteil` (0 bis 1), gesetzt per CSSOM: die CSP verbietet nur das style-Attribut.
 */
export function Regler({ label, wert, min, max, schritt = 1, onChange, anzeige, wertText, className, ...rest }: ReglerProps) {
  const id = useId();
  const eingabe = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    const anteil = max > min ? (Math.min(Math.max(wert, min), max) - min) / (max - min) : 0;
    eingabe.current?.style.setProperty('--anteil', String(anteil));
  }, [wert, min, max]);
  return (
    <div className={['regler', className].filter(Boolean).join(' ')}>
      <label className="regler-wert" htmlFor={id}>
        <span aria-hidden="true">{anzeige ?? wert}</span>
        <span className="nur-screenreader">{label}</span>
      </label>
      <input
        {...rest}
        ref={eingabe}
        id={id}
        className="regler-feld"
        type="range"
        min={min}
        max={max}
        step={schritt}
        value={wert}
        aria-valuetext={wertText ?? anzeige}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    </div>
  );
}
