import { useCallback, useState } from 'react';

export type Design = 'dunkel' | 'hell';
const SCHLUESSEL = 'stellwerk.design';

function gewaehlt(): Design | null {
  try {
    const v = localStorage.getItem(SCHLUESSEL);
    return v === 'hell' || v === 'dunkel' ? v : null;
  } catch {
    return null;
  }
}

/** Aktuelles Design und ein Schalter. Dunkel ist der Standard, auch wenn der Browser hell meldet; nur die Wahl des Nutzers (localStorage) ändert das. */
export function useDesign(): [Design, () => void] {
  const [design, setDesign] = useState<Design>(() => gewaehlt() ?? 'dunkel');

  const umschalten = useCallback(() => {
    const neu: Design = design === 'dunkel' ? 'hell' : 'dunkel';
    document.documentElement.dataset.theme = neu;
    try {
      localStorage.setItem(SCHLUESSEL, neu);
    } catch {
      // Speicher gesperrt: Wahl gilt nur bis zum Neuladen.
    }
    setDesign(neu);
  }, [design]);

  return [design, umschalten];
}
