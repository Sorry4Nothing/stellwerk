// Das Kartenbild unter der Zeichnung: MapLibre mit den Vektordaten von swisstopo. Es wird erst geladen,
// wenn eine Seite es braucht (React.lazy in KartenFlaeche). MapLibre bedient sich nicht selbst (interactive: false):
// Ziehen, Rad, Pinch und Tasten kommen auf die Zeichnung, die die gemeinsame Kamera setzt. Mitte und Zoom kommen
// immer von dort (`setzen`), damit Bild und Zeichnung in jedem Bild deckungsgleich bleiben.
import { Map as KartenObjekt, setWorkerUrl } from 'maplibre-gl';
import 'maplibre-gl/dist/maplibre-gl.css';
// Der Worker kommt als eigene Datei vom eigenen Server (CSP: worker-src 'self', kein blob:).
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url';
import { useEffect, useImperativeHandle, useRef, type Ref } from 'react';
import { istReduziert } from '../../bewegung';
import { kartenStil } from './kartenStil';
import type { Kamera } from './logik';

export type BildZustand = 'laedt' | 'da' | 'fehlt';

/** Wie die Zeichnung das Kartenbild lenkt: bei jedem Bild der Bewegung die aktuelle Kamera setzen. */
export interface BildSteuerung {
  setzen: (k: Kamera) => void;
}

interface Props {
  /** Kamera beim Aufbau (die Zeichnung kann schon weiter sein, bis das Bild geladen ist). */
  getKamera: () => Kamera;
  groesse: { breite: number; hoehe: number };
  onZustand: (z: BildZustand) => void;
  ref?: Ref<BildSteuerung>;
}

export default function KartenBild({ getKamera, groesse, onZustand, ref }: Props) {
  const huelle = useRef<HTMLDivElement>(null);
  const karte = useRef<KartenObjekt | null>(null);
  const melden = useRef(onZustand);
  const kamera = useRef<Kamera | null>(null);
  const start = useRef(getKamera);

  useImperativeHandle(
    ref,
    () => ({
      setzen(k) {
        kamera.current = k;
        karte.current?.jumpTo({ center: [k.lon, k.lat], zoom: k.zoom });
      },
    }),
    [],
  );

  useEffect(() => {
    melden.current = onZustand;
  });

  useEffect(() => {
    const el = huelle.current;
    if (!el) return;
    let kachelDa = false;
    let k: KartenObjekt;
    kamera.current ??= start.current();
    const anfang = kamera.current;
    try {
      setWorkerUrl(workerUrl);
      k = new KartenObjekt({
        container: el,
        style: kartenStil(),
        center: [anfang.lon, anfang.lat],
        zoom: anfang.zoom,
        interactive: false,
        attributionControl: false,
        // «Bewegung reduzieren»: Kacheln blenden nicht ein.
        fadeDuration: istReduziert() ? 0 : 150,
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
    const z = kamera.current;
    if (z) k.jumpTo({ center: [z.lon, z.lat], zoom: z.zoom });
  }, [groesse.breite, groesse.hoehe]);

  return <div ref={huelle} className="kf-bild" aria-hidden="true" />;
}
