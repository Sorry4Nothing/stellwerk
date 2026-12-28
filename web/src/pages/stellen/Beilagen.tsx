// Beilagen einer Bewerbung wählen und alles zu einer PDF zusammenfügen. Die Dateien liegen in der Ablage (STELLWERK_ABLAGE).
import { useRef, useState } from 'react';
import { ablageLesen, beilagenLesen, beilagenSetzen, bewerbungBauen, bewerbungUrl, useApi, type Ablage, type BeilagenWahl, type BewerbungPdf } from '../../api';
import { Button, FehlerZustand, Skeleton, dateigroesse, fehlerMeldung, zahl } from '../../ui';
import { BeilagenHaken } from './BeilagenHaken';

export function BeilagenBlock({ jobId, version }: { jobId: number; version: number }) {
  const ablage = useApi((signal) => ablageLesen({ signal }));
  const wahl = useApi((signal) => beilagenLesen(jobId, { signal }), [jobId]);

  // Ohne eingerichtete Ablage gibt es nichts zu wählen: Anschreiben und Lebenslauf lädst du oben.
  if (ablage.zustand === 'fertig' && !ablage.daten.eingerichtet) return null;
  return (
    <section className="stellen-beilagen" aria-labelledby="stellen-beilagen-titel">
      <h3 id="stellen-beilagen-titel">Beilagen</h3>
      {ablage.zustand === 'fehler' ? (
        <FehlerZustand titel="Beilagen nicht geladen" fehler={ablage.fehler} onNochmals={ablage.neuLaden} />
      ) : wahl.zustand === 'fehler' ? (
        <FehlerZustand titel="Beilagen nicht geladen" fehler={wahl.fehler} onNochmals={wahl.neuLaden} />
      ) : ablage.zustand === 'laden' || wahl.zustand === 'laden' ? (
        <Skeleton anzahl={2} />
      ) : (
        <Inhalt jobId={jobId} version={version} ablage={ablage.daten} start={wahl.daten} onPruefen={ablage.neuLaden} />
      )}
    </section>
  );
}

function Inhalt({ jobId, version, ablage, start, onPruefen }: { jobId: number; version: number; ablage: Ablage; start: BeilagenWahl; onPruefen: () => void }) {
  const [wahl, setWahl] = useState(start);
  const [arbeit, setArbeit] = useState<'speichern' | 'bauen' | null>(null);
  const [fehler, setFehler] = useState('');
  const [fertig, setFertig] = useState<BewerbungPdf | null>(null);
  // Schnelle Klicks gehen der Reihe nach an den Server, angezeigt wird nur die Antwort auf den letzten.
  const reihe = useRef<Promise<unknown>>(Promise.resolve());
  const letzter = useRef(0);
  const gespeichert = useRef(start);

  async function setzen(namen: string[] | null) {
    if (arbeit === 'bauen') return;
    const nr = ++letzter.current;
    if (namen) setWahl({ namen, herkunft: 'eigene' }); // der Haken reagiert sofort
    setFertig(null); // die PDF passt nicht mehr zur Wahl
    setFehler('');
    setArbeit('speichern');
    const anfrage = reihe.current.then(() => beilagenSetzen(jobId, namen));
    reihe.current = anfrage.catch(() => undefined);
    try {
      gespeichert.current = await anfrage;
    } catch (e) {
      if (nr === letzter.current) setFehler(`${fehlerMeldung(e)} Die letzte Änderung ist nicht gespeichert.`);
    }
    if (nr === letzter.current) {
      setWahl(gespeichert.current);
      setArbeit(null);
    }
  }

  async function bauen() {
    if (arbeit) return;
    setFertig(null);
    setFehler('');
    setArbeit('bauen');
    try {
      setFertig(await bewerbungBauen(jobId, version));
    } catch (e) {
      setFehler(fehlerMeldung(e));
    } finally {
      setArbeit(null);
    }
  }

  return (
    <>
      {ablage.erreichbar ? (
        <>
          {wahl.herkunft === 'standard' && <p className="stellen-gedaempft">Standard für IT-Stellen aus den Einstellungen.</p>}
          <BeilagenHaken beilagen={ablage.beilagen} gewaehlt={wahl.namen} onChange={(namen) => void setzen(namen)} />
        </>
      ) : (
        <div className="stellen-hinweisbox" role="status">
          <p>Die Ablage ist nicht erreichbar. {wahl.namen.length > 0 ? `Gewählt: ${wahl.namen.join(', ')}.` : 'Beilagen kannst du gerade nicht wählen.'}</p>
        </div>
      )}
      {ablage.offen > 0 && (
        <p className="stellen-gedaempft">
          {ablage.offen === 1 ? '1 Dossier wartet' : `${zahl(ablage.offen)} Dossiers warten`} auf die Kopie in die Ablage. Stellwerk holt sie von selbst nach.
        </p>
      )}
      {ablage.erreichbar && ablage.fehler && <p className="stellen-gedaempft">{ablage.fehler}</p>}
      {fehler && (
        <p className="stellen-dialogfehler" role="alert">
          {fehler}
        </p>
      )}
      <div className="stellen-aktionen">
        {ablage.erreichbar ? (
          <Button onClick={() => void bauen()} aria-disabled={arbeit !== null || undefined}>
            {arbeit === 'bauen' ? 'PDF wird erstellt' : 'Bewerbung als PDF erstellen'}
          </Button>
        ) : (
          <Button onClick={onPruefen}>Ablage nochmals prüfen</Button>
        )}
        {ablage.erreichbar && wahl.herkunft === 'eigene' && (
          <Button onClick={() => void setzen(null)} aria-disabled={arbeit !== null || undefined}>
            Standard verwenden
          </Button>
        )}
      </div>
      <div role="status">
        {fertig && (
          <>
            <p>
              <a href={bewerbungUrl(jobId, version)} download>
                Bewerbung laden
              </a>{' '}
              (PDF, {dateigroesse(fertig.groesse)}, {fertig.beilagen.length === 0 ? 'ohne Beilagen' : fertig.beilagen.length === 1 ? '1 Beilage' : `${fertig.beilagen.length} Beilagen`})
            </p>
            {fertig.gross && (
              <p className="stellen-hinweisbox">Die Datei ist gross. Viele Postfächer lehnen Mails ab 10 MB ab. Wähl weniger oder kleinere Beilagen.</p>
            )}
          </>
        )}
      </div>
    </>
  );
}
