import { useEffect, useRef } from 'react';

/** Ruft `tun` alle `ms` auf, solange der Tab sichtbar ist, und beim Zurückkehren, wenn ein Takt verpasst ist. Ohne `ms` nie. */
export function useTakt(ms: number | undefined, tun: () => void) {
  const ref = useRef(tun);
  useEffect(() => {
    ref.current = tun;
  });
  useEffect(() => {
    if (!ms) return;
    let zuletzt = Date.now();
    const los = () => {
      zuletzt = Date.now();
      ref.current();
    };
    const takt = setInterval(() => {
      if (!document.hidden) los();
    }, ms);
    const zurueck = () => {
      if (!document.hidden && Date.now() - zuletzt >= ms) los();
    };
    document.addEventListener('visibilitychange', zurueck);
    return () => {
      clearInterval(takt);
      document.removeEventListener('visibilitychange', zurueck);
    };
  }, [ms]);
}
