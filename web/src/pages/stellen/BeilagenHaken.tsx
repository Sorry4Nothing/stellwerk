import type { Beilage } from '../../api';
import { Haken, dateigroesse } from '../../ui';

interface Props {
  beilagen: readonly Beilage[];
  gewaehlt: readonly string[];
  /** Die neue Wahl in der Reihenfolge der Liste. Dateien, die es nicht mehr gibt, fallen dabei weg. */
  onChange: (namen: string[]) => void;
}

/** Die Dateien aus dem Ordner «Beilagen» zum Ankreuzen, für eine Bewerbung und für den Standard in den Einstellungen. */
export function BeilagenHaken({ beilagen, gewaehlt, onChange }: Props) {
  const fehlend = gewaehlt.filter((n) => !beilagen.some((b) => b.name === n));
  const setzen = (name: string, an: boolean) => onChange(beilagen.map((b) => b.name).filter((n) => (n === name ? an : gewaehlt.includes(n))));
  if (beilagen.length === 0 && fehlend.length === 0) {
    return <p className="stellen-gedaempft">Noch keine Beilagen. Leg PDF, JPG oder PNG in den Ordner «Beilagen» der Ablage.</p>;
  }
  return (
    <ul className="beilagen-liste">
      {beilagen.map((b) => (
        <li key={b.name}>
          <Haken checked={gewaehlt.includes(b.name)} onChange={(an) => setzen(b.name, an)}>
            <span>
              {b.name} <small>{dateigroesse(b.groesse)}</small>
            </span>
          </Haken>
        </li>
      ))}
      {fehlend.map((n) => (
        <li key={n}>
          <Haken checked onChange={() => setzen(n, false)}>
            <span>
              {n} <small>liegt nicht mehr in der Ablage</small>
            </span>
          </Haken>
        </li>
      ))}
    </ul>
  );
}
