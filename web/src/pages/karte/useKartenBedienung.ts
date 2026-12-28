// Bedienung der Karte: Ziehen, Rad, Pinch, Doppelklick und Tastatur setzen die gemeinsame Kamera der Zeichnung.
// Die Kamera bleibt die einzige Wahrheit; das Kartenbild (interactive: false) und die SVG-Zeichnung folgen ihr.
// Gesten schreiben nur Refs und Attribute, höchstens einmal pro Bild (requestAnimationFrame), kein React-Zeichnen.
import { useEffect, useRef, useState, type KeyboardEvent, type MouseEvent, type PointerEvent, type RefObject } from 'react';
import type { Punkt } from '../../api';
import { DAUER, fahre } from '../../bewegung';
import { mischen, verschiebe, zoomeUm, type Geometrie, type Kamera } from './logik';

/** Erst ab dieser Bewegung (Bildpunkte) gilt ein Ziehen; darunter bleibt es ein Klick auf einen Punkt. */
export const ZIEHEN_PX = 4;
/** Ein Druck auf eine Pfeiltaste verschiebt die Karte um so viele Bildpunkte. */
export const TASTE_PX = 100;
/** Nach dem letzten Radschritt wartet die Karte so lange, bevor sie Haufen und Namen neu verteilt. */
const RAD_ENDE_MS = 150;
/** Mausrad: Bildpunkte je Zoomstufe. Trackpad-Pinch (ctrlKey) kommt in kleinen Schritten und zoomt schneller. */
const RAD_PX = 300;
const PINCH_PX = 100;
/** Zeilen und Seiten (deltaMode 1 und 2) in Bildpunkte umgerechnet. */
const ZEILE_PX = 33;

interface Pt {
  x: number;
  y: number;
}

export interface Eingabe {
  /** Ohne Zuhause gibt es keine Kamera und nichts zu bedienen. */
  aktiv: boolean;
  /** Das Mausrad zoomt nur mit Strg oder Cmd (Einstellungsseite: sonst scrollt die Seite). */
  radNurMitStrg: boolean;
  svg: RefObject<SVGSVGElement | null>;
  kamera: RefObject<Kamera | null>;
  kontext: RefObject<{ g: Geometrie; ruhe: Kamera | null; zuhause: Punkt | null }>;
  fahrt: RefObject<{ abbrechen: () => void } | null>;
  setzeKamera: (k: Kamera) => void;
  /** Der Mensch ändert jetzt den Ausschnitt: ein laufender Flug endet, sein Ausschnitt gilt ab hier. */
  beginnt: () => void;
  /** Die Bewegung ist zu Ende: Haufen und Namen für die neue Zoomstufe verteilen. */
  fertig: () => void;
  zentrieren: () => void;
}

function bediener() {
  let e!: Eingabe; // die Eingabe des Aufrufs, der gerade läuft
  const zeiger = new Map<number, Pt>();
  let start: Pt | null = null;
  let aktiv = false; // läuft ein Ziehen oder Pinch?
  let klickWeg = false; // der nächste Klick gehört zum Ziehen und löst nichts aus
  let ausstehend: Kamera | null = null;
  let bild = 0;
  let radTimer: ReturnType<typeof setTimeout> | undefined;
  let klickTimer: ReturnType<typeof setTimeout> | undefined;
  let fahrtZiel: Kamera | null = null;
  let fahrtObjekt: unknown = null;

  /** Zeigerposition in Einheiten der Zeichnung (die Fläche kann leicht von der Zeichnung abweichen). */
  const ort = (cx: number, cy: number): Pt => {
    const { svg, kontext } = e;
    const r = svg.current?.getBoundingClientRect();
    const g = kontext.current.g;
    return r && r.width > 0 && r.height > 0 ? { x: ((cx - r.left) * g.breite) / r.width, y: ((cy - r.top) * g.hoehe) / r.height } : { x: cx, y: cy };
  };
  const ruheZoom = () => e.kontext.current.ruhe?.zoom;
  /** Wo die Kamera steht oder, mitten in einem Schritt, hinläuft. */
  const stand = () => ausstehend ?? (fahrtZiel && e.fahrt.current === fahrtObjekt ? fahrtZiel : e.kamera.current);

  function leeren() {
    bild = 0;
    const k = ausstehend;
    ausstehend = null;
    if (k) e.setzeKamera(k);
  }
  function planen(k: Kamera) {
    ausstehend = k;
    if (typeof requestAnimationFrame !== 'function') leeren();
    else if (!bild) bild = requestAnimationFrame(leeren);
  }
  function sofort() {
    if (bild) cancelAnimationFrame(bild);
    leeren();
  }
  function ende() {
    sofort();
    e.fertig();
  }
  const zieht = (an: boolean) => e.svg.current?.classList.toggle('kf-zieht', an);

  /** Ein Schritt (Knopf, Taste, Doppelklick): die Kamera fährt zum Ziel, bei «Bewegung reduzieren» springt sie. */
  function fahreZu(nach: Kamera, dauerMs: number) {
    sofort();
    e.beginnt();
    const von = e.kamera.current;
    if (!von) return;
    const f = fahre(dauerMs, (t) => e.setzeKamera(mischen(von, nach, t)));
    fahrtZiel = nach;
    fahrtObjekt = f;
    e.fahrt.current = f;
    void f.fertig.then((ok) => {
      if (!ok) return;
      if (fahrtZiel === nach) fahrtZiel = null;
      e.fertig();
    });
  }
  function zoomSchritt(d: number, um?: Pt) {
    const k = stand();
    if (!k) return;
    const { g } = e.kontext.current;
    const p = um ?? g.mitte;
    fahreZu(zoomeUm(g, k, p.x, p.y, k.zoom + d, ruheZoom()), DAUER.erscheinen);
  }

  function beginnen(el: Element, id: number) {
    aktiv = true;
    fahrtZiel = null;
    e.beginnt();
    try {
      el.setPointerCapture?.(id);
    } catch {
      // Zeiger schon weg: nichts zu fangen
    }
    zieht(true);
  }

  return {
    onPointerDown(eingabe: Eingabe, ev: PointerEvent<SVGSVGElement>) {
      e = eingabe;
      if (!e.kamera.current) return;
      if (ev.pointerType === 'mouse' && ev.button !== 0) return;
      klickWeg = false;
      const p = ort(ev.clientX, ev.clientY);
      zeiger.set(ev.pointerId, p);
      if (zeiger.size === 1) {
        start = p;
        aktiv = false;
      } else if (!aktiv) {
        beginnen(ev.currentTarget, ev.pointerId); // zweiter Finger: Pinch
      }
    },

    onPointerMove(eingabe: Eingabe, ev: PointerEvent<SVGSVGElement>) {
      e = eingabe;
      const alt = zeiger.get(ev.pointerId);
      if (!alt) return;
      const p = ort(ev.clientX, ev.clientY);
      zeiger.set(ev.pointerId, p);
      const { g } = e.kontext.current;
      const rz = ruheZoom();
      if (zeiger.size >= 2) {
        // Pinch um den Mittelpunkt der beiden ersten Finger: Zoom und Verschiebung seit dem letzten Schritt.
        const ids = [...zeiger.keys()].slice(0, 2);
        const jetzt = ids.map((i) => zeiger.get(i)!);
        const davor = ids.map((i) => (i === ev.pointerId ? alt : zeiger.get(i)!));
        const d1 = Math.hypot(jetzt[0]!.x - jetzt[1]!.x, jetzt[0]!.y - jetzt[1]!.y);
        const d0 = Math.hypot(davor[0]!.x - davor[1]!.x, davor[0]!.y - davor[1]!.y);
        const m0 = { x: (davor[0]!.x + davor[1]!.x) / 2, y: (davor[0]!.y + davor[1]!.y) / 2 };
        const m1 = { x: (jetzt[0]!.x + jetzt[1]!.x) / 2, y: (jetzt[0]!.y + jetzt[1]!.y) / 2 };
        let k = ausstehend ?? e.kamera.current;
        if (!k) return;
        if (d0 > 1 && d1 > 1) k = zoomeUm(g, k, m0.x, m0.y, k.zoom + Math.log2(d1 / d0), rz);
        planen(verschiebe(k, m1.x - m0.x, m1.y - m0.y, rz));
        return;
      }
      if (!aktiv) {
        if (!start || Math.hypot(p.x - start.x, p.y - start.y) < ZIEHEN_PX) return;
        beginnen(ev.currentTarget, ev.pointerId);
        const k = ausstehend ?? e.kamera.current;
        if (k) planen(verschiebe(k, p.x - start.x, p.y - start.y, rz));
        return;
      }
      const k = ausstehend ?? e.kamera.current;
      if (k) planen(verschiebe(k, p.x - alt.x, p.y - alt.y, rz));
    },

    onPointerUp(eingabe: Eingabe, ev: PointerEvent<SVGSVGElement>) {
      e = eingabe;
      if (!zeiger.delete(ev.pointerId)) return;
      try {
        ev.currentTarget.releasePointerCapture?.(ev.pointerId);
      } catch {
        // schon freigegeben
      }
      if (zeiger.size > 0) return; // vom Pinch zurück zum Ziehen mit dem übrigen Finger
      start = null;
      if (!aktiv) return;
      aktiv = false;
      zieht(false);
      klickWeg = true;
      clearTimeout(klickTimer);
      klickTimer = setTimeout(() => (klickWeg = false), 100);
      ende();
    },

    /** Nach dem Ziehen darf der Klick, der am Ende entsteht, keinen Punkt wählen. */
    onClickCapture(eingabe: Eingabe, ev: MouseEvent<SVGSVGElement>) {
      e = eingabe;
      if (!klickWeg) return;
      klickWeg = false;
      ev.stopPropagation();
      ev.preventDefault();
    },

    onDoubleClick(eingabe: Eingabe, ev: MouseEvent<SVGSVGElement>) {
      e = eingabe;
      if ((ev.target as Element).closest('.kf-punkt, .kf-griff')) return;
      zoomSchritt(ev.shiftKey ? -1 : 1, ort(ev.clientX, ev.clientY));
    },

    /** Nur wenn die Karte selbst den Fokus hat: Punkte und Umkreis-Griff behalten ihre Tasten. */
    onKeyDown(eingabe: Eingabe, ev: KeyboardEvent<SVGSVGElement>) {
      e = eingabe;
      if (ev.target !== ev.currentTarget || ev.ctrlKey || ev.metaKey || ev.altKey) return;
      const pfeil: Record<string, [number, number]> = { ArrowLeft: [TASTE_PX, 0], ArrowRight: [-TASTE_PX, 0], ArrowUp: [0, TASTE_PX], ArrowDown: [0, -TASTE_PX] };
      const richtung = pfeil[ev.key];
      if (richtung) {
        const k = stand();
        if (!k) return;
        fahreZu(verschiebe(k, richtung[0], richtung[1], ruheZoom()), DAUER.druck);
      } else if (ev.key === '+' || ev.key === '=') zoomSchritt(1);
      else if (ev.key === '-' || ev.key === '_') zoomSchritt(-1);
      else if (ev.key === '0') e.zentrieren();
      else return;
      ev.preventDefault();
    },

    zoomSchritt(eingabe: Eingabe, d: number) {
      e = eingabe;
      zoomSchritt(d);
    },

    /** Mausrad und Trackpad zoomen stufenlos auf die Stelle unter dem Zeiger. */
    rad(eingabe: Eingabe, ev: WheelEvent) {
      e = eingabe;
      if (!e.kamera.current) return;
      if (e.radNurMitStrg && !ev.ctrlKey && !ev.metaKey) return; // die Seite scrollt weiter
      ev.preventDefault();
      const px = ev.deltaMode === 1 ? ev.deltaY * ZEILE_PX : ev.deltaMode === 2 ? ev.deltaY * e.kontext.current.g.hoehe : ev.deltaY;
      const dz = Math.max(-1, Math.min(1, -px / (ev.ctrlKey ? PINCH_PX : RAD_PX)));
      if (dz === 0) return;
      fahrtZiel = null;
      e.beginnt();
      const k = ausstehend ?? e.kamera.current;
      const p = ort(ev.clientX, ev.clientY);
      planen(zoomeUm(e.kontext.current.g, k, p.x, p.y, k.zoom + dz, ruheZoom()));
      clearTimeout(radTimer);
      radTimer = setTimeout(ende, RAD_ENDE_MS);
    },

    aufraeumen() {
      if (bild) cancelAnimationFrame(bild);
      bild = 0;
      ausstehend = null;
      clearTimeout(radTimer);
      clearTimeout(klickTimer);
    },
  };
}

export function useKartenBedienung(eingabe: Eingabe) {
  const ein = useRef(eingabe);
  useEffect(() => {
    ein.current = eingabe;
  });
  const [b] = useState(bediener);
  const { aktiv, svg } = eingabe;
  // Das Mausrad braucht einen nativen Zuhörer: React-Zuhörer sind passiv und könnten die Seite nicht anhalten.
  useEffect(() => {
    const el = svg.current;
    if (!aktiv || !el) return;
    const rad = (ev: WheelEvent) => b.rad(ein.current, ev);
    el.addEventListener('wheel', rad, { passive: false });
    return () => {
      el.removeEventListener('wheel', rad);
      b.aufraeumen();
    };
  }, [aktiv, svg, b]);
  return {
    onPointerDown: (ev: PointerEvent<SVGSVGElement>) => b.onPointerDown(ein.current, ev),
    onPointerMove: (ev: PointerEvent<SVGSVGElement>) => b.onPointerMove(ein.current, ev),
    onPointerUp: (ev: PointerEvent<SVGSVGElement>) => b.onPointerUp(ein.current, ev),
    onClickCapture: (ev: MouseEvent<SVGSVGElement>) => b.onClickCapture(ein.current, ev),
    onDoubleClick: (ev: MouseEvent<SVGSVGElement>) => b.onDoubleClick(ein.current, ev),
    onKeyDown: (ev: KeyboardEvent<SVGSVGElement>) => b.onKeyDown(ein.current, ev),
    zoomSchritt: (d: number) => b.zoomSchritt(ein.current, d),
  };
}
