import { Zaehler } from '../../bewegung';
import { prozent } from '../../ui';
import type { Quote } from '../../api';
import { prozentText } from './logik';
import { WACHSEN } from './wachsen';

/** «58 %», beim Öffnen im Takt des Balkens hochgezählt. Ohne Grundgesamtheit steht «–». */
export function Prozent({ q, animiert, verzoegerung }: { q: Pick<Quote, 'prozent'>; animiert: boolean; verzoegerung: number }) {
  if (q.prozent === null) return <>{prozentText(q)}</>;
  return <Zaehler wert={q.prozent} format={prozent} ab0 animiert={animiert} dauer={WACHSEN} verzoegerung={verzoegerung} />;
}
