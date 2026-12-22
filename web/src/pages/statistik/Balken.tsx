// Einfache Balken als SVG. Farben nur über Klassen (Tokens in statistik.css), die Zahl steht immer als Text daneben.

/** Waagrechter Balken, `breite` in Prozent (0 bis 100). */
export function Balken({ breite, ton = 'text' }: { breite: number; ton?: 'text' | 'blau' | 'gruen' }) {
  const b = Math.min(100, Math.max(0, breite));
  return (
    <svg className="st-balken" width="100%" height="14" aria-hidden="true" focusable="false">
      <rect className="st-spur" width="100%" height="14" rx="7" />
      {b > 0 && <rect className={`st-fuell st-ton-${ton}`} width={`${b}%`} height="14" rx="7" />}
    </svg>
  );
}
