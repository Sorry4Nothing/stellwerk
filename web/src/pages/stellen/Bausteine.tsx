// Kleine Bausteine, die nur die Stellen-Seiten brauchen (ui/ bietet kein Auswahlfeld und keinen Haken).
import type { ReactNode } from 'react';
import { Feld } from '../../ui';

interface AuswahlProps<T extends string> {
  label: string;
  wert: T;
  optionen: readonly { wert: T; label: string }[];
  onChange: (wert: T) => void;
}

/** Auswahlliste mit sichtbarem Label (native `select`: Tastatur und Screenreader gratis). */
export function Auswahl<T extends string>({ label, wert, optionen, onChange }: AuswahlProps<T>) {
  return (
    <Feld label={label}>
      {(p) => (
        <select {...p} value={wert} onChange={(e) => onChange(e.target.value as T)}>
          {optionen.map((o) => (
            <option key={o.wert} value={o.wert}>
              {o.label}
            </option>
          ))}
        </select>
      )}
    </Feld>
  );
}

/** Ein Haken mit Beschriftung, mindestens 44 px hoch. */
export function Haken({
  checked,
  onChange,
  children,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  children: ReactNode;
}) {
  return (
    <label className="stellen-haken">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {children}
    </label>
  );
}

/** Link nach aussen: neuer Tab, ohne Referrer und ohne Zugriff auf unser Fenster. */
export function AussenLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={className}>
      {children}
      <span className="nur-screenreader"> (öffnet in neuem Tab)</span>
    </a>
  );
}
