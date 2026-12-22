import { useEffect, useRef, useState, type DragEvent } from 'react';
import { ApiFehler, lebenslaufHochladen, type ProfilStand } from '../../api';
import { Button, datumCH } from '../../ui';
import { dateiFehler, dateigroesse, ERLAUBTE_ENDUNGEN, uploadFehlerTitel } from './logik';

type Zustand =
  | { art: 'bereit'; keineUnterschiede?: boolean }
  | { art: 'laedt' }
  | { art: 'abgelehnt'; titel: string; text: string };

interface Props {
  stand: ProfilStand;
  onStand: (s: ProfilStand) => void;
}

/** Karte «Lebenslauf»: Datei wählen oder hierher ziehen. Ein Lebenslauf ändert das Profil nie von selbst. */
export function Lebenslauf({ stand, onStand }: Props) {
  const [z, setZ] = useState<Zustand>({ art: 'bereit' });
  const [ziehen, setZiehen] = useState(false);
  const eingabe = useRef<HTMLInputElement>(null);
  const abbruch = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => abbruch.current?.abort(), []);

  async function hochladen(datei: File) {
    const f = dateiFehler(datei);
    if (f) {
      setZ({ art: 'abgelehnt', ...f });
      return;
    }
    abbruch.current?.abort();
    const ac = new AbortController();
    abbruch.current = ac;
    setZ({ art: 'laedt' });
    try {
      const s = await lebenslaufHochladen(datei, { signal: ac.signal });
      onStand(s);
      setZ({ art: 'bereit', keineUnterschiede: s.unterschiede.length === 0 });
    } catch (e) {
      if (ac.signal.aborted) return; // Abbrechen hat den Zustand schon zurückgesetzt
      if (e instanceof ApiFehler && !e.keineAntwort) setZ({ art: 'abgelehnt', titel: uploadFehlerTitel(e.status), text: e.message });
      else setZ({ art: 'abgelehnt', titel: 'Hochladen fehlgeschlagen', text: 'Der Server hat nicht geantwortet. Es ist nichts verloren, versuch es nochmals.' });
    }
  }

  function wahl() {
    eingabe.current?.click();
  }

  function abgelegt(e: DragEvent) {
    e.preventDefault();
    setZiehen(false);
    const dateien = e.dataTransfer.files;
    if (z.art === 'laedt') return;
    if (dateien.length > 1) {
      setZ({ art: 'abgelehnt', titel: 'Nur eine Datei', text: 'Zieh einen einzigen Lebenslauf hierher.' });
      return;
    }
    if (dateien[0]) void hochladen(dateien[0]);
  }

  const l = stand.lebenslauf;
  const anzahl = stand.profil.kenntnisse.length;

  return (
    <section
      className="karte pr-lebenslauf"
      aria-labelledby="pr-lebenslauf-titel"
      data-ziehen={ziehen ? '' : undefined}
      onDragEnter={(e) => {
        e.preventDefault();
        setZiehen(true);
      }}
      onDragOver={(e) => e.preventDefault()}
      onDragLeave={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setZiehen(false);
      }}
      onDrop={abgelegt}
    >
      <h2 id="pr-lebenslauf-titel">Lebenslauf</h2>

      {z.art === 'laedt' ? (
        <div role="status">
          <p className="pr-lebenslauf-name">Lebenslauf wird gelesen</p>
          <p className="pr-leise">Dauert ein paar Sekunden.</p>
          <div className="pr-balken" role="progressbar" aria-label="Lebenslauf wird gelesen">
            <span />
          </div>
          <Button onClick={() => { abbruch.current?.abort(); setZ({ art: 'bereit' }); }}>Abbrechen</Button>
        </div>
      ) : (
        <>
          {z.art === 'abgelehnt' ? (
            <div role="alert">
              <p className="pr-lebenslauf-name pr-warn">{z.titel}</p>
              <p className="pr-leise">{z.text}</p>
            </div>
          ) : l ? (
            <div>
              <p className="pr-lebenslauf-name">Lebenslauf.{l.typ}</p>
              <p className="pr-leise">
                {anzahl} {anzahl === 1 ? 'Kenntnis' : 'Kenntnisse'} für den Match
              </p>
              <p className="pr-leise">
                Hochgeladen am {datumCH(l.hochgeladen)}, {dateigroesse(l.groesse)}
              </p>
              {z.keineUnterschiede && (
                <p className="pr-keine" role="status">
                  Keine Unterschiede zum Profil. Es bleibt, wie es ist.
                </p>
              )}
            </div>
          ) : (
            <div>
              <p className="pr-lebenslauf-name">Noch keiner hinterlegt</p>
              <p className="pr-leise">Ohne ihn kann Claude nicht bewerten.</p>
            </div>
          )}
          <Button onClick={wahl}>{l ? 'Ersetzen' : 'Datei wählen'}</Button>
          <p className="pr-leise pr-hinweis">PDF, Word, Markdown oder Text, höchstens 2 MB. Oder zieh die Datei hierher.</p>
        </>
      )}

      <input
        ref={eingabe}
        type="file"
        hidden
        accept={ERLAUBTE_ENDUNGEN.join(',')}
        aria-label="Lebenslauf wählen"
        onChange={(e) => {
          const d = e.target.files?.[0];
          e.target.value = ''; // dieselbe Datei nochmals wählen können
          if (d) void hochladen(d);
        }}
      />
    </section>
  );
}
