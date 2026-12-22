import { useId, useState, type FormEvent } from 'react';
import { Button, TextFeld } from '../../ui';

/** Ein Minus vorne (auch das typografische) heisst: ausschliessen. Unnötigen Leerraum entfernen. */
export function stichwortAus(eingabe: string): string {
  const s = eingabe.trim().replace(/^[\u2212\u2013\u2014]/, '-').replace(/^-\s+/, '-').replace(/\s+/g, ' ');
  return s === '-' ? '' : s;
}

interface Props {
  stichwoerter: readonly string[];
  onChange: (neu: string[]) => void;
  /** In der Kartenleiste stehen die Chips vor dem Feld, auf der Einstellungsseite darunter. */
  fuerKartenleiste?: boolean;
}

export const STICHWORT_MAX = 40;
export const STICHWOERTER_MAX = 30;

/** Eingabefeld mit den Stichwörtern als Chips. «React» sucht, «-Senior» schliesst aus. */
export function Stichwoerter({ stichwoerter, onChange, fuerKartenleiste = false }: Props) {
  const [text, setText] = useState('');
  const [fehler, setFehler] = useState<string>();
  const id = useId();
  // Was beim ersten Zeichnen schon da ist, steht still; nur später Hinzugefügtes ploppt auf.
  const [anfang] = useState(() => new Set(stichwoerter));

  function hinzufuegen(e: FormEvent) {
    e.preventDefault();
    const s = stichwortAus(text);
    if (!s) return;
    if (s.length > STICHWORT_MAX) return setFehler(`Das ist zu lang. Höchstens ${STICHWORT_MAX} Zeichen.`);
    if (stichwoerter.some((x) => x.toLowerCase() === s.toLowerCase())) {
      setText('');
      return setFehler(undefined);
    }
    if (stichwoerter.length >= STICHWOERTER_MAX) return setFehler(`Mehr als ${STICHWOERTER_MAX} Stichwörter gehen nicht.`);
    onChange([...stichwoerter, s]);
    setText('');
    setFehler(undefined);
  }

  return (
    <div className={fuerKartenleiste ? 'stichwoerter stichwoerter-leiste' : 'stichwoerter'}>
      <form className="stichwoerter-form" onSubmit={hinzufuegen}>
        {fuerKartenleiste && (
          <ul className="stichwoerter-liste" aria-label="Stichwörter">
            <Chips stichwoerter={stichwoerter} anfang={anfang} onChange={onChange} />
          </ul>
        )}
        <TextFeld
          label="Stichwort hinzufügen"
          labelVersteckt
          className="stichwoerter-feld"
          type="text"
          value={text}
          maxLength={STICHWORT_MAX + 10}
          placeholder={fuerKartenleiste ? 'Stichwort, -Wort schliesst aus' : 'z. B. React oder -Senior'}
          autoComplete="off"
          aria-invalid={fehler ? true : undefined}
          aria-describedby={fehler ? `${id}-fehler` : undefined}
          onChange={(e) => {
            setText(e.target.value);
            setFehler(undefined);
          }}
        />
        {text.trim() !== '' && <Button type="submit">Hinzufügen</Button>}
      </form>
      {fehler && (
        <p id={`${id}-fehler`} className="feld-fehler" role="alert">
          {fehler}
        </p>
      )}
      {!fuerKartenleiste && stichwoerter.length > 0 && (
        <ul className="stichwoerter-liste" aria-label="Stichwörter">
          <Chips stichwoerter={stichwoerter} anfang={anfang} onChange={onChange} />
        </ul>
      )}
    </div>
  );
}

function Chips({ stichwoerter, anfang, onChange }: Pick<Props, 'stichwoerter' | 'onChange'> & { anfang: ReadonlySet<string> }) {
  return stichwoerter.map((s) => {
    const aus = s.startsWith('-');
    const wort = aus ? s.slice(1) : s;
    return (
      <li key={s} className={['stichwort', aus && 'stichwort-aus', !anfang.has(s) && 'stichwort-neu'].filter(Boolean).join(' ')}>
        <span>
          {aus ? '\u2212' : ''}
          {wort}
        </span>
        {aus && <span className="nur-screenreader"> (ausgeschlossen)</span>}
        <button type="button" aria-label={`${aus ? 'Ausschluss' : 'Stichwort'} «${wort}» entfernen`} onClick={() => onChange(stichwoerter.filter((x) => x !== s))}>
          <svg viewBox="0 0 12 12" aria-hidden="true">
            <path d="m2 2 8 8M10 2l-8 8" />
          </svg>
        </button>
      </li>
    );
  });
}
