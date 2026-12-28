import type { VersandKurz, VersandStand } from '../api/types';
import { schweizerZeitText } from './format';
import { VERSAND_NAMEN } from './status';

const KREIS = 'M10 2.5a7.5 7.5 0 1 1 0 15a7.5 7.5 0 0 1 0-15Z';
const DREIECK = 'M10 3 18 17H2L10 3Z';

/** Jeder Stand hat eine eigene Form: die Farbe ist nur Zusatz. */
const ZEICHEN: Record<VersandStand, { form: string; ton: 'still' | 'dran' | 'wartet' | 'fertig' }> = {
  entwurf: { form: 'M4 16l1-4 8.5-8.5 3 3L8 15l-4 1Z', ton: 'still' },
  frage_offen: { form: `${KREIS}M7.8 8a2.2 2.2 0 1 1 3.2 2c-.7.4-1 .8-1 1.5M10 14v.1`, ton: 'dran' },
  bereit: { form: 'M3 10h12M10.5 5.5 15 10l-4.5 4.5M18 4v12', ton: 'dran' },
  geplant: { form: `${KREIS}M10 6v4l2.5 2`, ton: 'wartet' },
  laeuft: { form: 'M2.5 9.5 17.5 3l-5 14.5-3-6.5-7-1.5Z', ton: 'wartet' },
  verschickt: { form: 'm3.5 10.5 4.5 4.5 8.5-10', ton: 'fertig' },
  von_hand: { form: 'M4 17h12M10 3v10M6 9l4 4 4-4', ton: 'dran' },
  fehlgeschlagen: { form: 'm5 5 10 10M15 5 5 15', ton: 'dran' },
  unklar: { form: `${DREIECK}M10 8.5v4M10 14.8v.1`, ton: 'dran' },
  verpasst: { form: `${KREIS}M10 6v4l2.5 2M4.5 15.5l11-11`, ton: 'dran' },
};

/** «Geplant: 30.12.2026, 08:00», «Verschickt: …», sonst nur der Name. */
export function versandText(v: VersandKurz): string {
  const zeit = v.stand === 'geplant' ? v.zeitpunkt : v.stand === 'verschickt' ? v.verschickt_am : null;
  return zeit ? `${VERSAND_NAMEN[v.stand]}: ${schweizerZeitText(zeit)}` : VERSAND_NAMEN[v.stand];
}

/** Stand des Versands als Zeichen und Text. Das Zeichen ist für Screenreader verborgen, der Text trägt alles. */
export function VersandAnzeige({ versand }: { versand: VersandKurz }) {
  const z = ZEICHEN[versand.stand];
  return (
    <span className={`versand-stand versand-ton-${z.ton}`}>
      <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={z.form} />
      </svg>
      <span>{versandText(versand)}</span>
    </span>
  );
}
