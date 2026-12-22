import { useState, type FormEvent } from 'react';
import type { Profil, Station } from '../../api';
import { Button, Dialog, DialogAktionen, TextFeld, useToast } from '../../ui';

interface Props {
  profil: Profil;
  aendern: (fn: (p: Profil) => Profil) => Promise<boolean>;
}

const LEER: Station = { zeitraum: '', aufgabe: '', betrieb: '' };

export function Erfahrung({ profil, aendern }: Props) {
  const toast = useToast();
  // null = zu, -1 = neue Station, sonst Index der Station, die bearbeitet wird
  const [bearbeite, setBearbeite] = useState<number | null>(null);

  function speichern(s: Station, index: number) {
    void aendern((p) => ({
      ...p,
      erfahrung: index < 0 ? [...p.erfahrung, s] : p.erfahrung.map((x, i) => (i === index ? s : x)),
    }));
    setBearbeite(null);
  }

  function entfernen(index: number) {
    const s = profil.erfahrung[index];
    if (!s) return;
    void aendern((p) => ({ ...p, erfahrung: p.erfahrung.filter((_, i) => i !== index) }));
    setBearbeite(null);
    toast.zeige({
      text: `${s.aufgabe} entfernt`,
      aktion: {
        label: 'Rückgängig',
        onClick: () => void aendern((p) => ({ ...p, erfahrung: [...p.erfahrung.slice(0, index), s, ...p.erfahrung.slice(index)] })),
      },
      dauerMs: 10000,
    });
  }

  return (
    <section className="pr-abschnitt" aria-labelledby="pr-erfahrung">
      <h2 id="pr-erfahrung">Erfahrung</h2>
      {profil.erfahrung.length === 0 ? (
        <p className="pr-leer">Noch keine Station eingetragen.</p>
      ) : (
        <ul className="pr-stationen">
          {profil.erfahrung.map((s, i) => (
            <li key={`${i}-${s.aufgabe}`} className="pr-station">
              <span className="pr-zeitraum">{s.zeitraum}</span>
              <span className="pr-station-text">
                <strong>{s.aufgabe}</strong>
                {s.betrieb && <span>{s.betrieb}</span>}
              </span>
              <button type="button" className="pr-link" onClick={() => setBearbeite(i)} aria-label={`${s.aufgabe} bearbeiten`}>
                Bearbeiten
              </button>
            </li>
          ))}
        </ul>
      )}
      <Button onClick={() => setBearbeite(-1)}>Station hinzufügen</Button>

      {bearbeite !== null && (
        <StationDialog
          // Neuer Schlüssel je Station, damit die Felder frisch starten.
          key={bearbeite}
          station={bearbeite < 0 ? LEER : (profil.erfahrung[bearbeite] ?? LEER)}
          neu={bearbeite < 0}
          onSpeichern={(s) => speichern(s, bearbeite)}
          onEntfernen={bearbeite >= 0 ? () => entfernen(bearbeite) : undefined}
          onSchliessen={() => setBearbeite(null)}
        />
      )}
    </section>
  );
}

interface DialogProps {
  station: Station;
  neu: boolean;
  onSpeichern: (s: Station) => void;
  onEntfernen?: () => void;
  onSchliessen: () => void;
}

function StationDialog({ station, neu, onSpeichern, onEntfernen, onSchliessen }: DialogProps) {
  const [s, setS] = useState(station);
  const [fehler, setFehler] = useState<string>();

  function absenden(e: FormEvent) {
    e.preventDefault();
    if (!s.aufgabe.trim()) {
      setFehler('Schreib, was du gemacht hast.');
      return;
    }
    onSpeichern({ zeitraum: s.zeitraum.trim(), aufgabe: s.aufgabe.trim(), betrieb: s.betrieb.trim() });
  }

  return (
    <Dialog offen onSchliessen={onSchliessen} titel={neu ? 'Station hinzufügen' : 'Station bearbeiten'}>
      <form className="pr-dialog-form" onSubmit={absenden} noValidate>
        <p className="pr-dialog-text">Steht so auch im Lebenslauf.</p>
        <TextFeld
          label="Aufgabe"
          value={s.aufgabe}
          onChange={(e) => {
            setS({ ...s, aufgabe: e.target.value });
            setFehler(undefined);
          }}
          fehler={fehler}
          maxLength={200}
          autoComplete="off"
        />
        <TextFeld label="Betrieb und Ort" value={s.betrieb} onChange={(e) => setS({ ...s, betrieb: e.target.value })} maxLength={500} autoComplete="off" />
        <TextFeld
          label="Zeitraum"
          hinweis="Zum Beispiel 2021–2025"
          value={s.zeitraum}
          onChange={(e) => setS({ ...s, zeitraum: e.target.value })}
          maxLength={40}
          autoComplete="off"
        />
        <DialogAktionen>
          {onEntfernen && (
            <Button variante="gefaehrlich" onClick={onEntfernen}>
              Entfernen
            </Button>
          )}
          <Button onClick={onSchliessen}>Abbrechen</Button>
          <Button type="submit" variante="primaer">
            {neu ? 'Hinzufügen' : 'Speichern'}
          </Button>
        </DialogAktionen>
      </form>
    </Dialog>
  );
}
