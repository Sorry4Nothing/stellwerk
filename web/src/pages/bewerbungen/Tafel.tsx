import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import type { Bewerbung, Status } from '../../api';
import { VersandAnzeige } from '../../ui';
import { KURVE, abbrechen, animiere, fertig } from '../../bewegung';
import { SCHRITTE, TAFEL, firmaOderTitel, offenerVersand, statusZeile, zeilenRang, type TafelSpalte } from './logik';

interface TafelProps {
  liste: readonly Bewerbung[];
  jetzt: Date;
  onOeffnen: (b: Bewerbung) => void;
  /** Ziehen und Knopf lösen dasselbe aus. */
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
  /**
   * Karten, deren Statuswechsel diese Person ausgelöst hat (Klick, Ziehen, Menü, auch das Zurückgleiten nach einem
   * Fehler). Nur dafür bewegt sich die Tafel; stilles Nachladen ändert sie ohne Bewegung. Die Tafel nimmt Ids heraus,
   * sobald sie sie gezeigt hat.
   */
  ausgeloest?: Set<number>;
}

interface Stand {
  pos: Map<number, { x: number; y: number }>;
  status: Map<number, Status>;
  anzahl: number[];
}

const LIFT_MS = 200;
const GLEITEN_MS = 350;
const NACHRUECKEN_MS = 380;
const ZAEHLER_MS = 600;

/** Fünf Spalten wie im Design. Karten lassen sich am Griff ziehen; jede Karte hat zusätzlich einen Knopf für den nächsten Schritt. */
export function Tafel({ liste, jetzt, onOeffnen, onVerschieben, ausgeloest }: TafelProps) {
  const [zieht, setZieht] = useState<number | null>(null);
  const [ueber, setUeber] = useState<string | null>(null);
  const idBasis = useId();
  const tafel = useRef<HTMLDivElement>(null);
  // Beim Verschieben zieht die Karte in eine andere Spalte um und verliert den Fokus: danach wandert er mit.
  const fokus = useRef<{ id: number; li: Element | null } | null>(null);
  const vorher = useRef<Stand | null>(null);
  const lauf = useRef<Animation[]>([]);
  const verfall = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(
    () => () => {
      clearTimeout(verfall.current);
      lauf.current.forEach(abbrechen);
    },
    [],
  );

  useEffect(() => {
    const f = fokus.current;
    if (!f) return;
    const li = tafel.current?.querySelector(`[data-karte="${f.id}"]`);
    if (!li) {
      fokus.current = null;
      return;
    }
    if (li === f.li) return; // Karte ist nicht umgezogen
    f.li = li; // bleibt scharf: schlägt das Speichern fehl, zieht die Karte nochmals um
    if (document.activeElement && document.activeElement !== document.body) return; // Fokus ist schon woanders gut aufgehoben
    li.querySelector<HTMLElement>('.bw-karte-titel button')?.focus();
  }, [liste]);

  /** Positionen nur aus dem Layout (offset*): Transformationen laufender Bewegungen zählen nicht mit. */
  function messen(): Stand | null {
    const wurzel = tafel.current;
    if (!wurzel) return null;
    const pos = new Map<number, { x: number; y: number }>();
    wurzel.querySelectorAll<HTMLElement>('[data-karte]').forEach((el) => {
      pos.set(Number(el.dataset.karte), { x: el.offsetLeft - wurzel.offsetLeft, y: el.offsetTop - wurzel.offsetTop });
    });
    return {
      pos,
      status: new Map(liste.map((b) => [b.id, b.status])),
      anzahl: TAFEL.map((s) => liste.filter((b) => s.stati.includes(b.status)).length),
    };
  }

  // FLIP: Karten stehen schon am neuen Platz; vor dem Zeichnen zurück an den alten Platz versetzen und gleiten lassen.
  useLayoutEffect(() => {
    const alt = vorher.current;
    const neu = messen();
    vorher.current = neu;
    const wurzel = tafel.current;
    if (!alt) ausgeloest?.clear(); // Nichts übrig aus der Zeit, in der die Tafel nicht da war
    if (!alt || !neu || !wurzel || !ausgeloest) return;
    const bewegt = liste.filter((b) => ausgeloest.has(b.id) && alt.status.has(b.id) && alt.status.get(b.id) !== b.status);
    if (bewegt.length === 0) return;
    bewegt.forEach((b) => ausgeloest.delete(b.id));
    lauf.current.forEach(abbrechen); // eine neue Bewegung löst die alte ab
    lauf.current = [];
    const ids = new Set(bewegt.map((b) => b.id));
    wurzel.querySelectorAll<HTMLElement>('[data-karte]').forEach((el) => {
      const id = Number(el.dataset.karte);
      const von = alt.pos.get(id);
      const nach = neu.pos.get(id);
      if (!von || !nach) return;
      const dx = von.x - nach.x;
      const dy = von.y - nach.y;
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) return;
      const start = `translate(${dx}px, ${dy}px)`;
      const a = ids.has(id)
        ? animiere(
            el,
            [
              { transform: start, offset: 0, easing: KURVE },
              { transform: `${start} scale(1.05) rotate(-1.5deg)`, background: 'var(--aktiv)', offset: LIFT_MS / (LIFT_MS + GLEITEN_MS), easing: KURVE },
              { transform: 'none', offset: 1 },
            ],
            LIFT_MS + GLEITEN_MS,
            { easing: 'linear' },
          )
        : animiere(el, [{ transform: start }, { transform: 'none' }], NACHRUECKEN_MS);
      if (!a) return;
      lauf.current.push(a);
      if (ids.has(id)) {
        el.style.setProperty('z-index', '3');
        void fertig(a).then(() => el.style.removeProperty('z-index'));
      }
    });
    wurzel.querySelectorAll<HTMLElement>('.bw-anzahl').forEach((el, i) => {
      if (alt.anzahl[i] === neu.anzahl[i]) return;
      const a = animiere(el, [{ transform: 'translateY(-8px)', color: 'var(--akzent-text)' }, { transform: 'none', color: 'var(--gedaempft)' }], ZAEHLER_MS);
      if (a) lauf.current.push(a);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [liste]);

  // Nach einer Grössenänderung gelten andere Plätze: Stand neu messen, solange nichts läuft.
  useEffect(() => {
    const neu = () => {
      if (lauf.current.some((a) => a.playState === 'running')) return;
      const m = messen();
      if (m) vorher.current = m;
    };
    window.addEventListener('resize', neu);
    return () => window.removeEventListener('resize', neu);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [liste]);

  function verschieben(b: Bewerbung, ziel: Status) {
    // Schlägt das Speichern fehl, soll der Fokus später nicht unvermittelt springen.
    fokus.current = { id: b.id, li: tafel.current?.querySelector(`[data-karte="${b.id}"]`) ?? null };
    clearTimeout(verfall.current);
    verfall.current = setTimeout(() => (fokus.current = null), 10_000);
    onVerschieben(b, ziel);
  }

  const kannAblegen = (s: TafelSpalte) => {
    const b = liste.find((x) => x.id === zieht);
    return b !== undefined && s.ziel !== null && !s.stati.includes(b.status);
  };

  return (
    <div ref={tafel} className="bw-tafel">
      {TAFEL.map((spalte) => {
        // Wer dich braucht, steht oben; sonst bleibt die Reihenfolge der API.
        const karten = liste.filter((b) => spalte.stati.includes(b.status)).sort((a, b) => zeilenRang(a, jetzt) - zeilenRang(b, jetzt));
        const titelId = `${idBasis}-${spalte.id}`;
        return (
          <section
            key={spalte.id}
            className="bw-spalte"
            data-ziel={ueber === spalte.id ? '' : undefined}
            aria-labelledby={titelId}
            onDragOver={(e) => {
              if (zieht === null || !kannAblegen(spalte)) return;
              e.preventDefault();
              setUeber(spalte.id);
            }}
            onDragLeave={(e) => {
              if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setUeber(null);
            }}
            onDrop={(e) => {
              e.preventDefault();
              const b = liste.find((x) => x.id === zieht);
              const ziel = spalte.ziel;
              const ablegen = b !== undefined && ziel !== null && !spalte.stati.includes(b.status);
              setZieht(null);
              setUeber(null);
              if (ablegen) verschieben(b, ziel);
            }}
          >
            <h2 id={titelId} className="bw-spalte-kopf">
              <span>{spalte.name}</span>
              <span className="bw-anzahl" aria-label={`${karten.length} Stellen`}>
                {karten.length}
              </span>
            </h2>
            <ul className="bw-karten">
              {karten.map((b) => {
                const zeile = statusZeile(b, jetzt);
                const schritt = SCHRITTE[b.status]?.[0];
                return (
                  <li key={b.id} className="bw-karte" data-karte={b.id} data-zieht={zieht === b.id ? '' : undefined}>
                    {/* Nur der Griff lässt sich ziehen; das Bild beim Ziehen ist die ganze Karte. */}
                    <span
                      className="bw-griff"
                      draggable
                      aria-hidden="true"
                      title="Ziehen, um die Karte zu verschieben"
                      onDragStart={(e) => {
                        setZieht(b.id);
                        // jsdom kennt dataTransfer nicht
                        e.dataTransfer?.setData('text/plain', String(b.id));
                        if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
                        const karte = e.currentTarget.closest('li');
                        if (karte) e.dataTransfer?.setDragImage(karte, 16, 16);
                      }}
                      onDragEnd={() => {
                        setZieht(null);
                        setUeber(null);
                      }}
                    >
                      <svg viewBox="0 0 10 16" width="10" height="16" focusable="false">
                        <path d="M2 2h.01M8 2h.01M2 8h.01M8 8h.01M2 14h.01M8 14h.01" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
                      </svg>
                    </span>
                    <h3 className="bw-karte-titel">
                      <button type="button" onClick={() => onOeffnen(b)}>
                        {b.titel}
                      </button>
                    </h3>
                    <p className="bw-firma">{b.firma || 'Firma unbekannt'}</p>
                    {!offenerVersand(b) && <p className={`bw-zeile bw-ton-${zeile.ton}`}>{zeile.text}</p>}
                    {b.versand && (
                      <p className="bw-versand">
                        <VersandAnzeige versand={b.versand} />
                      </p>
                    )}
                    {offenerVersand(b) && (
                      <Link to={`/bewerbungen/${b.id}/versand`} className="bw-schritt" aria-label={`Versand ansehen: ${b.titel}, ${firmaOderTitel(b)}`}>
                        Versand ansehen
                      </Link>
                    )}
                    {schritt && (
                      <button
                        type="button"
                        className="bw-schritt"
                        aria-label={`${schritt.label}: ${b.titel}, ${firmaOderTitel(b)}`}
                        onClick={() => verschieben(b, schritt.ziel)}
                      >
                        {schritt.label}
                      </button>
                    )}
                  </li>
                );
              })}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
