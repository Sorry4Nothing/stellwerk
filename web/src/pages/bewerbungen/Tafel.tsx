import { useId, useState } from 'react';
import type { Bewerbung, Status } from '../../api';
import { SCHRITTE, SPALTEN, SPALTEN_NAMEN, firmaOderTitel, statusZeile } from './logik';

interface TafelProps {
  liste: readonly Bewerbung[];
  jetzt: Date;
  onOeffnen: (b: Bewerbung) => void;
  /** Ziehen und Knopf lösen dasselbe aus. */
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
}

/** Sechs Spalten nach Status. Karten lassen sich ziehen; jede Karte hat zusätzlich einen Knopf für den nächsten Schritt. */
export function Tafel({ liste, jetzt, onOeffnen, onVerschieben }: TafelProps) {
  const [zieht, setZieht] = useState<number | null>(null);
  const [ueber, setUeber] = useState<Status | null>(null);
  const idBasis = useId();

  return (
    <div className="bw-tafel">
      {SPALTEN.map((status) => {
        const karten = liste.filter((b) => b.status === status);
        const titelId = `${idBasis}-${status}`;
        return (
          <section
            key={status}
            className="bw-spalte"
            data-ziel={ueber === status ? '' : undefined}
            aria-labelledby={titelId}
            onDragOver={(e) => {
              if (zieht === null) return;
              e.preventDefault();
              setUeber(status);
            }}
            onDragLeave={(e) => {
              if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setUeber(null);
            }}
            onDrop={(e) => {
              e.preventDefault();
              const b = liste.find((x) => x.id === zieht);
              setZieht(null);
              setUeber(null);
              if (b && b.status !== status) onVerschieben(b, status);
            }}
          >
            <h2 id={titelId} className="bw-spalte-kopf">
              <span>{SPALTEN_NAMEN[status]}</span>
              <span className="bw-anzahl" aria-label={`${karten.length} Stellen`}>
                {karten.length}
              </span>
            </h2>
            <ul className="bw-karten">
              {karten.map((b) => {
                const zeile = statusZeile(b, jetzt);
                const schritt = SCHRITTE[b.status]?.[0];
                return (
                  <li
                    key={b.id}
                    className="bw-karte"
                    data-zieht={zieht === b.id ? '' : undefined}
                    draggable
                    onDragStart={(e) => {
                      setZieht(b.id);
                      e.dataTransfer?.setData('text/plain', String(b.id));
                      if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
                    }}
                    onDragEnd={() => {
                      setZieht(null);
                      setUeber(null);
                    }}
                  >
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
                        onClick={() => onVerschieben(b, schritt.ziel)}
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
