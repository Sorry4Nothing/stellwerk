import { useState, type ComponentProps } from 'react';
import { TextFeld } from './Felder';
import { chZuIso } from './format';

type DatumProps = Omit<ComponentProps<typeof TextFeld>, 'type' | 'value' | 'onChange'> & {
  /** «TT.MM.JJJJ», auch unvollständig, solange getippt wird. Mit `chZuIso` lesen. */
  value: string;
  onChange: (wert: string) => void;
};

/** Eigenes Feld für ein Datum, ohne `type="date"`. Der Fehler erscheint beim Verlassen des Felds. */
export function DatumFeld({ value, onChange, onBlur, fehler, ...rest }: DatumProps) {
  const [verlassen, setVerlassen] = useState(false);
  return (
    <TextFeld
      placeholder="TT.MM.JJJJ"
      autoComplete="off"
      {...rest}
      type="text"
      inputMode="numeric"
      maxLength={10}
      value={value}
      fehler={verlassen && chZuIso(value) === null ? 'Diesen Tag gibt es nicht. Schreib das Datum so: 01.02.2027.' : fehler}
      onChange={(e) => {
        setVerlassen(false);
        onChange(e.target.value);
      }}
      onBlur={(e) => {
        setVerlassen(true);
        onBlur?.(e);
      }}
    />
  );
}
