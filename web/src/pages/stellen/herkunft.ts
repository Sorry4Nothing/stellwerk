import type { Job } from '../../api';

/** Quelle einer Stelle, wie sie die Liste und die Karte liefern. */
export interface Herkunft {
  name: string;
  art: string;
}

/** Felder, die der Server in Listen mitschickt; fehlen bei einem älteren Server. */
export type MitHerkunft<T = Job> = T & { quellen?: Herkunft[] };

/** «Firmenseite», «Job-Mail» oder der Name des Portals. Der Name einer Firmen-Quelle ist die Firma und steht schon da. */
const quellenName = (q: Herkunft) => (q.art === 'firma' ? 'Firmenseite' : q.art === 'mail' ? 'Job-Mail' : q.name);

/** «Quelle: Firmenseite», «Quellen: Firmenseite, Adzuna und 1 weitere»; leer, wenn keine bekannt ist. */
export function herkunftText(quellen: readonly Herkunft[] | undefined): string {
  const namen = [...new Set((quellen ?? []).map(quellenName).filter(Boolean))];
  if (namen.length === 0) return '';
  const rest = namen.length - 2;
  return `${namen.length === 1 ? 'Quelle' : 'Quellen'}: ${namen.slice(0, 2).join(', ')}${rest > 0 ? ` und ${rest} weitere` : ''}`;
}
