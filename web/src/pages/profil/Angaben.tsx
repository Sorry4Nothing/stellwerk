import { useRef, useState, type FormEvent } from 'react';
import type { Profil } from '../../api';
import { Button, TextFeld } from '../../ui';
import { ANGABEN_FELDER, emailFehler } from './logik';

interface Props {
  profil: Profil;
  aendern: (fn: (p: Profil) => Profil) => Promise<boolean>;
}

type Entwurf = Pick<Profil, 'name' | 'titel'> & Profil['angaben'];

const entwurfAus = (p: Profil): Entwurf => ({ name: p.name, titel: p.titel, ...p.angaben });

export function Angaben({ profil, aendern }: Props) {
  const [bearbeite, setBearbeite] = useState(false);
  const [e, setE] = useState<Entwurf>(() => entwurfAus(profil));
  const [mailFehler, setMailFehler] = useState<string>();
  const mail = useRef<HTMLInputElement>(null);

  function beginnen() {
    setE(entwurfAus(profil));
    setMailFehler(undefined);
    setBearbeite(true);
  }

  function fertig(ev: FormEvent) {
    ev.preventDefault();
    const f = emailFehler(e.email);
    if (f) {
      setMailFehler(f);
      mail.current?.focus();
      return;
    }
    const { name, titel, ...angaben } = e;
    void aendern((p) => ({ ...p, name: name.trim(), titel: titel.trim(), angaben: trimmen(angaben) }));
    setBearbeite(false);
  }

  const setze = (feld: keyof Entwurf) => (ev: { target: { value: string } }) => {
    setE({ ...e, [feld]: ev.target.value });
    if (feld === 'email') setMailFehler(undefined);
  };

  return (
    <section className="pr-angaben" aria-labelledby="pr-angaben-titel">
      <div className="pr-angaben-kopf">
        <h2 id="pr-angaben-titel">Angaben</h2>
        {!bearbeite && <Button onClick={beginnen}>Bearbeiten</Button>}
      </div>

      {bearbeite ? (
        <form className="pr-angaben-form" onSubmit={fertig} noValidate>
          <TextFeld label="Name" value={e.name} onChange={setze('name')} maxLength={200} autoComplete="off" />
          <TextFeld label="Beruf" hinweis="Zum Beispiel Informatiker EFZ" value={e.titel} onChange={setze('titel')} maxLength={200} autoComplete="off" />
          <TextFeld
            ref={mail}
            label="E-Mail"
            type="email"
            value={e.email}
            onChange={setze('email')}
            onBlur={() => setMailFehler(emailFehler(e.email))}
            fehler={mailFehler}
            maxLength={200}
            autoComplete="off"
          />
          {ANGABEN_FELDER.filter((f) => f.feld !== 'email').map((f) => (
            <TextFeld key={f.feld} label={f.label} value={e[f.feld]} onChange={setze(f.feld)} maxLength={200} autoComplete="off" />
          ))}
          <Button type="submit" variante="primaer">
            Fertig
          </Button>
        </form>
      ) : (
        <dl className="pr-angaben-liste">
          {ANGABEN_FELDER.map((f) => (
            <div key={f.feld}>
              <dt>{f.label}</dt>
              <dd>{profil.angaben[f.feld] || <span className="pr-leise">Nicht angegeben</span>}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}

function trimmen<T extends object>(o: T): T {
  return Object.fromEntries(Object.entries(o).map(([k, v]) => [k, typeof v === 'string' ? v.trim() : v])) as T;
}
