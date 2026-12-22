import { useEffect, useRef, type ReactNode } from 'react';
import type { Gleis } from './fehlerarten';

interface Props {
  /** z. B. «404». Ohne Code (kein Netz, Start) steht nur der Text. */
  code?: string;
  titel: string;
  text?: string;
  /**
   * Zeichnung aus dem Design. «ende»: Abzweig endet am Prellbock (Seite fehlt), «ring»: Stelle fehlt,
   * «pfeil»: Fenster zu schmal. Die übrigen gehören zu den Fehlerseiten aus `fehlerarten.ts`.
   */
  gleis?: Gleis;
  /** Knöpfe, z. B. <ButtonLink to="/stellen" variante="primaer">Zu den Stellen</ButtonLink> */
  aktionen?: ReactNode;
  /** «alert» für Fehler, «status» für Zustände, die von selbst weitergehen. Ohne Angabe keine Rolle. */
  rolle?: 'alert' | 'status';
  /** Fokus beim Erscheinen auf die Überschrift (für Seiten, die erst nach dem Laden auftauchen). */
  fokus?: boolean;
  /** Innerhalb einer Seite, die schon ihre h1 hat: Überschrift als h2. */
  eingebettet?: boolean;
}

// Was «geht weiter» heisst, läuft bis weit über den Rand; die Zeichnung schneidet am Rand ab.
const WEIT = 4000;
const HAUPT = `M0 170H${WEIT}`;
const ABZWEIG = 'M210 170L290 60';

/** Gleis je Zustand. Das Hauptgleis ist weiss, der Abzweig orange, Gepunktetes heisst «geht nicht weiter». */
const GLEISE: Record<Gleis, ReactNode> = {
  ende: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H560M560 30V90`} />
    </>
  ),
  ring: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H558`} />
      <circle className="gleis-abzweig" cx="572" cy="60" r="14" />
    </>
  ),
  pfeil: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d="M230 70H570M230 70l36-34M230 70l36 34M570 70l-36-34M570 70l-36 34" />
    </>
  ),
  // 500: Gleis und Abzweig sind gebrochen, die Fortsetzung liegt versetzt.
  bruch: (
    <>
      <path className="gleis-hauptgleis" d={`M0 170H390M470 188H${WEIT}`} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H400M470 78H620`} />
    </>
  ),
  // 507: drei Gleise laufen auf denselben Prellbock, der Platz ist belegt.
  voll: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d="M222 170L287 87H760M275 49H760M308 126H760M760 28V145" />
    </>
  ),
  // 403: Sperre quer über dem Gleis, dahinter nur Punkte.
  gesperrt: (
    <>
      <path className="gleis-hauptgleis" d="M0 170H360" />
      <path className="gleis-abzweig" d="M400 90V190" />
      <path className="gleis-punkte" d={`M440 170H${WEIT}`} />
    </>
  ),
  aktualisierung: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H440`} />
      <path className="gleis-punkte" d={`M476 60H${WEIT}`} />
    </>
  ),
  antwortetNicht: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H442`} />
      <circle className="gleis-abzweig" cx="456" cy="60" r="14" />
      <path className="gleis-punkte" d={`M492 60H${WEIT}`} />
    </>
  ),
  keinNetz: (
    <>
      <path className="gleis-hauptgleis" d={`M0 170H286M514 170H${WEIT}`} />
      <path className="gleis-abzweig" d="M286 143V197M514 143V197" />
      <path className="gleis-punkte" d="M314 170H486" />
    </>
  ),
  start: (
    <>
      <path className="gleis-hauptgleis" d={HAUPT} />
      <path className="gleis-abzweig" d={`${ABZWEIG}H${WEIT}`} />
    </>
  ),
};

/** Ganze Seite für 404 und Fehler: Gleis über die volle Breite oben, Text unten links, wie im Design. */
export function Fehlerseite({ code, titel, text, gleis = 'ende', aktionen, rolle, fokus, eingebettet }: Props) {
  const ueberschrift = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (fokus) ueberschrift.current?.focus({ preventScroll: true });
  }, [fokus]);

  const Titel = eingebettet ? 'h2' : 'h1';
  return (
    <div className="fehlerseite" role={rolle}>
      <svg className="gleis" viewBox="0 0 800 200" preserveAspectRatio="xMinYMin meet" aria-hidden="true" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {GLEISE[gleis]}
      </svg>
      <div className="fehlerseite-inhalt">
        {code && <p className="fehlerseite-code">{code}</p>}
        <div className="fehlerseite-text">
          <Titel ref={ueberschrift} tabIndex={fokus ? -1 : undefined}>
            {titel}
          </Titel>
          {text && <p>{text}</p>}
          {aktionen && <div className="fehlerseite-aktionen">{aktionen}</div>}
        </div>
      </div>
    </div>
  );
}
