// Die Texte, die je Stelle verschieden sind, in der Reihenfolge des Briefs.
import type { AnschreibenDetail, BriefTeil } from '../../api';
import { Auswahl, Button, Segment, TextBereich, TextFeld } from '../../ui';
import { VON_NAMEN, woerter, woerterGesamt, type Werte } from './logik';

const FORMEN = [
  { wert: 'du', label: 'Du' },
  { wert: 'sie', label: 'Sie' },
] as const;

interface Props {
  a: AnschreibenDetail;
  w: Werte;
  onChange: (teil: Partial<Werte>) => void;
  gesperrt: boolean;
  /** Fehlt, wenn das Modell gerade nicht schreiben kann. */
  onNeuSchreiben?: (teil: 'einstieg' | 'firmensatz') => void;
}

export function Texte({ a, w, onChange, gesperrt, onNeuSchreiben }: Props) {
  const gesamt = woerterGesamt(a, w);
  const beispiele = a.beispiele ?? [];
  const teil = (name: 'einstieg' | 'firmensatz', label: string, zeilen: number, max: number, freiwillig = false) => (
    <GeschriebenerTeil
      name={name}
      label={label}
      zeilen={zeilen}
      max={max}
      freiwillig={freiwillig}
      teil={a[name]}
      text={w[name]}
      gesperrt={gesperrt}
      onText={(text) => onChange({ [name]: text })}
      onNeu={onNeuSchreiben && (() => onNeuSchreiben(name))}
    />
  );
  return (
    <section className="karte fg-stapel" aria-labelledby="fg-texte">
      <div>
        <h2 id="fg-texte">Texte</h2>
        {gesamt !== null && (
          <p className={gesamt > a.regeln.woerter_max ? 'fg-warnung' : 'fg-leise'}>
            Ganzer Brief: {gesamt > a.regeln.woerter_max && 'zu lang, '}
            {gesamt} von höchstens {a.regeln.woerter_max} Wörtern
          </p>
        )}
      </div>
      <TextBereich label="Empfänger" name="empfaenger" rows={3} value={w.empfaenger} readOnly={gesperrt} hinweis="Jede Zeile steht im Brief auf einer eigenen Zeile." onChange={(e) => onChange({ empfaenger: e.target.value })} />
      <TextFeld label="Betreff" name="betreff" type="text" autoComplete="off" value={w.betreff} readOnly={gesperrt} onChange={(e) => onChange({ betreff: e.target.value })} />
      <fieldset className="fg-gruppe-felder" disabled={gesperrt}>
        <Segment legende="Du oder Sie" wert={w.form} optionen={FORMEN} onChange={(form) => onChange({ form })} hinweis="Der Schluss wechselt mit. Einstieg und Firmensatz musst du anpassen oder neu schreiben lassen." />
      </fieldset>
      <TextFeld label="Anrede" name="anrede" type="text" autoComplete="off" value={w.anrede} readOnly={gesperrt} onChange={(e) => onChange({ anrede: e.target.value })} />
      {teil('einstieg', 'Einstieg', 6, a.regeln.einstieg_woerter_max)}
      <div className="fg-teil">
        <Auswahl label="Beispiel" wert={w.beispiel} optionen={beispiele.map((b) => ({ wert: b.id, label: b.wann || b.id }))} disabled={gesperrt} onChange={(beispiel) => onChange({ beispiel })} />
        <p className="fg-fest">{beispiele.find((b) => b.id === w.beispiel)?.text}</p>
      </div>
      <Auswahl label="Technik im Werdegang" wert={w.technik} optionen={(a.technik_erlaubt ?? []).map((t) => ({ wert: t, label: t }))} disabled={gesperrt} onChange={(technik) => onChange({ technik })} />
      {teil('firmensatz', 'Satz zur Firma', 3, a.regeln.firmensatz_woerter_max, true)}
    </section>
  );
}

function GeschriebenerTeil({
  name,
  label,
  zeilen,
  max,
  freiwillig,
  teil,
  text,
  gesperrt,
  onText,
  onNeu,
}: {
  name: string;
  label: string;
  zeilen: number;
  max: number;
  /** Darf leer bleiben: das ist dann ein Hinweis, kein Fehler. */
  freiwillig: boolean;
  teil: BriefTeil;
  text: string;
  gesperrt: boolean;
  onText: (text: string) => void;
  onNeu?: () => void;
}) {
  const n = woerter(text);
  const geaendert = text !== teil.text;
  const zaehler = `${n} von höchstens ${max} Wörtern`;
  const herkunft = geaendert ? 'Von dir geändert, nicht gespeichert' : VON_NAMEN[teil.von];
  const leer = n === 0 && (freiwillig ? `${(!geaendert && teil.hinweis.replace(/\.$/, '')) || 'Leer'}. Dieser Satz ist freiwillig` : '');
  return (
    <div className="fg-teil">
      {teil.beleg && !geaendert && (
        // Fremder Text aus dem Inserat: nur als Text.
        <figure className="fg-beleg">
          <figcaption>Textstelle im Inserat</figcaption>
          <blockquote>{teil.beleg}</blockquote>
        </figure>
      )}
      <TextBereich
        label={label}
        name={name}
        rows={zeilen}
        value={text}
        readOnly={gesperrt}
        hinweis={[herkunft, leer, zaehler].filter(Boolean).join('. ')}
        fehler={n > max ? `Zu lang: ${zaehler}.` : n === 0 && !freiwillig ? teil.hinweis || `${label} fehlt.` : undefined}
        onChange={(e) => onText(e.target.value)}
      />
      {onNeu && (
        <Button onClick={onNeu} disabled={gesperrt}>
          {label} neu schreiben lassen
        </Button>
      )}
    </div>
  );
}
