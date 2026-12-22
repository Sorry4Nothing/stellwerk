import type { ComponentProps } from 'react';

type ToggleProps = Omit<ComponentProps<'button'>, 'onChange' | 'role' | 'aria-checked' | 'aria-label'> & {
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** Zugänglicher Name, z. B. der Name der Quelle. */
  label: string;
};

/** Schalter mit Tastatur (Leertaste, Enter) und Screenreader-Zustand. */
export function Toggle({ checked, onChange, label, className, ...rest }: ToggleProps) {
  return (
    <button
      {...rest}
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={['toggle', className].filter(Boolean).join(' ')}
      onClick={() => onChange(!checked)}
    />
  );
}
