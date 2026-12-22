import { Regler } from '../../ui';
import { MAX_KM, MIN_KM, begrenzen } from './logik';

interface Props {
  km: number;
  onChange: (km: number) => void;
  /** Plus- und Minus-Knöpfe neben dem Regler (Kartenseite). */
  mitKnoepfen?: boolean;
}

/** Umkreis in km: Regler (Pfeiltasten gehen) und die Zahl daneben. */
export function UmkreisRegler({ km, onChange, mitKnoepfen = false }: Props) {
  return (
    <div className="umkreis">
      <Regler label="Umkreis in Kilometern" wert={km} min={MIN_KM} max={MAX_KM} anzeige={`${km} km`} wertText={`${km} Kilometer`} onChange={(neu) => onChange(begrenzen(neu))} />
      {mitKnoepfen && (
        <>
          <button type="button" className="umkreis-knopf" aria-label="Umkreis vergrössern" disabled={km >= MAX_KM} onClick={() => onChange(begrenzen(km + 1))}>
            +
          </button>
          <button type="button" className="umkreis-knopf" aria-label="Umkreis verkleinern" disabled={km <= MIN_KM} onClick={() => onChange(begrenzen(km - 1))}>
            {'\u2212'}
          </button>
        </>
      )}
    </div>
  );
}
