import { useEffect, useRef, useState } from 'react';

/** Breite des Elements in Pixel, nachgeführt bei jeder Grössenänderung. Ohne ResizeObserver (Tests) bleibt der Startwert. */
export function useBreite<T extends HTMLElement>(start: number) {
  const ref = useRef<T>(null);
  const [breite, setBreite] = useState(start);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const messen = () => setBreite(Math.max(1, Math.floor(el.getBoundingClientRect().width)));
    messen();
    const beobachter = new ResizeObserver(messen);
    beobachter.observe(el);
    return () => beobachter.disconnect();
  }, []);
  return [ref, breite] as const;
}
