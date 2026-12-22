import { useCallback, useEffect, useState } from 'react';

export type Design = 'dunkel' | 'hell';
const SCHLUESSEL = 'stellwerk.design';

function systemDesign(): Design {
  return window.matchMedia?.('(prefers-color-scheme: light)').matches ? 'hell' : 'dunkel';
}

function gewaehlt(): Design | null {
  try {
    const v = localStorage.getItem(SCHLUESSEL);
    return v === 'hell' || v === 'dunkel' ? v : null;
  } catch {
    return null;
  }
}

/** Aktuelles Design und ein Schalter. Ohne Wahl folgt es dem System, mit Wahl bleibt es (localStorage). */
export function useDesign(): [Design, () => void] {
  const [design, setDesign] = useState<Design>(() => gewaehlt() ?? systemDesign());

  useEffect(() => {
    const mq = window.matchMedia?.('(prefers-color-scheme: light)');
    if (!mq) return;
    const bei = () => {
      if (!gewaehlt()) setDesign(systemDesign());
    };
    mq.addEventListener('change', bei);
    return () => mq.removeEventListener('change', bei);
  }, []);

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
