import { useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import type { Bewerbung, Status } from '../../api';
import { VersandAnzeige } from '../../ui';
import { SCHRITTE, firmaOderTitel, offenerVersand, statusZeile, zeilenRang } from './logik';
import { BALKEN, KOPF, anordnen, gehoertZu, inStufe, stufenName, type Stufe } from './sankey';
import { useBreite } from './useBreite';

interface Props {
  liste: readonly Bewerbung[];
  jetzt: Date;
  onOeffnen: (b: Bewerbung) => void;
  onVerschieben: (b: Bewerbung, ziel: Status) => void;
}

const stellen = (n: number) => (n === 1 ? 'Stelle' : 'Stellen');

/** Sankey-Diagramm: wie viele Stellen wohin gegangen sind. Darunter die Stellen der gewählten Stufe. */
export function Ablauf({ liste, jetzt, onOeffnen, onVerschieben }: Props) {
  const [flaeche, breite] = useBreite<HTMLDivElement>(1000);
  const [wahl, setWahl] = useState<{ stufe: Stufe } | null>(null);
  const titelId = useId();
  const listeRef = useRef<HTMLElement>(null);
  const kopf = useRef<HTMLHeadingElement>(null);
  const fokusAuf = useRef<number | null>(null);

  // Hat die gewählte Stufe keine Stellen mehr, fehlt sie im Diagramm: dann stehen wieder alle da.
  const stufe = wahl && inStufe(liste, wahl.stufe).length > 0 ? wahl.stufe : 'alle';
  const { knoten, stroeme, hoehe } = anordnen(liste, breite);
  // Wer dich braucht, steht oben; sonst bleibt die Reihenfolge der API.
  const karten = inStufe(liste, stufe).sort((a, b) => zeilenRang(a, jetzt) - zeilenRang(b, jetzt));

  // Die Liste kann unter dem Fensterrand liegen: nach einer Wahl soll man sehen, was sich geändert hat.
  useEffect(() => {
    if (wahl) kopf.current?.scrollIntoView?.({ block: 'nearest' });
  }, [wahl]);

  // Nach dem Statuswechsel kann der gedrückte Knopf oder die ganze Karte weg sein: der Fokus bleibt in der Liste.
  useEffect(() => {
    const id = fokusAuf.current;
    if (id === null) return;
    fokusAuf.current = null;
    if (document.activeElement && document.activeElement !== document.body) return;
    (listeRef.current?.querySelector<HTMLElement>(`[data-karte="${id}"] h3 button`) ?? kopf.current)?.focus();
  }, [liste]);

  return (
    <>
      <div className="bw-ablauf karte" role="group" aria-label="Ablauf der Bewerbungen">
        <div ref={flaeche}>
          <svg width={breite} height={hoehe} viewBox={`0 0 ${breite} ${hoehe}`} className="bw-sankey">
            {/* Ströme und Balken sind grössere Klickflächen für die Maus. Dasselbe tun die Knöpfe mit Tastatur und Screenreader. */}
            <g aria-hidden="true">
              {stroeme.map((s) => {
                const k = knoten.find((x) => x.stufe === s.nach)!;
                return (
                  <path key={s.nach} d={s.d} className={`bw-strom bw-stufe-${s.nach}`} data-blass={gehoertZu(s.nach, stufe) ? undefined : ''} onClick={() => setWahl({ stufe: s.nach })}>
                    <title>{`${stufenName(k.eltern!)} → ${k.name}: ${k.anzahl} ${stellen(k.anzahl)}`}</title>
                  </path>
                );
              })}
              {knoten.map((k) => (
                <rect key={k.stufe} x={k.x} y={k.y} width={BALKEN} height={k.hoehe} rx={Math.min(3, k.hoehe / 2)} className={`bw-stufe bw-stufe-${k.stufe}`} onClick={() => setWahl({ stufe: k.stufe })} />
              ))}
            </g>
            {knoten.map((k) => (
              <foreignObject key={k.stufe} x={k.x} y={k.y - KOPF} width={k.breite} height={KOPF}>
                <button type="button" className="bw-stufe-knopf" aria-pressed={k.stufe === stufe} onClick={() => setWahl({ stufe: k.stufe })}>
                  {k.name} <strong>{k.anzahl}</strong>
                  <span className="nur-screenreader">
                    {' '}
                    {stellen(k.anzahl)}
                    {k.eltern && k.eltern !== 'alle' && `, aus «${stufenName(k.eltern)}»`}
                  </span>
                </button>
              </foreignObject>
            ))}
          </svg>
        </div>
      </div>

      <section ref={listeRef} aria-labelledby={titelId}>
        <h2 ref={kopf} id={titelId} tabIndex={-1} className="bw-liste-kopf">
          {stufenName(stufe)} <span className="bw-anzahl">{karten.length}</span>
        </h2>
        <ul className="bw-karten">
          {karten.map((b) => {
            const zeile = statusZeile(b, jetzt);
            const schritt = SCHRITTE[b.status]?.[0];
            return (
              <li key={b.id} className="bw-karte" data-karte={b.id}>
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
                    onClick={() => {
                      fokusAuf.current = b.id;
                      onVerschieben(b, schritt.ziel);
                    }}
                  >
                    {schritt.label}
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      </section>
    </>
  );
}
