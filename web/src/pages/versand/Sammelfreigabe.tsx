import { useEffect, useRef, useState, type FormEvent } from 'react';
import { versandFreigeben, type Bewerbung, type FreigabeErgebnis, type VersandUebersicht } from '../../api';
import { Button, Dialog, DialogAktionen, Haken, fehlerMeldung } from '../../ui';
import { formularHost } from './formularLogik';
import { istUngewiss, zeitLesen, type ZeitErgebnis, type Zeitwahl } from './logik';
import { ModusHinweis } from './Modus';
import { ZeitFelder } from './ZeitFelder';
import './versand.css';

interface Props {
  /** Geprüfte Bewerbungen beim Öffnen. Freigegeben wird genau dieser Stand, auch wenn die Liste dahinter nachlädt. */
  liste: readonly Bewerbung[];
  uebersicht: VersandUebersicht;
  onSchliessen: () => void;
  /** Der Stand der Bewerbungen kann sich geändert haben. */
  onFreigegeben: () => void;
  uhr: () => Date;
}

/** Mehrere geprüfte Bewerbungen zusammen freigeben. Der Dialog ist zugleich die Rückfrage: er nennt jede Firma und jeden Empfänger. */
export function Sammelfreigabe({ liste, uebersicht, onSchliessen, onFreigegeben, uhr }: Props) {
  const [zeilen] = useState(() => liste.map((b) => ({ id: b.id, firma: b.firma || b.titel, titel: b.titel, empfaenger: b.versand?.empfaenger ?? '', pruefsumme: b.versand?.pruefsumme ?? '' })));
  const [gewaehlt, setGewaehlt] = useState<ReadonlySet<number>>(new Set());
  const [wahl, setWahl] = useState<Zeitwahl>({ art: 'sofort', datum: '', zeit: '' });
  const [zeitFehler, setZeitFehler] = useState<ZeitErgebnis['fehler']>();
  const [fehler, setFehler] = useState('');
  const [laeuft, setLaeuft] = useState(false);
  const [fertig, setFertig] = useState<{ ergebnisse: FreigabeErgebnis[]; geplant: boolean } | 'ungewiss' | null>(null);
  const sperre = useRef(false);
  const ergebnis = useRef<HTMLParagraphElement>(null);
  const test = uebersicht.modus === 'test';
  const anzahl = gewaehlt.size;
  const waehlbar = zeilen.filter((z) => z.empfaenger && z.pruefsumme);
  const alle = waehlbar.length > 0 && anzahl === waehlbar.length;

  useEffect(() => {
    if (fertig) ergebnis.current?.focus();
  }, [fertig]);

  async function freigeben(e: FormEvent) {
    e.preventDefault();
    if (sperre.current) return;
    setFehler('');
    if (anzahl === 0) return setFehler('Wähl mindestens eine Bewerbung aus.');
    const z = zeitLesen(wahl, uhr());
    setZeitFehler(z.fehler);
    if (!z.zeit) return;
    sperre.current = true;
    setLaeuft(true);
    try {
      const eintraege = zeilen.filter((x) => gewaehlt.has(x.id)).map((x) => ({ job_id: x.id, pruefsumme: x.pruefsumme }));
      setFertig({ ergebnisse: await versandFreigeben(eintraege, z.zeit), geplant: z.zeit.datum !== null });
      onFreigegeben();
    } catch (f) {
      if (istUngewiss(f)) {
        setFertig('ungewiss'); // nicht nochmals anbieten: ein Teil kann schon unterwegs sein
        onFreigegeben();
      } else setFehler(fehlerMeldung(f));
    } finally {
      sperre.current = false;
      setLaeuft(false);
    }
  }

  const zu = () => !sperre.current && onSchliessen();
  // Ein Formular bekommt im Testbetrieb einen Testlauf, keine Testmail.
  const testlauf = test && zeilen.some((z) => gewaehlt.has(z.id) && formularHost(z.empfaenger));
  const [einzahl, mehrzahl] = testlauf ? ['Test', 'Tests'] : test ? ['Testmail', 'Testmails'] : ['Bewerbung', 'Bewerbungen'];
  const wort = `${anzahl} ${anzahl === 1 ? einzahl : mehrzahl}`;

  if (fertig) {
    const ergebnisse = fertig === 'ungewiss' ? [] : fertig.ergebnisse;
    const gut = ergebnisse.filter((x) => x.ok && gewaehlt.has(x.job_id)).length;
    return (
      <Dialog offen onSchliessen={zu} titel="Ergebnis der Freigabe">
        <p ref={ergebnis} tabIndex={-1}>
          {fertig === 'ungewiss'
            ? 'Der Server hat nicht klar geantwortet. Es ist nicht sicher, welche Bewerbungen freigegeben sind. Schau den Stand auf «Bewerbungen» an, bevor du etwas nochmals freigibst.'
            : `${gut} von ${anzahl} ${fertig.geplant ? 'geplant' : 'freigegeben'}.`}
        </p>
        {fertig !== 'ungewiss' && (
          <ul className="vs-auswahl">
            {zeilen
              .filter((z) => gewaehlt.has(z.id))
              .map((z) => {
                const e = ergebnisse.find((x) => x.job_id === z.id);
                return (
                  <li key={z.id}>
                    <strong>{z.firma}</strong>
                    <span className={e?.ok ? 'vs-leise' : 'vs-warnung'}>
                      {e?.ok ? (fertig.geplant ? 'Geplant' : 'Freigegeben') : `Nicht freigegeben: ${e?.fehler || 'Der Server hat dazu nichts gemeldet.'}`}
                    </span>
                  </li>
                );
              })}
          </ul>
        )}
        <DialogAktionen>
          <Button onClick={zu}>Schliessen</Button>
        </DialogAktionen>
      </Dialog>
    );
  }

  return (
    <Dialog offen onSchliessen={zu} titel="Bewerbungen zusammen freigeben">
      <form className="vs-stapel" onSubmit={(e) => void freigeben(e)} noValidate>
        <ModusHinweis modus={uebersicht.modus} eingerichtet={uebersicht.eingerichtet} />
        <fieldset className="vs-gruppe" disabled={laeuft}>
          <legend className="nur-screenreader">Welche Bewerbungen</legend>
          <Haken checked={alle} onChange={(an) => setGewaehlt(new Set(an ? waehlbar.map((z) => z.id) : []))}>
            Alle auswählen
          </Haken>
          <ul className="vs-auswahl">
            {zeilen.map((z) => (
              <li key={z.id}>
                <Haken
                  checked={gewaehlt.has(z.id)}
                  disabled={!z.empfaenger || !z.pruefsumme}
                  onChange={(an) => {
                    const n = new Set(gewaehlt);
                    if (an) n.add(z.id);
                    else n.delete(z.id);
                    setGewaehlt(n);
                  }}
                >
                  <span className="vs-auswahl-text">
                    <span>{z.firma}</span>
                    <Empfaenger adresse={z.empfaenger} />
                    {z.titel !== z.firma && <small>{z.titel}</small>}
                  </span>
                </Haken>
              </li>
            ))}
          </ul>
        </fieldset>
        <ZeitFelder
          wahl={wahl}
          onChange={(w) => {
            setWahl(w);
            setZeitFehler(undefined);
          }}
          fehler={zeitFehler}
          gesperrt={laeuft}
        />
        {!test && wahl.art === 'sofort' && <p className="vs-leise">Verschickte Bewerbungen kannst du nicht zurückholen.</p>}
        {fehler && (
          <p className="vs-fehler" role="alert">
            {fehler}
          </p>
        )}
        <DialogAktionen>
          <Button onClick={zu} disabled={laeuft}>
            Abbrechen
          </Button>
          <Button type="submit" variante="primaer" disabled={laeuft}>
            {laeuft ? 'Wird freigegeben' : `${wort} ${wahl.art === 'spaeter' ? 'planen' : testlauf ? 'jetzt starten' : 'jetzt verschicken'}`}
          </Button>
        </DialogAktionen>
      </form>
    </Dialog>
  );
}

function Empfaenger({ adresse }: { adresse: string }) {
  const host = formularHost(adresse);
  return (
    <small className="vs-adresse" title={host ? adresse : undefined}>
      {host ? `Online-Formular auf ${host}` : adresse || 'Kein bestätigter Empfänger'}
    </small>
  );
}
