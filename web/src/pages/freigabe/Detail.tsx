// Ein Anschreiben prüfen: links das PDF, rechts der nächste Schritt und die Texte.
// Freigegeben wird genau der gespeicherte Stand, den das PDF zeigt. Was im Formular noch nicht gespeichert ist, liegt
// als Entwurf darüber und bleibt beim Nachladen stehen.
import { useEffect, useRef, useState, type FormEvent, type MouseEvent, type ReactNode } from 'react';
import { Link, useParams } from 'react-router';
import {
  anschreibenAendern,
  anschreibenFreigeben,
  anschreibenLesen,
  anschreibenSchreiben,
  anschreibenVerwerfen,
  dossierAnsichtUrl,
  inseratTextSetzen,
  jobLesen,
  useApi,
  useTakt,
  type AnschreibenAenderung,
  type AnschreibenDetail,
  type JobDetail,
} from '../../api';
import {
  Button,
  ButtonLink,
  Dialog,
  DialogAktionen,
  FehlerZustand,
  Fehlerseite,
  STATUS_NAMEN,
  Skeleton,
  TextBereich,
  UngespeichertWarnung,
  datumZeitCH,
  fehlerMeldung,
  useSeitentitel,
} from '../../ui';
import { AussenLink } from '../stellen/Bausteine';
import { sichereAdresse } from '../stellen/filter';
import { istUngewiss } from '../versand/logik';
import { Beilagen } from './Beilagen';
import { Texte } from './Texte';
import { ZustandAnzeige } from './Zustand';
import { aenderungVon, werteMit, type Werte } from './logik';
import './freigabe.css';

const NACHLADEN_MS = 3000;

export default function FreigabeDetailSeite() {
  const id = Number(useParams().id);
  useSeitentitel('Anschreiben prüfen');
  const stand = useApi(
    async (signal) => {
      const [job, anschreiben] = await Promise.all([jobLesen(id, { signal }), anschreibenLesen(id, { signal })]);
      return { job, anschreiben };
    },
    [id],
  );

  if (!Number.isInteger(id) || id < 1 || (stand.zustand === 'fehler' && stand.fehler.status === 404)) {
    return (
      <Fehlerseite
        code="404"
        gleis="ring"
        titel="Diese Stelle ist nicht mehr da"
        text="Sie wurde gelöscht oder nie gespeichert. Darum gibt es dazu auch kein Anschreiben."
        aktionen={
          <ButtonLink to="/freigabe" variante="primaer">
            Zur Freigabe-Liste
          </ButtonLink>
        }
      />
    );
  }
  if (stand.zustand === 'fertig') return <Inhalt key={id} job={stand.daten.job} start={stand.daten.anschreiben} />;
  return (
    <>
      <div className="seitenkopf">
        <h1>Anschreiben prüfen</h1>
      </div>
      {stand.zustand === 'laden' ? <Skeleton art="karte" anzahl={3} /> : <FehlerZustand titel="Anschreiben nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />}
    </>
  );
}

type Arbeit = 'speichern' | 'schreiben' | 'freigeben' | 'verwerfen' | 'inserat' | 'laden';
type Frage = { art: 'verwerfen' } | { art: 'neu'; teil: 'einstieg' | 'firmensatz' };
const TEIL_NAMEN = { einstieg: 'Einstieg', firmensatz: 'Satz zur Firma' };

/** Meldung, sobald das Schreiben im Hintergrund fertig ist. */
const fertigText = (a: AnschreibenDetail) =>
  a.zustand === 'fehler' ? 'Das Anschreiben ist nicht fertig geworden.' : a.zustand !== 'entwurf' ? '' : a.grund ? 'Das Schreiben ist beendet. Lies den Hinweis.' : 'Das Anschreiben ist fertig.';

function Inhalt({ job, start }: { job: JobDetail; start: AnschreibenDetail }) {
  const [a, setA] = useState(start);
  const [entwurf, setEntwurf] = useState<Partial<Werte>>({});
  const [inseratText, setInseratText] = useState('');
  const [inseratFehlt, setInseratFehlt] = useState(false);
  const [arbeit, setArbeit] = useState<Arbeit | null>(null);
  const [fehler, setFehler] = useState('');
  const [meldung, setMeldung] = useState('');
  /** Der letzte Auftrag blieb ohne klare Antwort und der Stand liess sich nicht nachlesen: zuerst neu laden. */
  const [ungewiss, setUngewiss] = useState(false);
  const [keinKontakt, setKeinKontakt] = useState(false);
  const [frage, setFrage] = useState<Frage | null>(null);
  const [fokus, setFokus] = useState(0);

  const schrittTitel = useRef<HTMLHeadingElement>(null);
  const inseratFeld = useRef<HTMLFormElement>(null);
  const sperre = useRef(false); // sofort wirksam, nicht erst beim nächsten Zeichnen: ein Doppelklick löst nichts doppelt aus
  const fassung = useRef(0);

  const w = werteMit(entwurf, a);
  const aenderung = aenderungVon(entwurf, a);
  const geaendert = Object.keys(aenderung).length > 0;
  const laeuft = a.zustand === 'laeuft';
  const freigegeben = a.zustand === 'freigegeben';
  const schonBeworben = job.status !== 'gefunden' && job.status !== 'dossier_bereit';
  const leer = a.zustand === '' || a.zustand === 'verworfen';
  const beschaeftigt = arbeit !== null;
  /** Texte gibt es, sobald etwas geschrieben ist. Ohne Modell schreibt sie der Nutzer von Anfang an selbst. */
  const zeigtTexte = !leer || (a.bereit && !a.modell && !schonBeworben);
  const kannSchreiben = a.bereit && a.modell && a.inserat_ok;
  const inserat = job.fundorte?.map((f) => sichereAdresse(f.url)).find((u) => u !== null);
  const sperren = a.sperren ?? [];

  // Nach einem Schritt verschwindet sein Knopf: der Fokus geht auf die Überschrift des nächsten.
  useEffect(() => {
    if (fokus > 0) schrittTitel.current?.focus();
  }, [fokus]);

  function uebernehmen(neu: AnschreibenDetail) {
    fassung.current++;
    setA(neu);
    if (laeuft && neu.zustand !== 'laeuft') setMeldung(fertigText(neu));
    setUngewiss(false);
    setKeinKontakt(false);
  }

  useTakt(laeuft ? NACHLADEN_MS : undefined, () => {
    if (sperre.current) return;
    const vorher = fassung.current;
    anschreibenLesen(job.id).then(
      (neu) => vorher === fassung.current && uebernehmen(neu),
      () => setKeinKontakt(true),
    );
  });

  /** Ein Auftrag zugleich. Nach jedem Fehler gilt, was der Server jetzt sagt, nie eine Annahme. */
  async function ausfuehren(art: Arbeit, auftrag: () => Promise<void>) {
    if (sperre.current) return;
    sperre.current = true;
    setArbeit(art);
    setFehler('');
    setMeldung('');
    try {
      await auftrag();
    } catch (e) {
      const text = fehlerMeldung(e, 'Der Server hat nicht geantwortet.');
      try {
        uebernehmen(await anschreibenLesen(job.id));
        setFehler(istUngewiss(e) ? `${text} Der Stand auf dieser Seite ist neu geladen.` : text);
      } catch {
        setUngewiss(istUngewiss(e));
        setFehler(istUngewiss(e) ? `${text} Es ist nicht klar, ob der Auftrag angekommen ist. Lade den Stand neu, bevor du weitermachst.` : text);
      }
    } finally {
      sperre.current = false;
      setArbeit(null);
      setFrage(null);
      setFokus((n) => n + 1);
    }
  }

  /** Die Texte sind danach gespeichert, auch wenn das PDF nicht entstand: dann steht der Grund beim Schritt. */
  async function drucken(aenderung: AnschreibenAenderung, text: string) {
    const neu = await anschreibenAendern(job.id, aenderung);
    uebernehmen(neu);
    if (neu.zustand === 'entwurf' && neu.dossier_version > 0) setMeldung(text);
  }

  const speichern = () =>
    void ausfuehren('speichern', async () => {
      await drucken(aenderung, 'Gespeichert. Das PDF ist neu.');
      setEntwurf({});
    });

  /** Baut das PDF mit den gespeicherten Texten und den neuesten Angaben neu. */
  const neuBauen = () => void ausfuehren('speichern', () => drucken({}, 'Das PDF ist neu erstellt.'));

  const schreiben = (teil: '' | 'einstieg' | 'firmensatz' = '') =>
    void ausfuehren('schreiben', async () => {
      uebernehmen(await anschreibenSchreiben(job.id, teil));
      // Der Entwurf würde den neuen Text verdecken.
      if (teil) setEntwurf((e) => ({ ...e, [teil]: undefined }));
    });

  function neuSchreiben(teil: 'einstieg' | 'firmensatz') {
    if (freigegeben || a[teil].von === 'hand' || aenderung[teil] !== undefined) setFrage({ art: 'neu', teil });
    else schreiben(teil);
  }

  function freigeben(e: MouseEvent) {
    // Der zweite Klick eines Doppelklicks auf «Speichern» landet sonst auf diesem Knopf und gibt etwas Ungelesenes frei.
    if (e.detail > 1) return;
    if (sperren.length > 0 || !a.pruefsumme) {
      setFehler(sperren.length > 0 ? `Noch nicht freigegeben. Zuerst erledigen: ${sperren.join(', ')}.` : 'Noch nicht freigegeben. Es gibt noch kein PDF, das du freigeben kannst.');
      return;
    }
    void ausfuehren('freigeben', async () => {
      uebernehmen(await anschreibenFreigeben(job.id, a.pruefsumme));
      setMeldung('Freigegeben.');
    });
  }

  const verwerfen = () =>
    void ausfuehren('verwerfen', async () => {
      uebernehmen(await anschreibenVerwerfen(job.id));
      setEntwurf({});
      setMeldung('Das Anschreiben ist verworfen.');
    });

  function inseratSpeichern(e: FormEvent) {
    e.preventDefault();
    const text = inseratText.trim();
    setInseratFehlt(!text);
    if (!text) {
      inseratFeld.current?.querySelector('textarea')?.focus();
      return;
    }
    void ausfuehren('inserat', async () => {
      uebernehmen(await inseratTextSetzen(job.id, text));
      setInseratText('');
      setMeldung('Der Inserat-Text ist gespeichert.');
    });
  }

  const standLaden = () => void ausfuehren('laden', async () => uebernehmen(await anschreibenLesen(job.id)));

  const verwerfenKnopf = (
    <Button onClick={() => setFrage({ art: 'verwerfen' })} disabled={beschaeftigt}>
      Anschreiben verwerfen
    </Button>
  );

  function schritt(): { titel: string; inhalt: ReactNode } {
    if (ungewiss) {
      return {
        titel: 'Stand unklar',
        inhalt: (
          <Button onClick={standLaden} disabled={beschaeftigt}>
            Stand neu laden
          </Button>
        ),
      };
    }
    if (laeuft) {
      return {
        titel: 'Wird geschrieben',
        inhalt: (
          <>
            <p className="fg-leise">Das lokale Modell schreibt und prüft den Text. Das kann ein paar Minuten dauern. Du kannst die Seite verlassen.</p>
            {verwerfenKnopf}
          </>
        ),
      };
    }
    if (schonBeworben) {
      return { titel: 'Nichts freizugeben', inhalt: <p>Diese Stelle steht auf «{STATUS_NAMEN[job.status]}». Das Anschreiben lässt sich darum nicht mehr ändern.</p> };
    }
    if (geaendert) {
      return {
        titel: 'Änderungen speichern',
        inhalt: (
          <>
            <p className="fg-leise">{freigegeben ? 'Speichern hebt deine Freigabe auf. Danach gibst du das neue PDF frei.' : 'Freigeben kannst du erst, wenn die Änderung gespeichert ist und im PDF steht.'}</p>
            <div className="fg-knoepfe">
              <Button variante="primaer" onClick={speichern} disabled={beschaeftigt}>
                {arbeit === 'speichern' ? 'PDF wird erstellt' : freigegeben ? 'Speichern und Freigabe aufheben' : 'Speichern und PDF erstellen'}
              </Button>
              <Button
                onClick={() => {
                  setEntwurf({});
                  setFehler('');
                  setFokus((n) => n + 1);
                }}
                disabled={beschaeftigt}
              >
                Änderungen verwerfen
              </Button>
            </div>
          </>
        ),
      };
    }
    if (!a.bereit && (leer || a.zustand === 'fehler')) {
      return {
        titel: 'Noch nicht bereit',
        inhalt: (
          <>
            <p>{a.fehlt}</p>
            <ButtonLink to="/einstellungen/angaben">Zu «Meine Angaben»</ButtonLink>
          </>
        ),
      };
    }
    if (leer) {
      if (!a.modell && a.einstieg.text) {
        return {
          titel: 'Verworfen',
          inhalt: (
            <>
              <p className="fg-leise">Deine Texte sind noch da. Ändere sie unten, oder erstelle das PDF gleich mit ihnen.</p>
              <Button variante="primaer" onClick={neuBauen} disabled={beschaeftigt}>
                {arbeit === 'speichern' ? 'PDF wird erstellt' : 'PDF erstellen'}
              </Button>
            </>
          ),
        };
      }
      if (!a.modell) return { titel: 'Selbst schreiben', inhalt: <p className="fg-leise">Auf dem Server ist kein lokales Modell eingerichtet. Trag Einstieg und Satz zur Firma selbst ein und speichere, dann entsteht das PDF.</p> };
      if (!a.inserat_ok) return { titel: 'Zuerst den Inserat-Text einfügen', inhalt: <p className="fg-leise">Ohne den Originaltext schreibt Stellwerk nichts, damit nichts erfunden ist.</p> };
      return {
        titel: a.zustand === 'verworfen' ? 'Verworfen' : 'Anschreiben schreiben',
        inhalt: (
          <>
            <p className="fg-leise">Das lokale Modell schreibt Einstieg und Satz zur Firma. Der Rest kommt aus deinen Angaben. Das kann ein paar Minuten dauern.</p>
            <Button variante="primaer" onClick={() => schreiben()} disabled={beschaeftigt}>
              {arbeit === 'schreiben' ? 'Wird gestartet' : a.zustand === 'verworfen' ? 'Neu anfangen' : 'Anschreiben schreiben'}
            </Button>
          </>
        ),
      };
    }
    if (a.zustand === 'fehler') {
      const hatText = a.einstieg.von !== '';
      return {
        titel: 'Nicht fertig geworden',
        inhalt: (
          <>
            <p>{a.grund || 'Der Grund ist nicht bekannt.'}</p>
            <div className="fg-knoepfe">
              {(hatText || !a.modell) && (
                <Button variante="primaer" onClick={neuBauen} disabled={beschaeftigt}>
                  {arbeit === 'speichern' ? 'PDF wird erstellt' : 'PDF nochmals erstellen'}
                </Button>
              )}
              {kannSchreiben && (
                <Button variante={hatText ? 'sekundaer' : 'primaer'} onClick={() => schreiben()} disabled={beschaeftigt}>
                  {arbeit === 'schreiben' ? 'Wird gestartet' : 'Nochmals schreiben lassen'}
                </Button>
              )}
              {verwerfenKnopf}
            </div>
          </>
        ),
      };
    }
    if (freigegeben) {
      return {
        titel: 'Freigegeben',
        inhalt: (
          <>
            <p>
              {a.freigegeben_am && `Freigegeben am ${datumZeitCH(a.freigegeben_am)}. `}Verschickt ist noch nichts. Jede Änderung hebt die Freigabe auf.
            </p>
            <div className="fg-knoepfe">
              <ButtonLink to={`/bewerbungen/${job.id}/versand`} variante="primaer">
                Weiter zum Verschicken
              </ButtonLink>
              {verwerfenKnopf}
            </div>
          </>
        ),
      };
    }
    return {
      titel: 'Prüfen und freigeben',
      inhalt: (
        <>
          {sperren.length > 0 ? (
            <div>
              <p className="fg-warnung">Vor der Freigabe erledigen:</p>
              <ul className="fg-sperren">
                {sperren.map((s) => (
                  <li key={s}>{s}</li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="fg-leise">Lies das PDF. Du gibst genau diese Fassung frei, verschickt wird damit noch nichts.</p>
          )}
          <div className="fg-knoepfe">
            <Button variante={sperren.length > 0 ? 'sekundaer' : 'primaer'} onClick={freigeben} disabled={beschaeftigt}>
              {arbeit === 'freigeben' ? 'Wird freigegeben' : 'Freigeben'}
            </Button>
            {/* Veraltet hat die Karte «Mit neuen Angaben erzeugen» denselben Knopf. */}
            {a.bereit && !a.veraltet && (
              <Button onClick={neuBauen} disabled={beschaeftigt}>
                {arbeit === 'speichern' ? 'PDF wird erstellt' : 'PDF neu erstellen'}
              </Button>
            )}
            {verwerfenKnopf}
          </div>
        </>
      ),
    };
  }

  const s = schritt();
  const beilagen = (
    <Beilagen
      a={a}
      nurLesen={schonBeworben}
      onGeaendert={() => {
        const vorher = fassung.current;
        anschreibenLesen(job.id).then(
          (neu) => !sperre.current && vorher === fassung.current && uebernehmen(neu),
          () => undefined, // die Wahl ist gespeichert, der Stand kommt beim nächsten Schritt
        );
      }}
    />
  );

  return (
    <>
      <div className="seitenkopf">
        <div>
          <h1>Anschreiben prüfen</h1>
          <p className="fg-leise">
            <Link to={`/stellen/${job.id}`}>{job.titel}</Link>
            {job.firma && `, ${job.firma}`}
          </p>
        </div>
        <ButtonLink to="/freigabe">Zur Freigabe-Liste</ButtonLink>
      </div>

      <div className="fg-seite">
        <section className="fg-pdf" aria-label="PDF">
          {a.dossier_version > 0 ? (
            <>
              {/* key: ein neuer Rahmen je Fassung lädt das neue PDF und legt keinen Eintrag für «Zurück» an. */}
              <iframe key={a.dossier_version} src={dossierAnsichtUrl(job.id, a.dossier_version)} title={`Bewerbung als PDF, Fassung ${a.dossier_version}`} />
              <p className="fg-leise">
                {geaendert && 'Das PDF zeigt noch den gespeicherten Stand. '}
                <AussenLink href={dossierAnsichtUrl(job.id, a.dossier_version)}>PDF in neuem Tab öffnen</AussenLink>
              </p>
              {a.absaetze?.length > 0 && (
                <details>
                  <summary>Brief als Text lesen</summary>
                  <div className="fg-brief">
                    <p>{a.betreff}</p>
                    <p>{a.anrede}</p>
                    {a.absaetze.map((t, i) => (
                      <p key={i}>{t}</p>
                    ))}
                  </div>
                </details>
              )}
            </>
          ) : (
            <p className="fg-kein-pdf">{laeuft ? 'Das PDF entsteht, sobald der Text fertig ist.' : 'Es gibt noch kein PDF.'}</p>
          )}
        </section>

        <div className="fg-rechts">
          <section className={geaendert ? 'karte fg-stapel fg-klebt' : 'karte fg-stapel'} aria-labelledby="fg-schritt">
            <div role="status">
              <ZustandAnzeige zustand={a.zustand} />
            </div>
            <h2 id="fg-schritt" ref={schrittTitel} tabIndex={-1}>
              {s.titel}
            </h2>
            {fehler && (
              <p className="fg-fehler" role="alert">
                {fehler}
              </p>
            )}
            <p className={meldung || arbeit === 'speichern' ? 'fg-leise' : 'nur-screenreader'} role="status">
              {arbeit === 'speichern' ? 'Das kann ein paar Sekunden dauern.' : meldung}
            </p>
            {a.zustand === 'entwurf' && a.grund && !schonBeworben && !ungewiss && <p className="fg-warnung">{a.grund}</p>}
            {keinKontakt && <p className="fg-leise">Der Server antwortet gerade nicht. Dieser Stand kann veraltet sein.</p>}
            {/* key: der Knopf des nächsten Schritts ist nie derselbe wie der eben gedrückte. */}
            <div key={s.titel} className="fg-stapel">
              {s.inhalt}
            </div>
          </section>

          {a.veraltet && !leer && !laeuft && !schonBeworben && !ungewiss && (
            <section className="fg-hinweis fg-stapel" aria-labelledby="fg-veraltet">
              <h2 id="fg-veraltet">Deine Angaben haben sich geändert</h2>
              <p>Dieses PDF beruht noch auf den alten. Texte, die du von Hand geändert hast, bleiben.{freigegeben && ' Neu erzeugen hebt die Freigabe auf.'}</p>
              <Button onClick={neuBauen} disabled={beschaeftigt}>
                Mit neuen Angaben erzeugen
              </Button>
            </section>
          )}

          {!a.bereit && !leer && a.zustand !== 'fehler' && (
            <p className="fg-hinweis">
              Neue PDF gehen gerade nicht: {a.fehlt} <Link to="/einstellungen/angaben">Zu «Meine Angaben»</Link>
            </p>
          )}

          {!a.inserat_ok && !laeuft && !schonBeworben && (
            <form ref={inseratFeld} className="karte fg-stapel" onSubmit={inseratSpeichern} noValidate aria-labelledby="fg-inserat">
              <h2 id="fg-inserat">Inserat-Text fehlt</h2>
              <p className="fg-leise">Öffne das Inserat, kopiere den ganzen Text und füg ihn hier ein.</p>
              {inserat && (
                <p>
                  <AussenLink href={inserat}>Inserat öffnen</AussenLink>
                </p>
              )}
              <TextBereich
                label="Originaltext des Inserats"
                rows={8}
                value={inseratText}
                readOnly={beschaeftigt}
                fehler={inseratFehlt && !inseratText.trim() ? 'Füg den Text des Inserats ein.' : undefined}
                onChange={(e) => setInseratText(e.target.value)}
              />
              <Button type="submit" disabled={beschaeftigt}>
                {arbeit === 'inserat' ? 'Wird gespeichert' : 'Inserat-Text speichern'}
              </Button>
            </form>
          )}

          {/* Was das Inserat verlangt, gehört vor die Texte: weiter unten ginge es bei der Freigabe unter. */}
          {a.beilagen?.verlangt && beilagen}

          {zeigtTexte && (
            <Texte
              a={a}
              w={w}
              gesperrt={beschaeftigt || laeuft || schonBeworben || ungewiss}
              onChange={(t) => {
                setEntwurf((e) => ({ ...e, ...t }));
                setMeldung('');
              }}
              onNeuSchreiben={kannSchreiben && !leer && !schonBeworben ? neuSchreiben : undefined}
            />
          )}

          {!a.beilagen?.verlangt && beilagen}

          {a.inserat && (
            <details className="karte fg-inserat">
              <summary>Ganzes Inserat lesen</summary>
              <p className="fg-inserat-text">{a.inserat}</p>
            </details>
          )}
        </div>
      </div>

      <Dialog offen={frage?.art === 'verwerfen'} onSchliessen={() => !sperre.current && setFrage(null)} titel="Anschreiben verwerfen?">
        <p>
          Für {job.firma || job.titel} gibt es danach kein Anschreiben zur Freigabe mehr.{freigegeben && ' Deine Freigabe ist damit aufgehoben.'} Du kannst jederzeit neu anfangen.
        </p>
        <DialogAktionen>
          <Button onClick={() => setFrage(null)} disabled={beschaeftigt}>
            Abbrechen
          </Button>
          <Button variante="gefaehrlich" onClick={verwerfen} disabled={beschaeftigt}>
            {arbeit === 'verwerfen' ? 'Wird verworfen' : 'Anschreiben verwerfen'}
          </Button>
        </DialogAktionen>
      </Dialog>

      <Dialog offen={frage?.art === 'neu'} onSchliessen={() => !sperre.current && setFrage(null)} titel="Text ersetzen?">
        {frage?.art === 'neu' && (
          <>
            <p>
              {(a[frage.teil].von === 'hand' || aenderung[frage.teil] !== undefined) && `«${TEIL_NAMEN[frage.teil]}» hast du selbst geschrieben. Das Modell ersetzt deinen Text. `}
              {freigegeben && 'Deine Freigabe ist damit aufgehoben.'}
            </p>
            <DialogAktionen>
              <Button onClick={() => setFrage(null)} disabled={beschaeftigt}>
                Abbrechen
              </Button>
              <Button variante="primaer" onClick={() => schreiben(frage.teil)} disabled={beschaeftigt}>
                Neu schreiben lassen
              </Button>
            </DialogAktionen>
          </>
        )}
      </Dialog>

      <UngespeichertWarnung aktiv={geaendert || inseratText.trim() !== ''} text="Deine Änderungen an diesem Anschreiben sind noch nicht gespeichert. Gehst du weg, sind sie verloren." />
    </>
  );
}
