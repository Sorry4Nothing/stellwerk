import { useEffect, useState } from 'react';

/** Ab dieser Breite ist das Fenster breit genug für die App (1024 px). */
export const MIN_BREITE = '(min-width: 64rem)';

/** true, solange das Fenster breit genug ist. Ohne matchMedia (Tests) gilt «breit». */
export function useBreit(): boolean {
  const [breit, setBreit] = useState(() => window.matchMedia?.(MIN_BREITE).matches ?? true);
  useEffect(() => {
    const mq = window.matchMedia?.(MIN_BREITE);
    if (!mq) return;
    const bei = () => setBreit(mq.matches);
    mq.addEventListener('change', bei);
    return () => mq.removeEventListener('change', bei);
  }, []);
  return breit;
}
