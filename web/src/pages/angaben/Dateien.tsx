import { useId, useRef, useState, type DragEvent } from 'react';
import { angabenFotoUrl, angabenHochladen, type AngabenStand } from '../../api';
import { Button, Dialog, DialogAktionen, fehlerMeldung } from '../../ui';
import { DATEI_NAMEN, ERLAUBT, aufzaehlen, fehlerLesen, istZip, uploadFehler, vorhanden, type Datei, type Name } from './logik';

const ERKLAERUNG: Record<Name, string> = {
  'lebenslauf.json': 'Person, Stationen, Projekte und Kenntnisse',
  'brief.json': 'Das feste Gerüst des Anschreibens mit Beispielen und Mustern',
  'foto.png': 'Dein Foto für beide Dokumente',
};

interface Props {
  stand: AngabenStand;
  /** Diese Entwürfe sind nicht gespeichert. */
  geaendert: readonly Datei[];
  gesperrt: boolean;
  onHochgeladen: (neu: AngabenStand, ersetzt: readonly Datei[]) => void;
}

/** Was da ist und was fehlt, dazu Hochladen per Knopf oder Ablegen. Ersetzt wird erst nach einer Rückfrage. */
export function Dateien({ stand, geaendert, gesperrt, onHochgeladen }: Props) {
  const [laedt, setLaedt] = useState(false);
  const [fehler, setFehler] = useState<string[]>([]);
  const [meldung, setMeldung] = useState('');
  const [wartet, setWartet] = useState<File[] | null>(null);
  const [ziehen, setZiehen] = useState(false);
  const eingabe = useRef<HTMLInputElement>(null);
  const sperre = useRef(false);
  const titelId = useId();
  const da = vorhanden(stand);
  const leer = !ERLAUBT.some((n) => da[n]);

  function gewaehlt(liste: FileList | null | undefined) {
    const dateien = [...(liste ?? [])];
    if (dateien.length === 0 || laedt || gesperrt) return;
    setMeldung('');
    const f = uploadFehler(dateien);
    setFehler(f ? [f] : []);
    if (f) return;
    if (dateien.some((d) => (istZip(d) ? !leer : da[d.name as Name]))) setWartet(dateien);
    else void hochladen(dateien);
  }

  async function hochladen(dateien: File[]) {
    if (sperre.current) return;
    sperre.current = true;
    setWartet(null);
    setLaedt(true);
    try {
      const neu = await angabenHochladen(dateien);
      onHochgeladen(neu, betroffen(dateien));
      setMeldung(`Hochgeladen: ${aufzaehlen(dateien.map((d) => d.name))}.`);
    } catch (e) {
      setFehler([...fehlerLesen(fehlerMeldung(e, 'Der Server hat nicht geantwortet. Lade die Seite neu, bevor du es nochmals versuchst.')).map((x) => x.satz)]);
    } finally {
      sperre.current = false;
      setLaedt(false);
    }
  }

  const verloren = wartet ? geaendert.filter((d) => betroffen(wartet).includes(d)) : [];

  function abgelegt(e: DragEvent) {
    e.preventDefault();
    setZiehen(false);
    gewaehlt(e.dataTransfer.files);
  }

  return (
    <section
      className="karte an-dateien"
      aria-labelledby={titelId}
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
      <h2 id={titelId}>{leer ? 'Drei Dateien hochladen' : 'Dateien'}</h2>
      <ul className="an-dateiliste">
        {ERLAUBT.map((n) => (
          <li key={n}>
            <span>
              <strong>{n}</strong>
              <span className="an-leise">{ERKLAERUNG[n]}</span>
            </span>
            <span className={da[n] ? 'an-da' : 'an-fehlt'}>{da[n] ? 'Vorhanden' : 'Fehlt'}</span>
          </li>
        ))}
      </ul>
      {stand.foto && <img className="an-foto" src={angabenFotoUrl(stand.version)} alt="Dein gespeichertes Foto" />}

      <div className="an-hochladen">
        <Button variante={stand.vollstaendig ? 'sekundaer' : 'primaer'} disabled={laedt || gesperrt} onClick={() => eingabe.current?.click()}>
          {laedt ? 'Wird hochgeladen' : 'Dateien wählen'}
        </Button>
        <p className="an-leise">
          Einzeln, zusammen oder als ein ZIP, höchstens 8 MB. Du kannst sie auch hierher ziehen.
          {!leer && ' Was du hochlädst, ersetzt die vorhandene Datei. Die bisherige Fassung bleibt auf dem Server.'}
        </p>
      </div>
      <p role="status" className="an-leise">
        {laedt ? 'Die Dateien werden geprüft. Das kann ein paar Sekunden dauern.' : meldung}
      </p>
      {fehler.length > 0 && (
        <div className="an-fehler" role="alert">
          <h3>Nicht hochgeladen</h3>
          <ul>
            {fehler.map((f) => (
              <li key={f}>{f}</li>
            ))}
          </ul>
        </div>
      )}

      <input
        ref={eingabe}
        type="file"
        hidden
        multiple
        accept=".json,.png,.zip"
        aria-label="Dateien mit deinen Angaben wählen"
        onChange={(e) => {
          gewaehlt(e.target.files);
          e.target.value = ''; // dieselbe Datei nochmals wählen können
        }}
      />

      <Dialog offen={wartet !== null} onSchliessen={() => setWartet(null)} titel="Vorhandene Dateien ersetzen?">
        <p>
          {wartet?.some(istZip)
            ? 'Jede Datei im ZIP ersetzt die vorhandene mit dem gleichen Namen.'
            : `Ersetzt wird ${aufzaehlen((wartet ?? []).map((d) => d.name).filter((n) => da[n as Name]))}.`}{' '}
          Die bisherige Fassung bleibt auf dem Server.
        </p>
        {verloren.length > 0 && <p className="an-warnung">Deine ungespeicherten Änderungen gehen dabei verloren: {aufzaehlen(verloren.map((d) => DATEI_NAMEN[d]))}.</p>}
        <DialogAktionen>
          <Button onClick={() => setWartet(null)}>Abbrechen</Button>
          <Button variante="primaer" onClick={() => wartet && void hochladen(wartet)}>
            Hochladen und ersetzen
          </Button>
        </DialogAktionen>
      </Dialog>
    </section>
  );
}

function betroffen(dateien: readonly File[]): Datei[] {
  if (dateien.some(istZip)) return ['lebenslauf', 'brief'];
  return (['lebenslauf', 'brief'] as const).filter((d) => dateien.some((f) => f.name === `${d}.json`));
}
