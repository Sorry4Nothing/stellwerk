// Eigene, schlichte Linien-Icons (kein Icon-Paket). Alle dekorativ: der Text steht daneben.
import type { ReactNode } from 'react';

function Icon({ children }: { children: ReactNode }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {children}
    </svg>
  );
}

export const StellenIcon = () => (
  <Icon>
    <rect x="3" y="7" width="18" height="13" rx="2" />
    <path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M3 13h18" />
  </Icon>
);
export const BewerbungenIcon = () => (
  <Icon>
    <path d="M5 4v16M5 4h5v8H5M14 4h5v5h-5zM14 13h5v7h-5z" />
  </Icon>
);
export const QuellenIcon = () => (
  <Icon>
    <circle cx="12" cy="12" r="1.5" />
    <path d="M8.5 8.5a5 5 0 0 0 0 7M15.5 8.5a5 5 0 0 1 0 7M5.5 5.5a9 9 0 0 0 0 13M18.5 5.5a9 9 0 0 1 0 13" />
  </Icon>
);
export const KarteIcon = () => (
  <Icon>
    <path d="M3 6.5 9 4l6 2.5L21 4v13.5L15 20l-6-2.5L3 20zM9 4v13.5M15 6.5V20" />
  </Icon>
);
export const EinstellungenIcon = () => (
  <Icon>
    <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
    <circle cx="15" cy="7" r="2" />
    <circle cx="9" cy="17" r="2" />
  </Icon>
);
export const StatistikIcon = () => (
  <Icon>
    <path d="M5 20V11M12 20V5M19 20v-6" />
  </Icon>
);
/** Wortmarke: Hauptgleis mit Abzweig, wie im Design. */
export function Logo() {
  return (
    <svg viewBox="0 0 32 32" fill="none" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M4 23h24" stroke="var(--text)" />
      <path d="M10 23l6-9h10" stroke="var(--akzent)" />
    </svg>
  );
}
