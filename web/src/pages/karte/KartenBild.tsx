// Das Kartenbild unter der Zeichnung: MapLibre mit den Vektordaten von swisstopo. Es wird erst geladen,
// wenn eine Seite es braucht (React.lazy in KartenFlaeche). Die Karte lässt sich nicht verschieben: Mitte
// und Zoom kommen immer von der Zeichnung, damit beide deckungsgleich bleiben.
import { Map as KartenObjekt, setWorkerUrl } from 'maplibre-gl';
import 'maplibre-gl/dist/maplibre-gl.css';
// Der Worker kommt als eigene Datei vom eigenen Server (CSP: worker-src 'self', kein blob:).
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url';
import { useEffect, useRef } from 'react';
import { kartenStil } from './kartenStil';

export type BildZustand = 'laedt' | 'da' | 'fehlt';

interface Props {
  mitte: { lat: number; lon: number };
  zoom: number;
  groesse: { breite: number; hoehe: number };
  onZustand: (z: BildZustand) => void;
}

export default function KartenBild({ mitte, zoom, groesse, onZustand }: Props) {
  const huelle = useRef<HTMLDivElement>(null);
  const karte = useRef<KartenObjekt | null>(null);
  const melden = useRef(onZustand);
  const start = useRef({ mitte, zoom });

  useEffect(() => {
    melden.current = onZustand;
  });

  useEffect(() => {
    const el = huelle.current;
    if (!el) return;
    let kachelDa = false;
    let k: KartenObjekt;
    try {
      setWorkerUrl(workerUrl);
      k = new KartenObjekt({
        container: el,
        style: kartenStil(),
        center: [start.current.mitte.lon, start.current.mitte.lat],
        zoom: start.current.zoom,
        interactive: false,
        attributionControl: false,
        // «Bewegung reduzieren»: Kacheln blenden nicht ein.
        fadeDuration: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 0 : 150,
      });
    } catch {
      melden.current('fehlt'); // kein WebGL
      return;
    }
    karte.current = k;
    k.on('data', (e) => {
      if (e.dataType === 'source' && 'tile' in e && !kachelDa) {
        kachelDa = true;
        melden.current('da');
      }
    });
    // Fehler einzelner Kacheln am Rand der Schweiz sind normal. Nur wenn noch nie ein Bild kam, fehlt es.
    k.on('error', () => {
      if (!kachelDa) melden.current('fehlt');
    });
    return () => {
      karte.current = null;
      k.remove();
    };
  }, []);

  useEffect(() => {
    const k = karte.current;
    if (!k) return;
    k.resize();
    k.jumpTo({ center: [mitte.lon, mitte.lat], zoom });
  }, [mitte.lat, mitte.lon, zoom, groesse.breite, groesse.hoehe]);

  return <div ref={huelle} className="kf-bild" aria-hidden="true" />;
}
