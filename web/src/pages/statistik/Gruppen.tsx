import { useId } from 'react';
import type { StatistikGruppe } from '../../api';
import { Balken } from './Balken';
import { anzahlVon, balkenBreite, prozentText } from './logik';

/** Gesprächsquote je Gruppe (Match-Band oder Quelle). Ohne Bewerbungen in der Gruppe steht «keine» und «–». */
export function Gruppen({ titel, gruppen }: { titel: string; gruppen: StatistikGruppe[] }) {
  const id = useId();
  return (
    <section className="st-seite" aria-labelledby={id}>
      <h2 id={id}>{titel}</h2>
      <p className="st-leise">Anteil mit Gespräch</p>
      <ul className="st-gruppen">
        {gruppen.map((g) => (
          <li key={g.name}>
            <span className="st-gruppe-name">{g.name}</span>
            <span className="st-gruppe-zahl">{g.von === 0 ? 'keine' : anzahlVon(g)}</span>
            <Balken breite={balkenBreite(g)} ton="gruen" />
            <span className="st-gruppe-prozent">{prozentText(g)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
