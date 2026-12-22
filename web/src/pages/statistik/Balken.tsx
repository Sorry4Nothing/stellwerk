// Einfache Balken als SVG. Farben nur über Klassen (Tokens in statistik.css), die Zahl steht immer als Text daneben.

/** Waagrechter Balken, `breite` in Prozent (0 bis 100). `dick` für die grossen Quoten, sonst schlank. */
export function Balken({ breite, ton = 'text', dick = false }: { breite: number; ton?: 'text' | 'blau' | 'gruen'; dick?: boolean }) {
  const b = Math.min(100, Math.max(0, breite));
  const h = dick ? 30 : 10;
  const rx = dick ? 8 : 5;
  return (
    <svg className="st-balken" width="100%" height={h} aria-hidden="true" focusable="false">
      <rect className="st-spur" width="100%" height={h} rx={rx} />
      {b > 0 && <rect className={`st-fuell st-ton-${ton}`} width={`${b}%`} height={h} rx={rx} />}
    </svg>
  );
}
