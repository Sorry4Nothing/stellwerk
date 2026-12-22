import { useId } from 'react';
import { MAX_KM, MIN_KM, begrenzen } from './logik';

interface Props {
  km: number;
  onChange: (km: number) => void;
  /** Plus- und Minus-Knöpfe neben dem Regler (Kartenseite). */
  mitKnoepfen?: boolean;
}

/** Umkreis in km: Regler (Pfeiltasten gehen) und die Zahl daneben. */
export function UmkreisRegler({ km, onChange, mitKnoepfen = false }: Props) {
  const id = useId();
  return (
    <div className="umkreis">
      <label className="umkreis-wert" htmlFor={id}>
        <span aria-hidden="true">{km} km</span>
        <span className="nur-screenreader">Umkreis in Kilometern</span>
      </label>
      <input
        id={id}
        className="umkreis-regler"
        type="range"
        min={MIN_KM}
        max={MAX_KM}
        step={1}
        value={km}
        aria-valuetext={`${km} Kilometer`}
        onChange={(e) => onChange(begrenzen(Number(e.target.value)))}
      />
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
