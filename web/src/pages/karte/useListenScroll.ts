// Hält die Liste neben der Karte am richtigen Ort, wenn eine Stelle gewählt wird. Es scrollt nur das Panel, nie die Seite.
import { useLayoutEffect, useRef } from 'react';
import { DAUER, animiere, istReduziert } from '../../bewegung';

/** Womit die Stelle gewählt wurde. */
export type Herkunft = 'karte' | 'maus' | 'tasten';

/** Abstand des Kopfes zum oberen Rand der Liste nach dem Scrollen. */
const RAND = 8;

/**
 * Scrollstand, bei dem etwas, das jetzt auf der Höhe `jetzt` steht, auf der Höhe `soll` steht. Reicht die Liste
 * dafür nicht, sagen `oben` und `unten`, wie viel leerer Platz über oder unter ihr fehlt.
 */
export function scrollLage(jetzt: number, soll: number, scrollTop: number, scrollMax: number) {
  const ziel = scrollTop + jetzt - soll;
  return { top: Math.max(0, ziel), oben: Math.max(0, -ziel), unten: Math.max(0, ziel - scrollMax) };
}

/** Ist der ganze Eintrag im Panel zu sehen? Ein Bildpunkt Spiel, weil Browser Bruchteile runden. */
export const ganzSichtbar = (eintrag: { top: number; bottom: number }, panel: { top: number; bottom: number }) =>
  eintrag.top >= panel.top - 1 && eintrag.bottom <= panel.bottom + 1;

/** Tasten, die eine Liste scrollen. Die Leertaste auf einem Knopf drückt ihn nur. */
const TASTEN = ['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', ' '];
const scrolltSelbst = (e: Event) =>
  !(e instanceof KeyboardEvent) || (TASTEN.includes(e.key) && !(e.key === ' ' && (e.target as Element).closest('button')));

/** Höhe samt Abstand der Zeilen, die gerade ausblenden: sie zählen noch zur Liste, sind aber gleich weg. */
const gehendeHoehe = (r: Element) =>
  [...r.querySelectorAll('.liste-eintrag-geht')].reduce((h, z) => {
    const { top, bottom } = z.getBoundingClientRect();
    return h + bottom - (z.previousElementSibling?.getBoundingClientRect().bottom ?? top);
  }, 0);

const zeile = (id: number) => document.getElementById(`liste-${id}`);

/** Wartet, bis der Eintrag eingeblendet und aufgeklappt ist: vorher stimmt seine Höhe nicht. */
const aufgeklappt = (el: Element) => Promise.allSettled((el.getAnimations?.({ subtree: true }) ?? []).map((a) => a.finished));

/**
 * `panel` ist der scrollende Bereich, `rahmen` umschliesst die Listen und trägt den leeren Platz. Vor jeder Wahl
 * `merken(id, herkunft)` rufen. Wahl auf der Karte: die Liste scrollt zum aufgeklappten Eintrag. Wahl in der Liste:
 * die Zeile bleibt, wo sie ist, auch wenn darüber ein Eintrag zuklappt.
 */
export function useListenScroll(gewaehlt: number | null) {
  const panel = useRef<HTMLDivElement>(null);
  const rahmen = useRef<HTMLDivElement>(null);
  const wahl = useRef<{ id: number; herkunft: Herkunft; top: number | null } | null>(null);

  function merken(id: number, herkunft: Herkunft) {
    wahl.current = { id, herkunft, top: zeile(id)?.getBoundingClientRect().top ?? null };
  }

  useLayoutEffect(() => {
    const w = wahl.current;
    wahl.current = null;
    const p = panel.current;
    const r = rahmen.current;
    if (!p || !r) return;
    let oben = 0;
    let unten = 0;
    const luft = (o: number, u: number) => {
      oben = o;
      unten = u;
      r.style.setProperty('--luft-oben', `${o}px`);
      r.style.setProperty('--luft-unten', `${u}px`);
    };
    const scrollMax = () => p.scrollHeight - p.clientHeight - unten - gehendeHoehe(r);

    luft(0, 0);
    const el = w && zeile(w.id);
    if (!w || !el) return;
    const sicht = p.getBoundingClientRect();

    if (w.top !== null && (w.herkunft !== 'karte' || (w.top >= sicht.top && w.top < sicht.bottom))) {
      const l = scrollLage(el.getBoundingClientRect().top, w.top, p.scrollTop, scrollMax());
      // Über der Liste entsteht nur Platz, solange die Maus auf der Zeile steht.
      luft(w.herkunft === 'maus' ? l.oben : 0, l.unten);
      p.scrollTop = l.top;
    }

    const ende = new AbortController();
    let ziel: number | null = null; // solange die Liste dorthin gleitet
    // Unten nur so viel leerer Platz, wie der Scrollstand braucht: so springt nichts.
    const nachmessen = () => luft(oben, Math.max(0, Math.max(ziel ?? 0, p.scrollTop) - scrollMax()));
    const abbrechen = () => {
      ende.abort();
      if (ziel !== null) p.scrollTo({ top: p.scrollTop, behavior: 'instant' });
      ziel = null;
    };
    // Wer selbst scrollt, wird nicht mehr zum Eintrag gezogen.
    if (w.herkunft === 'karte')
      for (const art of ['wheel', 'pointerdown', 'keydown'])
        p.addEventListener(art, (e) => scrolltSelbst(e) && abbrechen(), { signal: ende.signal, passive: true });
    p.addEventListener('scrollend', () => (ziel = null), { signal: ende.signal });
    // Aufklappen, «Mehr laden», neue Sortierung: die Höhe der Liste ändert sich, ihr leerer Platz zählt dabei nicht mit.
    const waechter = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(nachmessen);
    waechter?.observe(r);

    void aufgeklappt(el).then(() => {
      if (ende.signal.aborted) return;
      const e = el.getBoundingClientRect();
      if (w.herkunft !== 'karte' || gewaehlt === null || ganzSichtbar(e, sicht)) return;
      ziel = scrollLage(e.top, sicht.top + RAND, p.scrollTop, scrollMax()).top;
      nachmessen();
      p.scrollTo({ top: ziel, behavior: istReduziert() ? 'instant' : 'smooth' });
    });

    // Verlässt die Maus die Liste, braucht es den leeren Platz nicht mehr.
    if (w.herkunft === 'maus') {
      p.addEventListener(
        'pointerleave',
        () => {
          if (oben === 0 && unten === 0) return;
          const vorher = el.getBoundingClientRect().top;
          const top = Math.max(0, p.scrollTop - oben);
          luft(0, 0);
          p.scrollTop = top;
          const weg = vorher - el.getBoundingClientRect().top;
          if (weg !== 0) animiere(r, [{ transform: `translateY(${weg}px)` }, { transform: 'none' }], DAUER.schliessen);
        },
        { signal: ende.signal },
      );
    }

    return () => {
      abbrechen(); // die neue Wahl gewinnt
      waechter?.disconnect();
    };
  }, [gewaehlt]);

  return { panel, rahmen, merken };
}
