import type { AnschreibenKurz } from '../../api';
import { ZUSTAND_NAMEN } from './logik';

const TON = { '': 'still', laeuft: 'wartet', entwurf: 'dran', fehler: 'dran', freigegeben: 'fertig', verworfen: 'still' } as const;
/** Jeder Zustand hat eine eigene Form, nicht nur eine Farbe. */
const FORM = {
  '': 'M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z',
  laeuft: 'M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11zM8 5v3l2 1.5',
  entwurf: 'M3 13l.8-3L10.5 3.300l2.2 2.200L6 12.200zM9 5l2 2',
  fehler: 'M8 2.5 14 13H2zM8 6.500v3M8 11.300v.1',
  freigegeben: 'M3 8.500l3.5 3.500L13 4.5',
  verworfen: 'M4 4l8 8M12 4l-8 8',
} as const;

export function ZustandAnzeige({ zustand }: { zustand: AnschreibenKurz['zustand'] }) {
  return (
    <span className={`versand-stand versand-ton-${TON[zustand]}`}>
      <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={FORM[zustand]} />
      </svg>
      <span>{ZUSTAND_NAMEN[zustand]}</span>
    </span>
  );
}
