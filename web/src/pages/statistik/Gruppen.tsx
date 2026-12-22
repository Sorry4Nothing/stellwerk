import { useId } from 'react';
import type { StatistikGruppe } from '../../api';
import { Balken } from './Balken';
import { Prozent } from './Prozent';
import { anzahlVon, balkenBreite } from './logik';
import { SCHRITT, START } from './wachsen';

/** Gesprächsquote je Gruppe (Match-Band oder Quelle). Ohne Bewerbungen in der Gruppe steht «keine» und «–». */
export function Gruppen({ titel, gruppen, animiert }: { titel: string; gruppen: StatistikGruppe[]; animiert: boolean }) {
  const id = useId();
  return (
    <section className="st-seite" aria-labelledby={id}>
      <h2 id={id}>{titel}</h2>
      <p className="st-leise">Anteil mit Gespräch</p>
      <ul className="st-gruppen">
        {gruppen.map((g, i) => (
          <li key={g.name}>
            <span className="st-gruppe-name">{g.name}</span>
            <span className="st-gruppe-zahl">{g.von === 0 ? 'keine' : anzahlVon(g)}</span>
            <Balken breite={balkenBreite(g)} ton="gruen" animiert={animiert} verzoegerung={START + i * SCHRITT} />
            <span className="st-gruppe-prozent">
              <Prozent q={g} animiert={animiert} verzoegerung={START + i * SCHRITT} />
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
