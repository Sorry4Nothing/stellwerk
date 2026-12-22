import { useSyncExternalStore } from 'react';

const ANFRAGE = '(prefers-reduced-motion: reduce)';

/** true, wenn die Person «Bewegung reduzieren» eingestellt hat. Ohne matchMedia (Tests) gilt: Bewegung an. */
export function istReduziert(): boolean {
  return typeof window !== 'undefined' && (window.matchMedia?.(ANFRAGE).matches ?? false);
}

function abonnieren(melden: () => void) {
  const mq = typeof window !== 'undefined' ? window.matchMedia?.(ANFRAGE) : undefined;
  mq?.addEventListener?.('change', melden);
  return () => mq?.removeEventListener?.('change', melden);
}

/** Wie `istReduziert`, aber folgt der Einstellung, wenn sie sich während der Sitzung ändert. */
export function useReduziert(): boolean {
  return useSyncExternalStore(abonnieren, istReduziert, () => false);
}
