import { useEffect } from 'react';

/** Setzt den Tab-Titel: «Stellen · Stellwerk». Hilft Screenreadern beim Seitenwechsel. */
export function useSeitentitel(titel?: string) {
  useEffect(() => {
    if (titel) document.title = `${titel} · Stellwerk`;
  }, [titel]);
}
