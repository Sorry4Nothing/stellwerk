import { useId, useRef, useState, type FormEvent } from 'react';
import type { Kenntnis, Profil, Stufe } from '../../api';
import { Button, useToast } from '../../ui';
import { kenntnisFehler, STUFEN } from './logik';

interface Props {
  profil: Profil;
  aendern: (fn: (p: Profil) => Profil) => Promise<boolean>;
}

export function Kenntnisse({ profil, aendern }: Props) {
  const toast = useToast();
  const [name, setName] = useState('');
  const [stufe, setStufe] = useState<Stufe>('alltag');
  const [fehler, setFehler] = useState<string>();
  const eingabe = useRef<HTMLInputElement>(null);
  const id = useId();

  async function hinzufuegen(e: FormEvent) {
    e.preventDefault();
    const f = kenntnisFehler(name, profil.kenntnisse);
    if (f) {
      setFehler(f);
      eingabe.current?.focus();
      return;
    }
    const neu: Kenntnis = { name: name.trim(), stufe };
    setName('');
    setFehler(undefined);
    await aendern((p) => ({ ...p, kenntnisse: [...p.kenntnisse, neu] }));
    eingabe.current?.focus();
  }

  function entfernen(k: Kenntnis) {
    void aendern((p) => ({ ...p, kenntnisse: p.kenntnisse.filter((x) => x.name !== k.name) }));
    toast.zeige({
      text: `${k.name} entfernt`,
      aktion: { label: 'Rückgängig', onClick: () => void aendern((p) => ({ ...p, kenntnisse: [...p.kenntnisse, k] })) },
      dauerMs: 10000,
    });
  }

  const leer = profil.kenntnisse.length === 0;

  return (
    <section className="pr-abschnitt" aria-labelledby={`${id}-titel`}>
      <h2 id={`${id}-titel`}>Kenntnisse</h2>
      {leer ? (
        <p className="pr-leer">
          Noch leer. Lade deinen Lebenslauf hoch oder trag die erste Kenntnis selbst ein. Ohne Kenntnisse gibt es keinen Match.
        </p>
      ) : (
        <div className="pr-stufen">
          {STUFEN.map((s) => {
            const liste = profil.kenntnisse.filter((k) => k.stufe === s.wert);
            return (
              <div key={s.wert} className="pr-stufe" role="group" aria-label={s.label}>
                <span className="pr-stufe-name" aria-hidden="true">{s.label}</span>
                {liste.length === 0 ? (
                  <span className="pr-stufe-leer">Noch keine</span>
                ) : (
                  <ul className="pr-chips">
                    {liste.map((k) => (
                      <li key={k.name} className="pr-chip" data-stufe={k.stufe}>
                        {k.name}
                        <button type="button" onClick={() => entfernen(k)} aria-label={`${k.name} entfernen`}>
                          <span aria-hidden="true">×</span>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            );
          })}
        </div>
      )}

      <form className="pr-neu" onSubmit={(e) => void hinzufuegen(e)} noValidate>
        <div className="pr-neu-feld">
          <input
            ref={eingabe}
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setFehler(undefined);
            }}
            placeholder="Kenntnis hinzufügen, z. B. Go"
            aria-label="Kenntnis hinzufügen"
            aria-invalid={fehler ? true : undefined}
            aria-describedby={fehler ? `${id}-fehler` : undefined}
            maxLength={80}
            autoComplete="off"
          />
        </div>
        <fieldset className="pr-wahl">
          <legend className="nur-screenreader">Stufe der Kenntnis</legend>
          {STUFEN.map((s) => (
            <label key={s.wert}>
              <input type="radio" name={`${id}-stufe`} value={s.wert} checked={stufe === s.wert} onChange={() => setStufe(s.wert)} />
              {s.label}
            </label>
          ))}
        </fieldset>
        <Button type="submit" variante="primaer">
          Hinzufügen
        </Button>
        {fehler && (
          <p className="pr-fehler" id={`${id}-fehler`} role="alert">
            {fehler}
          </p>
        )}
      </form>
    </section>
  );
}
