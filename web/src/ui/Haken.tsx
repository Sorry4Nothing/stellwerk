import type { ComponentProps, ReactNode } from 'react';

type HakenProps = Omit<ComponentProps<'input'>, 'type' | 'onChange' | 'children'> & {
  onChange: (checked: boolean) => void;
  children: ReactNode;
};

/**
 * Kontrollkästchen mit Beschriftung. Echtes `input type="checkbox"` (Tastatur, Leertaste, Name,
 * Zustand gratis), gezeichnet mit `appearance: none`. Das ganze Label ist anklickbar, mindestens 44 px hoch.
 */
export function Haken({ onChange, children, className, ...rest }: HakenProps) {
  return (
    <label className={['haken', className].filter(Boolean).join(' ')}>
      <input {...rest} type="checkbox" onChange={(e) => onChange(e.target.checked)} />
      {children}
    </label>
  );
}
