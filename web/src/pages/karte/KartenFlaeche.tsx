// Die Karte: unten das Kartenbild von swisstopo (MapLibre, KartenBild), darüber die eigene SVG-Zeichnung
// mit Umkreisring, Zuhause und Treffern. Das Raster ist die Rückfallebene, solange das Bild lädt oder fehlt.
// Datenschutz: swisstopo sieht den ungefähren Kartenausschnitt (die Kacheln, die wir anfordern), nie die
// Adresse; Zuhause und Treffer werden nur im Browser gezeichnet. Die Liste neben der Karte ist die Textalternative.
import { Suspense, lazy, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import type { KarteTreffer, Punkt } from '../../api';
import { DAUER, animiere, fahre, useErscheinen, useReduziert } from '../../bewegung';
import {
  MAX_KM,
  MIN_KM,
  VORGABE_GROESSE,
  abstandZurMitte,
  begrenzen,
  geometrie,
  kmText,
  matchWort,
  mischen,
  projiziere,
  rasterKm,
  ringFaktor,
  ruheKamera,
  stellenKamera,
  verteilen,
  type Geometrie,
  type Kamera,
} from './logik';
import type { BildSteuerung, BildZustand } from './KartenBild';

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
  /** «Jetzt suchen»: solange `laeuft`, dreht sich der Strahl und meldet, welche wartenden Stellen er überstreicht. */
  suche?: Suche;
  /** Stellen, die der Strahl gerade gezeigt hat: sie ploppen mit Ring auf, die übrigen blenden nur ein. */
  ueberstrichen?: ReadonlySet<number>;
}

export interface Suche {
  laeuft: boolean;
  /** Neue Stellen, die noch nicht gezeigt werden und auf den Strahl warten. */
  wartend: readonly { id: number; lat: number | null; lon: number | null }[];
  onUeberstrichen: (ids: number[]) => void;
}

/** Ein Element, das mit der Kamera wandert: Bildpunkt des Ortes plus fester Versatz (Haufen, Namen unter dem Punkt). */
interface Lage {
  el: SVGElement;
  lat: number;
  lon: number;
  dx: number;
  dy: number;
}

const ZWEI_PI = 2 * Math.PI;

export function KartenFlaeche({ zuhause, umkreisKm, treffer, gewaehlt = null, onWaehlen, onUmkreis, suche, ueberstrichen }: Props) {
  const svg = useRef<SVGSVGElement>(null);
  const ziehen = useRef<number | null>(null); // Umkreis beim Anfassen
  const reduziert = useReduziert();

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

  // Stellen, die gerade verschwinden, bleiben für das Ausblenden noch kurz stehen.
  const eintraege = useErscheinen(treffer, DAUER.erscheinen);
  const zustand = new Map(eintraege.map((e) => [e.t.id, e]));
  const alle = eintraege.map((e) => e.t);
  const { markierungen, beschriftungen } = zuhause ? verteilen(g, zuhause, umkreisKm, alle) : { markierungen: [], beschriftungen: [] };
  const interaktiv = onWaehlen !== undefined;

  // Der Weg bleibt nach dem Abwählen noch stehen (und blendet aus), bis die nächste Stelle gewählt wird.
  const [wegId, setWegId] = useState(gewaehlt);
  if (gewaehlt !== null && gewaehlt !== wegId) setWegId(gewaehlt);
  const wegMarke = markierungen.find((m) => m.treffer.id === wegId);

  // --- gemeinsame Kamera: Kartenbild und Zeichnung folgen ihr in jedem Bild der Bewegung ---------------------
  const ruhe = zuhause ? ruheKamera(g, zuhause, umkreisKm) : null;
  const stelle = alle.find((t) => t.id === gewaehlt);
  const ziel = zuhause ? stellenKamera(g, zuhause, umkreisKm, stelle && stelle.lat !== null && stelle.lon !== null ? { lat: stelle.lat, lon: stelle.lon } : null) : null;
  const kamera = useRef<Kamera | null>(null); // wie gerade gezeichnet
  const fahrt = useRef<{ abbrechen: () => void } | null>(null);
  const lage = useRef<Lage[]>([]);
  const kontext = useRef<{ g: Geometrie; ruhe: Kamera | null; zuhause: Punkt | null }>({ g, ruhe, zuhause });
  const vorher = useRef<{ gewaehlt: number | null; ruhe: Kamera; mitte: { x: number; y: number } } | null>(null);
  const bildSteuerung = useRef<BildSteuerung>(null);
  const ringEl = useRef<SVGCircleElement>(null);
  const ringHalbEl = useRef<SVGCircleElement>(null);
  const strahlEl = useRef<SVGGElement>(null);
  const strahlDreh = useRef<SVGGElement>(null);
  const wegEl = useRef<SVGPathElement>(null);
  const griffEl = useRef<SVGGElement>(null);
  const rasterEl = useRef<SVGPathElement>(null);
  const massstabEl = useRef<SVGGElement>(null);

  /** Bringt jedes Element an den Ort, an dem es für diese Kamera stehen muss. Nur Attribute, kein React-Zeichnen. */
  function zeichne(k: Kamera) {
    const { g: gg, ruhe: r, zuhause: z } = kontext.current;
    if (!r || !z) return;
    const h = projiziere(gg, k, z.lat, z.lon);
    const f = ringFaktor(k, r);
    const radius = gg.ring * f;
    for (const e of lage.current) {
      const p = projiziere(gg, k, e.lat, e.lon);
      e.el.setAttribute('transform', `translate(${p.x + e.dx} ${p.y + e.dy})`);
    }
    for (const [el, teil] of [[ringEl.current, 1], [ringHalbEl.current, 0.5]] as const) {
      if (!el) continue;
      el.setAttribute('cx', String(h.x));
      el.setAttribute('cy', String(h.y));
      el.setAttribute('r', String(radius * teil));
    }
    strahlEl.current?.setAttribute('transform', `translate(${h.x} ${h.y}) scale(${f})`);
    griffEl.current?.setAttribute('transform', `translate(${h.x + radius} ${h.y})`);
    rasterEl.current?.setAttribute('transform', `translate(${h.x} ${h.y}) scale(${f}) translate(${-gg.mitte.x} ${-gg.mitte.y})`);
    massstabEl.current?.setAttribute('opacity', Math.abs(k.zoom - r.zoom) < 0.02 ? '1' : '0');
    const weg = wegEl.current;
    if (weg?.dataset.wlat) {
      const p = projiziere(gg, k, Number(weg.dataset.wlat), Number(weg.dataset.wlon));
      const x = p.x + Number(weg.dataset.wdx);
      const y = p.y + Number(weg.dataset.wdy);
      weg.setAttribute('d', `M${h.x} ${h.y}Q${(h.x + x) / 2 + (y - h.y) * 0.22} ${(h.y + y) / 2 - (x - h.x) * 0.22} ${x} ${y}`);
    }
  }
  function setzeKamera(k: Kamera) {
    kamera.current = k;
    zeichne(k);
    bildSteuerung.current?.setzen(k);
  }
  function wegZeigen(an: boolean) {
    const p = wegEl.current;
    if (!p) return;
    if (an) p.style.removeProperty('opacity');
    else p.style.setProperty('opacity', '0');
  }
  function wegZeichnen() {
    const p = wegEl.current;
    if (!p) return;
    p.style.removeProperty('opacity');
    const laenge = typeof p.getTotalLength === 'function' ? p.getTotalLength() : 0;
    if (laenge > 0) animiere(p, [{ strokeDasharray: `${laenge}`, strokeDashoffset: laenge }, { strokeDasharray: `${laenge}`, strokeDashoffset: 0 }], DAUER.weg);
  }

  // Nach jedem Zeichnen: Elemente einsammeln und an die aktuelle Kamera setzen (React schreibt nur den Ruhestand).
  useLayoutEffect(() => {
    kontext.current = { g, ruhe, zuhause };
    lage.current = [...(svg.current?.querySelectorAll<SVGElement>('[data-lat]') ?? [])].map((el) => ({
      el,
      lat: Number(el.dataset.lat),
      lon: Number(el.dataset.lon),
      dx: Number(el.dataset.dx),
      dy: Number(el.dataset.dy),
    }));
    if (kamera.current) zeichne(kamera.current);
  });

  // Ziel der Kamera ändert sich: bei Auswahl fliegt sie, sonst (Umkreis, Grösse, Zuhause) springt sie ohne Verzögerung.
  useLayoutEffect(() => {
    if (!ruhe || !ziel) {
      kamera.current = null;
      vorher.current = null;
      return;
    }
    const alt = vorher.current;
    vorher.current = { gewaehlt, ruhe, mitte: g.mitte };
    fahrt.current?.abbrechen();
    fahrt.current = null;
    const nurAuswahl =
      alt !== null &&
      kamera.current !== null &&
      alt.gewaehlt !== gewaehlt &&
      alt.ruhe.zoom === ruhe.zoom &&
      alt.ruhe.lat === ruhe.lat &&
      alt.ruhe.lon === ruhe.lon &&
      alt.mitte.x === g.mitte.x &&
      alt.mitte.y === g.mitte.y;
    if (!nurAuswahl) {
      setzeKamera(ziel);
      wegZeigen(gewaehlt !== null);
      return;
    }
    const von = kamera.current!;
    wegZeigen(false);
    const f = fahre(gewaehlt !== null ? DAUER.flug : DAUER.rueckflug, (e) => setzeKamera(mischen(von, ziel, e)));
    fahrt.current = f;
    void f.fertig.then((fertig) => {
      if (fertig && gewaehlt !== null) wegZeichnen();
    });
    // setzeKamera, wegZeigen und wegZeichnen lesen nur Refs; die Kamera folgt dem Ziel und dem Ruhestand.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [gewaehlt, ziel?.lat, ziel?.lon, ziel?.zoom, ruhe?.lat, ruhe?.lon, ruhe?.zoom, g.mitte.x, g.mitte.y]);

  useEffect(() => () => fahrt.current?.abbrechen(), []);

  // --- «Jetzt suchen»: der Strahl dreht sich, solange wirklich gesucht wird -----------------------------------
  const sucheRef = useRef(suche);
  useEffect(() => {
    sucheRef.current = suche;
  });
  const dreht = suche?.laeuft === true && !reduziert;
  useEffect(() => {
    if (!dreht) return;
    let id = 0;
    let start = 0;
    let davor = 0;
    const takt = (jetzt: number) => {
      start ||= jetzt;
      const winkel = ((jetzt - start) / DAUER.umdrehung) * ZWEI_PI;
      strahlDreh.current?.setAttribute('transform', `rotate(${(winkel * 180) / Math.PI})`);
      const s = sucheRef.current;
      const { g: gg, zuhause: z } = kontext.current;
      const k = kamera.current;
      if (s && z && k && s.wartend.length > 0) {
        const h = projiziere(gg, k, z.lat, z.lon);
        const getroffen = s.wartend.filter((w) => {
          if (w.lat === null || w.lon === null) return false;
          const p = projiziere(gg, k, w.lat, w.lon);
          const phi = (Math.atan2(p.y - h.y, p.x - h.x) + ZWEI_PI) % ZWEI_PI;
          // Hat der Strahl diesen Winkel seit dem letzten Bild überstrichen (auch über den Nullpunkt hinweg)?
          return phi + ZWEI_PI * Math.floor((winkel - phi) / ZWEI_PI) > davor;
        });
        if (getroffen.length > 0) s.onUeberstrichen(getroffen.map((w) => w.id));
      }
      davor = winkel;
      id = requestAnimationFrame(takt);
    };
    id = requestAnimationFrame(takt);
    return () => cancelAnimationFrame(id);
  }, [dreht]);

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

  /** Ort und Ruhelage eines Elements: die Kamera setzt es später an die richtige Stelle (siehe `zeichne`). */
  const ort = (lat: number, lon: number, x: number, y: number) => {
    const p = projiziere(g, ruhe!, lat, lon);
    return { 'data-lat': lat, 'data-lon': lon, 'data-dx': x - p.x, 'data-dy': y - p.y, transform: `translate(${x} ${y})` };
  };

  return (
    <>
      {mitBild && ruhe && (
        <Suspense fallback={null}>
          <KartenBild ref={bildSteuerung} getKamera={() => kamera.current ?? ruhe} groesse={groesse} onZustand={setBild} />
        </Suspense>
      )}
      <svg
        ref={svg}
        className={['kf', bildDa && 'kf-mit-bild', gewaehlt !== null && 'kf-auswahl'].filter(Boolean).join(' ')}
        viewBox={`0 0 ${g.breite} ${g.hoehe}`}
        role="group"
        aria-label={
          zuhause
            ? `Karte mit deinem Zuhause und ${treffer.length} ${treffer.length === 1 ? 'Stelle' : 'Stellen'} im Umkreis von ${umkreisKm} Kilometern. Die Liste daneben nennt alle Stellen.`
            : 'Leere Karte. Sie erscheint, sobald dein Zuhause gesetzt ist.'
        }
      >
        <rect className="kf-grund" width={g.breite} height={g.hoehe} />
        <path ref={rasterEl} className="kf-raster" d={linien.join('')} />

        {zuhause && ruhe && (
          <>
            <circle ref={ringHalbEl} className="kf-ring-halb" cx={mitte.x} cy={mitte.y} r={ring / 2} />
            <circle ref={ringEl} className="kf-ring" cx={mitte.x} cy={mitte.y} r={ring} />

            <g ref={strahlEl} className={dreht ? 'kf-strahl kf-strahl-an' : 'kf-strahl'} transform={`translate(${mitte.x} ${mitte.y})`} aria-hidden="true">
              <g ref={strahlDreh}>
                <path className="kf-strahl-flaeche" d={`M0 0H${ring}A${ring} ${ring} 0 0 0 ${ring / 2} ${-ring * 0.866}Z`} />
                <path className="kf-strahl-kante" d={`M0 0H${ring}`} />
              </g>
            </g>

            {wegMarke && (
              <path
                ref={wegEl}
                className="kf-weg"
                data-wlat={wegMarke.treffer.lat ?? undefined}
                data-wlon={wegMarke.treffer.lon ?? undefined}
                data-wdx={wegMarke.x - projiziere(g, ruhe, wegMarke.treffer.lat!, wegMarke.treffer.lon!).x}
                data-wdy={wegMarke.y - projiziere(g, ruhe, wegMarke.treffer.lat!, wegMarke.treffer.lon!).y}
                d={`M${mitte.x} ${mitte.y}L${wegMarke.x} ${wegMarke.y}`}
              />
            )}

            {beschriftungen.map((b) => (
              <text key={`${b.text}-${b.x}-${b.y}`} className="kf-ort" textAnchor="middle" aria-hidden="true" {...ort(b.lat, b.lon, b.x, b.y)}>
                {b.text}
              </text>
            ))}

            <g className="kf-zuhause" {...ort(zuhause.lat, zuhause.lon, mitte.x, mitte.y)}>
              <circle r="16" />
              <path d="M-8 1 0-7 8 1M-5.5-1V7h11V-1" />
              <text y="34" textAnchor="middle">
                Zuhause
              </text>
            </g>

            {markierungen.map(({ treffer: t, x, y }) => {
              const e = zustand.get(t.id);
              const geht = e?.geht === true;
              const klasse = [
                'kf-punkt',
                t.match === null && 'kf-punkt-offen',
                (t.match ?? 100) < 60 && 'kf-punkt-schwach',
                t.vorfilter === 'vorbehalt' && 'kf-punkt-vorbehalt',
                t.id === gewaehlt && 'kf-punkt-gewaehlt',
                e?.neu && (ueberstrichen?.has(t.id) ? 'kf-punkt-neu' : 'kf-punkt-ein'),
                geht && 'kf-punkt-geht',
              ]
                .filter(Boolean)
                .join(' ');
              const vorbehalt = t.vorfilter === 'vorbehalt';
              const beschreibung = `${t.titel}, ${t.firma || 'Firma unbekannt'}, ${matchWort(t.match)}, ${t.distanz_km ?? '?'} Kilometer${vorbehalt ? `, Vorbehalt${t.vorfilter_grund ? `: ${t.vorfilter_grund}` : ''}` : ''}`;
              return (
                <g
                  key={t.id}
                  className={klasse}
                  {...ort(t.lat!, t.lon!, x, y)}
                  {...(interaktiv && !geht
                    ? {
                        role: 'button',
                        tabIndex: 0,
                        'aria-label': beschreibung,
                        'aria-pressed': t.id === gewaehlt,
                        onClick: () => onWaehlen(t.id),
                        onKeyDown: (ev: KeyboardEvent<SVGGElement>) => {
                          if (ev.key === 'Enter' || ev.key === ' ') {
                            ev.preventDefault();
                            onWaehlen(t.id);
                          }
                        },
                      }
                    : { 'aria-hidden': true })}
                >
                  <circle className="kf-fokus" r="22" />
                  <g className="kf-pk">
                    {e?.neu && ueberstrichen?.has(t.id) && <circle className="kf-welle" r="17" />}
                    <circle className="kf-punkt-kreis" r="17" />
                    <text textAnchor="middle" dy="0.35em">
                      {t.match ?? '?'}
                    </text>
                    {vorbehalt && (
                      <g className="kf-vorbehalt" transform="translate(11 -19)">
                        <path className="kf-vorbehalt-flaeche" d="M0-9 10 8H-10Z" />
                        <path className="kf-vorbehalt-strich" d="M0-3.5v6M0 5.4v.1" />
                      </g>
                    )}
                  </g>
                </g>
              );
            })}

            {onUmkreis && (
              <g
                ref={griffEl}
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
          <g ref={massstabEl} className="kf-massstab" transform={`translate(${g.breite - 32 - schritt} ${g.hoehe - 32})`} aria-hidden="true">
            <path d={`M0 0V-8M0 0H${schritt}M${schritt} 0V-8`} />
            <text x="-10" y="0" textAnchor="end">
              {kmText(raster)}
              {bildDa ? '' : ' je Raster'}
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
