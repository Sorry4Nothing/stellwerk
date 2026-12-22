import { useState, type ComponentProps } from 'react';
import { TextFeld } from './Felder';

/** «06:30» bis «23:59», zweistellig. */
export const istUhrzeit = (text: string) => /^([01]\d|2[0-3]):[0-5]\d$/.test(text);

/** Maske für Eingaben: «1830» und «18:30» werden «18:30», «9:» wird «09:», Buchstaben fallen weg. */
export function uhrzeitMaske(roh: string): string {
  const mitDoppelpunkt = /^(\d{1,2}):(\d{0,2})/.exec(roh);
  if (mitDoppelpunkt) return `${(mitDoppelpunkt[1] ?? '').padStart(2, '0')}:${mitDoppelpunkt[2] ?? ''}`;
  const z = roh.replace(/\D/g, '').slice(0, 4);
  return z.length > 2 ? `${z.slice(0, 2)}:${z.slice(2)}` : z;
}

type UhrzeitProps = Omit<ComponentProps<typeof TextFeld>, 'type' | 'value' | 'onChange' | 'fehler'> & {
  /** «HH:MM», auch unvollständig, solange getippt wird. Mit `istUhrzeit` prüfen. */
  value: string;
  onChange: (wert: string) => void;
};

/**
 * Eigenes Feld für eine Uhrzeit (24 Stunden), ohne `type="time"`. Die Maske setzt den Doppelpunkt,
 * der Fehler erscheint, sobald fünf Zeichen stehen oder das Feld verlassen wird.
 */
export function UhrzeitFeld({ value, onChange, onBlur, ...rest }: UhrzeitProps) {
  const [verlassen, setVerlassen] = useState(false);
  const falsch = value !== '' && !istUhrzeit(value) && (value.length === 5 || verlassen);
  return (
    <TextFeld
      placeholder="HH:MM"
      autoComplete="off"
      {...rest}
      type="text"
      inputMode="numeric"
      maxLength={5}
      value={value}
      fehler={falsch ? 'Diese Uhrzeit gibt es nicht. Schreib sie so: 06:30.' : undefined}
      onChange={(e) => {
        setVerlassen(false);
        onChange(uhrzeitMaske(e.target.value));
      }}
      onBlur={(e) => {
        setVerlassen(true);
        onBlur?.(e);
      }}
    />
  );
}
