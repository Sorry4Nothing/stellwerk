// Kleine Bausteine, die nur die Stellen-Seiten brauchen. Auswahl, Haken und Suchfeld kommen aus ui/.
import type { ReactNode } from 'react';

/** Link nach aussen: neuer Tab, ohne Referrer und ohne Zugriff auf unser Fenster. */
export function AussenLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={className}>
      {children}
      <span className="nur-screenreader"> (öffnet in neuem Tab)</span>
    </a>
  );
}
