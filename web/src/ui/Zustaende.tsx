import type { ReactNode } from 'react';
import { ApiFehler } from '../api/client';
import { Button } from './Button';
import { FehlerAnsicht } from './FehlerAnsicht';
import { FEHLERARTEN, FEHLER_STANDARDTEXT, fehlerArt } from './fehlerarten';

/** Platzhalter beim Laden. Kein Fortschrittsbalken, nur die Form des Inhalts. */
export function Skeleton({ art = 'zeile', anzahl = 3 }: { art?: 'zeile' | 'karte' | 'titel'; anzahl?: number }) {
  return (
    <div className="skeleton-liste" role="status" aria-busy="true">
      <span className="nur-screenreader">Wird geladen</span>
      {Array.from({ length: anzahl }, (_, i) => (
        <div key={i} className={`skeleton skeleton-${art}`} aria-hidden="true" />
      ))}
    </div>
  );
}

interface LeerProps {
  titel: string;
  text?: string;
  /** Ein sinnvoller nächster Schritt, z. B. ein Button. */
  aktion?: ReactNode;
}

/** «Noch keine Bewerbung unterwegs» mit nächstem Schritt. */
export function LeerZustand({ titel, text, aktion }: LeerProps) {
  return (
    <section className="zustand zustand-leer">
      <h2>{titel}</h2>
      {text && <p>{text}</p>}
      {aktion}
    </section>
  );
}

interface FehlerProps {
  /** z. B. «Bewerbungen nicht geladen» */
  titel: string;
  /** Der Fehler aus useApi. 403, 503, 504, 507 und «kein Netz» sagen, was hilft; sonst der Text der API. */
  fehler?: unknown;
  text?: string;
  onNochmals?: () => void;
  /**
   * Der Fehler betrifft die ganze Seite: bei 403, 503, 504, 507 und «kein Netz» erscheint die
   * Fehlerseite mit Gleis statt der Karte. Für Teilbereiche (z. B. Läufe einer Quelle) weglassen.
   */
  ganzeSeite?: boolean;
}

export function FehlerZustand({ titel, fehler, text, onNochmals, ganzeSeite }: FehlerProps) {
  const art = fehlerArt(fehler);
  if (art && art !== '500' && ganzeSeite) return <FehlerAnsicht art={art} onNochmals={onNochmals} eingebettet />;
  const apiText = fehler instanceof ApiFehler && !fehler.keineAntwort ? fehler.message : undefined;
  const hilfe = art && art !== '500' ? FEHLERARTEN[art].kurz : undefined;
  return (
    <section className="zustand zustand-fehler" role="alert">
      <h2>{titel}</h2>
      <p>{text ?? hilfe ?? apiText ?? FEHLER_STANDARDTEXT}</p>
      {onNochmals && <Button onClick={onNochmals}>Nochmals versuchen</Button>}
    </section>
  );
}
