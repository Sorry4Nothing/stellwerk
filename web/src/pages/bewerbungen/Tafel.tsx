import { useEffect, useId, useRef, useState } from 'react';
import type { Bewerbung, Status } from '../../api';
import { SCHRITTE, TAFEL, firmaOderTitel, statusZeile, zeilenRang, type TafelSpalte } from './logik';

interface TafelProps {
  liste: readonly Bewerbung[];
  jetzt: Date;
  onOeffnen: (b: Bewerbung) => void;
  /** Ziehen und Knopf lösen dasselbe aus. */
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
}

/** Fünf Spalten wie im Design. Karten lassen sich am Griff ziehen; jede Karte hat zusätzlich einen Knopf für den nächsten Schritt. */
export function Tafel({ liste, jetzt, onOeffnen, onVerschieben }: TafelProps) {
  const [zieht, setZieht] = useState<number | null>(null);
  const [ueber, setUeber] = useState<string | null>(null);
  const idBasis = useId();
  const tafel = useRef<HTMLDivElement>(null);
  // Beim Verschieben zieht die Karte in eine andere Spalte um und verliert den Fokus: danach wandert er mit.
  const fokus = useRef<{ id: number; status: Status } | null>(null);
  const verfall = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(verfall.current), []);

  useEffect(() => {
    const f = fokus.current;
    if (!f) return;
    const b = liste.find((x) => x.id === f.id);
    if (!b) {
      fokus.current = null;
      return;
    }
    if (b.status === f.status) return; // Speichern läuft noch
    fokus.current = null;
    if (document.activeElement && document.activeElement !== document.body) return; // Fokus ist schon woanders gut aufgehoben
    tafel.current?.querySelector<HTMLElement>(`[data-karte="${f.id}"] .bw-karte-titel button`)?.focus();
  }, [liste]);

  function verschieben(b: Bewerbung, ziel: Status) {
    // Schlägt das Speichern fehl, soll der Fokus später nicht unvermittelt springen.
    fokus.current = { id: b.id, status: b.status };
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
                    <p className={`bw-zeile bw-ton-${zeile.ton}`}>{zeile.text}</p>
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
