// Die Karte: unten das Kartenbild von swisstopo (MapLibre, KartenBild), darüber die eigene SVG-Zeichnung
// mit Umkreisring, Zuhause und Treffern. Das Raster ist die Rückfallebene, solange das Bild lädt oder fehlt.
// Datenschutz: swisstopo sieht den ungefähren Kartenausschnitt (die Kacheln, die wir anfordern), nie die
// Adresse; Zuhause und Treffer werden nur im Browser gezeichnet. Die Liste neben der Karte ist die Textalternative.
import { Suspense, lazy, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import type { KarteTreffer, Punkt } from '../../api';
import {
  MAX_KM,
  MIN_KM,
  VORGABE_GROESSE,
  abstandZurMitte,
  begrenzen,
  geometrie,
  kmText,
  matchWort,
  rasterKm,
  verteilen,
  zoomFuerRing,
} from './logik';
import type { BildZustand } from './KartenBild';

// Erst laden, wenn eine Seite die Karte wirklich zeigt.
const KartenBild = lazy(() => import('./KartenBild'));

const webglDa = () => typeof WebGL2RenderingContext !== 'undefined' || typeof WebGLRenderingContext !== 'undefined';

interface Props {
  /** null: noch keine Adresse, es wird nur der leere Raster gezeigt. */
  zuhause: Punkt | null;
  umkreisKm: number;
  /** Nur Stellen im Umkreis, die zu den Stichwörtern passen. */
  treffer: readonly KarteTreffer[];
  gewaehlt?: number | null;
  /** Ohne diese Funktion sind die Punkte nur Zeichnung (z. B. auf der Einstellungsseite). */
  onWaehlen?: (id: number) => void;
  /** Ohne diese Funktion lässt sich der Umkreis nicht ziehen. */
  onUmkreis?: (km: number) => void;
}

export function KartenFlaeche({ zuhause, umkreisKm, treffer, gewaehlt = null, onWaehlen, onUmkreis }: Props) {
  const svg = useRef<SVGSVGElement>(null);
  const ziehen = useRef<number | null>(null); // Umkreis beim Anfassen

  // Die Zeichnung nutzt die echte Grösse der Fläche, damit Schrift und Punkte nicht mitskaliert werden.
  const [groesse, setGroesse] = useState(VORGABE_GROESSE);
  useEffect(() => {
    const el = svg.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const beobachter = new ResizeObserver(() => {
      const { width, height } = el.getBoundingClientRect();
      if (width > 0 && height > 0) setGroesse({ breite: Math.round(width), hoehe: Math.round(height) });
    });
    beobachter.observe(el);
    return () => beobachter.disconnect();
  }, []);

  const g = geometrie(groesse.breite, groesse.hoehe);
  const { mitte, ring } = g;
  const [bild, setBild] = useState<BildZustand>(webglDa() ? 'laedt' : 'fehlt');
  const mitBild = zuhause !== null && bild !== 'fehlt';
  const bildDa = zuhause !== null && bild === 'da';
  const raster = rasterKm(umkreisKm);
  const schritt = (ring / umkreisKm) * raster;
  const linien: string[] = [];
  for (let k = -Math.floor(mitte.x / schritt); k <= Math.floor(mitte.x / schritt); k++) {
    linien.push(`M${mitte.x + k * schritt} 0V${g.hoehe}`);
  }
  for (let k = -Math.floor(mitte.y / schritt); k <= Math.floor(mitte.y / schritt); k++) {
    linien.push(`M0 ${mitte.y + k * schritt}H${g.breite}`);
  }

  const { markierungen, beschriftungen } = zuhause
    ? verteilen(g, zuhause, umkreisKm, treffer)
    : { markierungen: [], beschriftungen: [] };
  const gewaehlteMarke = markierungen.find((m) => m.treffer.id === gewaehlt);
  const interaktiv = onWaehlen !== undefined;

  function anfassen(e: PointerEvent<SVGGElement>) {
    e.currentTarget.setPointerCapture(e.pointerId);
    ziehen.current = umkreisKm;
  }
  function bewegen(e: PointerEvent<SVGGElement>) {
    if (ziehen.current === null || !svg.current || !onUmkreis) return;
    const d = abstandZurMitte(svg.current.getBoundingClientRect(), e.clientX, e.clientY);
    onUmkreis(begrenzen((ziehen.current * d) / ring));
  }
  function loslassen(e: PointerEvent<SVGGElement>) {
    ziehen.current = null;
    e.currentTarget.releasePointerCapture(e.pointerId);
  }
  function taste(e: KeyboardEvent<SVGGElement>) {
    if (!onUmkreis) return;
    const schritte: Record<string, number> = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1, PageUp: 5, PageDown: -5 };
    if (e.key === 'Home') onUmkreis(MIN_KM);
    else if (e.key === 'End') onUmkreis(MAX_KM);
    else if (e.key in schritte) onUmkreis(begrenzen(umkreisKm + schritte[e.key]!));
    else return;
    e.preventDefault();
  }

  return (
    <>
      {mitBild && (
        <Suspense fallback={null}>
          <KartenBild
            mitte={zuhause}
            zoom={zoomFuerRing(zuhause.lat, ring, umkreisKm)}
            groesse={groesse}
            onZustand={setBild}
          />
        </Suspense>
      )}
    <svg
      ref={svg}
      className={bildDa ? 'kf kf-mit-bild' : 'kf'}
      viewBox={`0 0 ${g.breite} ${g.hoehe}`}
      role="group"
      aria-label={
        zuhause
          ? `Karte mit deinem Zuhause und ${treffer.length} ${treffer.length === 1 ? 'Stelle' : 'Stellen'} im Umkreis von ${umkreisKm} Kilometern. Die Liste daneben nennt alle Stellen.`
          : 'Leere Karte. Sie erscheint, sobald dein Zuhause gesetzt ist.'
      }
    >
      <rect className="kf-grund" width={g.breite} height={g.hoehe} />
      <path className="kf-raster" d={linien.join('')} />

      {zuhause && (
        <>
          <circle className="kf-ring-halb" cx={mitte.x} cy={mitte.y} r={ring / 2} />
          <circle className="kf-ring" cx={mitte.x} cy={mitte.y} r={ring} />

          {gewaehlteMarke && (
            <line className="kf-weg" x1={mitte.x} y1={mitte.y} x2={gewaehlteMarke.x} y2={gewaehlteMarke.y} />
          )}

          {beschriftungen.map((b) => (
            <text key={`${b.text}-${b.x}-${b.y}`} className="kf-ort" x={b.x} y={b.y} textAnchor="middle" aria-hidden="true">
              {b.text}
            </text>
          ))}

          <g className="kf-zuhause" transform={`translate(${mitte.x} ${mitte.y})`}>
            <circle r="16" />
            <path d="M-8 1 0-7 8 1M-5.5-1V7h11V-1" />
            <text y="34" textAnchor="middle">
              Zuhause
            </text>
          </g>

          {markierungen.map(({ treffer: t, x, y }) => {
            const klasse = ['kf-punkt', t.match === null && 'kf-punkt-offen', (t.match ?? 100) < 60 && 'kf-punkt-schwach', t.id === gewaehlt && 'kf-punkt-gewaehlt']
              .filter(Boolean)
              .join(' ');
            const beschreibung = `${t.titel}, ${t.firma || 'Firma unbekannt'}, ${matchWort(t.match)}, ${t.distanz_km ?? '?'} Kilometer`;
            return (
              <g
                key={t.id}
                className={klasse}
                transform={`translate(${x} ${y})`}
                {...(interaktiv
                  ? {
                      role: 'button',
                      tabIndex: 0,
                      'aria-label': beschreibung,
                      'aria-pressed': t.id === gewaehlt,
                      onClick: () => onWaehlen(t.id),
                      onKeyDown: (e: KeyboardEvent<SVGGElement>) => {
                        if (e.key === 'Enter' || e.key === ' ') {
                          e.preventDefault();
                          onWaehlen(t.id);
                        }
                      },
                    }
                  : { 'aria-hidden': true })}
              >
                <circle className="kf-fokus" r="22" />
                <circle className="kf-punkt-kreis" r="17" />
                <text textAnchor="middle" dy="0.35em">
                  {t.match ?? '?'}
                </text>
              </g>
            );
          })}

          {onUmkreis && (
            <g
              className="kf-griff"
              transform={`translate(${mitte.x + ring} ${mitte.y})`}
              role="slider"
              tabIndex={0}
              aria-label="Umkreis auf der Karte"
              aria-orientation="horizontal"
              aria-valuemin={MIN_KM}
              aria-valuemax={MAX_KM}
              aria-valuenow={umkreisKm}
              aria-valuetext={`${umkreisKm} Kilometer`}
              onPointerDown={anfassen}
              onPointerMove={bewegen}
              onPointerUp={loslassen}
              onPointerCancel={loslassen}
              onKeyDown={taste}
            >
              <circle className="kf-fokus" r="22" />
              <circle className="kf-griff-flaeche" r="14" />
              <path d="M-5-4-9 0l4 4M5-4 9 0 5 4" />
            </g>
          )}
        </>
      )}

      {/* Massstab unten rechts: so lang wie eine Rasterweite */}
      {zuhause && (
        <g className="kf-massstab" transform={`translate(${g.breite - 32 - schritt} ${g.hoehe - 32})`} aria-hidden="true">
          <path d={`M0 0V-8M0 0H${schritt}M${schritt} 0V-8`} />
          <text x="-10" y="0" textAnchor="end">
            {kmText(raster)}{bildDa ? '' : ' je Raster'}
          </text>
        </g>
      )}
    </svg>
      {bildDa && <p className="kf-quelle">© swisstopo</p>}
      {zuhause && bild === 'fehlt' && (
        <p className="kf-bild-fehlt" role="status">
          Kartenbild nicht verfügbar. Ring und Stellen funktionieren weiter.
        </p>
      )}
    </>
  );
}
