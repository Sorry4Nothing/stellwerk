import { useState, type FormEvent, type ReactNode } from 'react';
import { nachweisErgaenzen, nachweisVonHand, nachweisZustand, type Bewerbungsform, type NachweisEintrag } from '../../api';
import { Button, DatumFeld, Dialog, DialogAktionen, Segment, TextFeld, chZuIso, fehlerMeldung, isoZuCH, schweizerZeit, useToast } from '../../ui';
import { FORMEN, ORT_HINWEIS, alsAngaben, geaendert } from './logik';
import './nachweis.css';

interface Basis {
  jobId: number;
  /** Firma oder Titel, steht im Toast */
  name: string;
  onSchliessen: () => void;
  onGespeichert: () => void;
}

/** Formular im Dialog: speichert, zeigt den Fehler an Ort und behält die Eingaben. */
function Formular({ titel, knopf, speichern, onSchliessen, children }: { titel: string; knopf: string; speichern: () => Promise<void> | undefined; onSchliessen: () => void; children: ReactNode }) {
  const [laeuft, setLaeuft] = useState(false);
  const [fehler, setFehler] = useState('');
  async function absenden(e: FormEvent) {
    e.preventDefault();
    if (laeuft) return;
    const auftrag = speichern();
    if (!auftrag) return; // eine Eingabe fehlt, das Feld sagt es
    setLaeuft(true);
    setFehler('');
    try {
      await auftrag;
    } catch (err) {
      setFehler(fehlerMeldung(err));
      setLaeuft(false);
    }
  }
  return (
    <Dialog offen onSchliessen={onSchliessen} titel={titel}>
      <form className="nw-formular" onSubmit={(e) => void absenden(e)} noValidate>
        {children}
        {fehler && (
          <p className="feld-fehler" role="alert">
            {fehler}
          </p>
        )}
        <DialogAktionen>
          <Button onClick={onSchliessen}>Abbrechen</Button>
          <Button type="submit" variante="primaer" aria-busy={laeuft || undefined}>
            {laeuft ? 'Wird gespeichert' : knopf}
          </Button>
        </DialogAktionen>
      </form>
    </Dialog>
  );
}

/** Selbst verschickte Bewerbung mit Datum und Weg nachtragen oder korrigieren. */
export function VonHandDialog({ jobId, name, start, onSchliessen, onGespeichert, uhr = () => new Date() }: Basis & { start?: { datum: string; form?: Bewerbungsform }; uhr?: () => Date }) {
  const toast = useToast();
  const [datum, setDatum] = useState(isoZuCH(start?.datum ?? ''));
  const [form, setForm] = useState<Bewerbungsform | ''>(start?.form ?? '');
  const [versucht, setVersucht] = useState(false);
  const iso = chZuIso(datum);
  const datumFehler = !iso ? 'Trag den Tag ein, zum Beispiel 03.12.2026.' : iso > schweizerZeit(uhr()).datum ? 'Dieser Tag liegt in der Zukunft.' : undefined;

  function speichern() {
    setVersucht(true);
    if (!iso || datumFehler || !form) return undefined;
    return nachweisVonHand(jobId, iso, form).then(() => {
      toast.zeige({ text: `${name} zählt als verschickt am ${datum}.` });
      onGespeichert();
      onSchliessen();
    });
  }
  return (
    <Formular titel="Selbst verschickte Bewerbung" knopf="Bewerbung eintragen" speichern={speichern} onSchliessen={onSchliessen}>
      <p>Trag den Tag ein, an dem du dich bei {name} wirklich beworben hast. Falsche Angaben im Nachweis sind strafbar.</p>
      <DatumFeld label="Verschickt am" value={datum} onChange={setDatum} fehler={versucht ? datumFehler : undefined} />
      <Segment legende="Wie hast du dich beworben?" wert={form as Bewerbungsform} optionen={FORMEN} onChange={setForm} fehler={versucht && !form ? 'Wähl eine Form.' : undefined} />
    </Formular>
  );
}

const JA_NEIN = [
  { wert: 'nein', label: 'Nein' },
  { wert: 'ja', label: 'Ja' },
] as const;
const PENSUM = [
  { wert: 'vollzeit', label: 'Vollzeit' },
  { wert: 'teilzeit', label: 'Teilzeit' },
] as const;

/** Angaben, die der Job-Room verlangt und Stellwerk nicht sicher kennt. Unbeantwortetes bleibt offen. */
export function AngabenDialog({ e, ...basis }: Basis & { e: NachweisEintrag }) {
  const toast = useToast();
  const [a, setA] = useState(() => alsAngaben(e));
  const text = (feld: 'strasse' | 'plz_ort' | 'kontaktperson' | 'email' | 'link' | 'telefon' | 'absagegrund', label: string, typ = 'text', mehr: { maxLength?: number; hinweis?: string } = {}) => (
    <TextFeld label={label} type={typ} maxLength={200} {...mehr} autoComplete="off" value={a[feld] ?? ''} onChange={(ev) => setA({ ...a, [feld]: ev.target.value })} />
  );
  return (
    <Formular
      titel="Angaben ergänzen"
      knopf="Angaben speichern"
      onSchliessen={basis.onSchliessen}
      speichern={() =>
        nachweisErgaenzen(basis.jobId, geaendert(alsAngaben(e), a)).then(() => {
          toast.zeige({ text: `Angaben zu ${basis.name} gespeichert.` });
          basis.onGespeichert();
          basis.onSchliessen();
        })
      }
    >
      <Segment legende="Hat dir das RAV diese Stelle zugewiesen?" wert={(a.zuweisung_rav === null ? '' : a.zuweisung_rav ? 'ja' : 'nein') as 'ja'} optionen={JA_NEIN} onChange={(w: 'ja' | 'nein') => setA({ ...a, zuweisung_rav: w === 'ja' })} />
      <Segment legende="Für welches Pensum hast du dich beworben?" wert={(a.pensum ?? '') as 'vollzeit'} optionen={PENSUM} onChange={(pensum: 'vollzeit' | 'teilzeit') => setA({ ...a, pensum })} />
      <div className="nw-paar">
        {text('strasse', 'Strasse und Nr.')}
        {text('plz_ort', 'PLZ und Ort', 'text', { hinweis: ORT_HINWEIS })}
      </div>
      {text('kontaktperson', 'Kontaktperson (optional)')}
      <div className="nw-paar">
        {text('email', 'E-Mail', 'email')}
        {text('telefon', 'Telefonnummer', 'tel')}
      </div>
      {text('link', 'Link zum Online-Formular', 'url', { maxLength: 2000 })}
      {e.ergebnis === 'absage' && text('absagegrund', 'Absagegrund (optional)')}
    </Formular>
  );
}

/** Der Job-Room hat die Bewerbung nicht angenommen: festhalten, damit sie nicht vergessen geht. */
export function FehlschlagDialog({ jobId, name, onSchliessen, onGespeichert }: Basis) {
  const [grund, setGrund] = useState('');
  return (
    <Formular
      titel="Übertragung fehlgeschlagen"
      knopf="Als fehlgeschlagen merken"
      onSchliessen={onSchliessen}
      speichern={() =>
        nachweisZustand(jobId, 'fehlgeschlagen', grund).then(() => {
          onGespeichert();
          onSchliessen();
        })
      }
    >
      <p>{name} bleibt in der Liste, bis du die Bewerbung im Job-Room eingetragen hast.</p>
      <TextFeld label="Was ging nicht? (optional)" maxLength={200} value={grund} onChange={(e) => setGrund(e.target.value)} />
    </Formular>
  );
}
