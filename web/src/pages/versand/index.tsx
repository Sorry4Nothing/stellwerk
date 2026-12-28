// Prüfansicht: Empfänger, Betreff, Text, Dateien und Zeitpunkt einer Bewerbung auf einer Seite.
// Rechts steht immer genau ein nächster Schritt: zuerst «Als geprüft speichern», danach die Freigabe.
// Wer nach dem Prüfen etwas ändert, sieht statt der Freigabe wieder «Als geprüft speichern».
import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Link, useParams } from 'react-router';
import {
  beilagenLesen,
  dossierErzeugen,
  jobLesen,
  useApi,
  useTakt,
  versandAbbrechen,
  versandDateiUrl,
  versandFreigeben,
  versandKlaeren,
  versandLesen,
  versandPruefen,
  type JobDetail,
  type VersandDetail,
  type VersandInhalt,
  type VersandZeit,
} from '../../api';
import {
  Button,
  ButtonLink,
  Dialog,
  DialogAktionen,
  FehlerZustand,
  Fehlerseite,
  Haken,
  STATUS_NAMEN,
  Skeleton,
  TextBereich,
  TextFeld,
  VersandAnzeige,
  dateigroesse,
  fehlerMeldung,
  isoZuCH,
  schweizerZeit,
  schweizerZeitText,
  useSeitentitel,
} from '../../ui';
import { AussenLink } from '../stellen/Bausteine';
import { sichereAdresse } from '../stellen/filter';
import { gleicheAdresse, istAenderbar, istGeprueft, istGleich, istMail, istUngewiss, zeitLesen, type ZeitErgebnis, type Zeitwahl } from './logik';
import { ModusHinweis } from './Modus';
import { ZeitFelder } from './ZeitFelder';
import './versand.css';

/** Unterwegs oder geplant ändert sich der Stand ohne Zutun. */
const NACHLADEN_MS: Partial<Record<VersandDetail['stand'], number>> = { laeuft: 3000, geplant: 15_000 };

const echteUhr = () => new Date();

/** `uhr` ist nur für Tests: sie friert die Zeit ein. */
export default function VersandSeite({ uhr = echteUhr }: { uhr?: () => Date }) {
  const id = Number(useParams().id);
  useSeitentitel('Versand prüfen');
  const stand = useApi(
    async (signal) => {
      const [job, versand] = await Promise.all([jobLesen(id, { signal }), versandLesen(id, { signal })]);
      return { job, versand };
    },
    [id],
  );

  if (!Number.isInteger(id) || id < 1 || (stand.zustand === 'fehler' && stand.fehler.status === 404)) {
    return (
      <Fehlerseite
        code="404"
        gleis="ring"
        titel="Hier gibt es nichts zu verschicken"
        text="Die Stelle wurde gelöscht oder hat noch kein Dossier."
        aktionen={
          <ButtonLink to="/bewerbungen" variante="primaer">
            Zu den Bewerbungen
          </ButtonLink>
        }
      />
    );
  }
  if (stand.zustand === 'fertig') return <Inhalt key={id} job={stand.daten.job} start={stand.daten.versand} uhr={uhr} />;
  return (
    <>
      <div className="seitenkopf">
        <h1>Versand prüfen</h1>
      </div>
      {stand.zustand === 'laden' ? (
        <Skeleton art="karte" anzahl={3} />
      ) : (
        <FehlerZustand titel="Versand nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />
      )}
    </>
  );
}

type Arbeit = 'pruefen' | 'freigeben' | 'abbrechen' | 'klaeren' | 'dossier' | 'laden';
const SOFORT: Zeitwahl = { art: 'sofort', datum: '', zeit: '' };
const inhaltVon = (v: VersandDetail): VersandInhalt => ({ empfaenger: v.empfaenger, betreff: v.betreff, text: v.text });

function Inhalt({ job, start, uhr }: { job: JobDetail; start: VersandDetail; uhr: () => Date }) {
  const firma = job.firma || job.titel;
  const [v, setV] = useState(start);
  const [mail, setMail] = useState(() => inhaltVon(start));
  const [adresseOk, setAdresseOk] = useState(false);
  const [versucht, setVersucht] = useState(false);
  const [arbeit, setArbeit] = useState<Arbeit | null>(null);
  const [fehler, setFehler] = useState('');
  const [meldung, setMeldung] = useState('');
  /** Der letzte Auftrag blieb ohne klare Antwort und der Stand liess sich nicht nachlesen: zuerst neu laden. */
  const [ungewiss, setUngewiss] = useState(false);
  const [veraltet, setVeraltet] = useState(false);
  const [wahl, setWahl] = useState<Zeitwahl>(SOFORT);
  const [zeitFehler, setZeitFehler] = useState<ZeitErgebnis['fehler']>();
  const [aendertZeit, setAendertZeit] = useState(false);
  const [fragt, setFragt] = useState(false);
  const [fokus, setFokus] = useState(0);

  const formId = useId();
  const formular = useRef<HTMLFormElement>(null);
  const schrittTitel = useRef<HTMLHeadingElement>(null);
  const sperre = useRef(false); // sofort wirksam, nicht erst beim nächsten Zeichnen: ein Doppelklick löst nichts doppelt aus
  const fassung = useRef(0);

  const geaendert = !istGleich(mail, v);
  const aenderbar = istAenderbar(v.stand);
  const geprueft = istGeprueft(v) && !geaendert;
  const kannVerschicken = v.modus !== 'aus' && v.eingerichtet;
  const test = v.modus === 'test';
  const schonBeworben = job.status !== 'gefunden' && job.status !== 'dossier_bereit';

  // Nach einem Schritt verschwindet sein Knopf: der Fokus geht auf die Überschrift des nächsten.
  useEffect(() => {
    if (fokus > 0) schrittTitel.current?.focus();
  }, [fokus]);

  /** `verwerfen`: die Felder übernehmen, was der Server hat. Sonst bleibt stehen, was noch nicht gespeichert ist. */
  function uebernehmen(neu: VersandDetail, verwerfen = !geaendert) {
    fassung.current++;
    setV(neu);
    if (verwerfen) setMail(inhaltVon(neu));
    setUngewiss(false);
    setVeraltet(false);
  }

  useTakt(NACHLADEN_MS[v.stand], () => {
    if (sperre.current) return;
    const f = fassung.current;
    versandLesen(job.id).then(
      (neu) => f === fassung.current && uebernehmen(neu),
      () => setVeraltet(true),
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
        uebernehmen(await versandLesen(job.id));
        setFehler(istUngewiss(e) ? `${text} Der Stand auf dieser Seite ist neu geladen.` : text);
      } catch {
        setUngewiss(istUngewiss(e));
        setFehler(istUngewiss(e) ? `${text} Es ist nicht klar, ob der Auftrag angekommen ist. Lade den Stand neu, bevor du weitermachst.` : text);
      }
    } finally {
      sperre.current = false;
      setArbeit(null);
      setFragt(false);
      setFokus((n) => n + 1);
    }
  }

  // --- Schritt 1: prüfen ---

  const vomInserat = v.weg.adresse !== '' && gleicheAdresse(mail.empfaenger, v.weg.adresse);
  const schonBestaetigt = v.weg_bestaetigt && gleicheAdresse(mail.empfaenger, v.empfaenger);
  /** Eine allgemeine Adresse, die niemand im Inserat genannt hat: erst mit dem Haken geht es weiter. */
  const brauchtHaken = vomInserat && !v.weg.aus_inserat && !schonBestaetigt;
  const feldFehler = {
    empfaenger: !mail.empfaenger.trim() ? 'Trag die Mail-Adresse der Firma ein.' : !istMail(mail.empfaenger) ? 'Das ist keine einzelne Mail-Adresse. Schreib sie so: jobs@firma.ch.' : '',
    betreff: mail.betreff.trim() ? '' : 'Trag einen Betreff ein.',
    text: mail.text.trim() ? '' : 'Schreib einen Text für die Mail.',
  };
  const zeige = (f: string) => (versucht && f ? f : undefined);

  function pruefen(e: FormEvent) {
    e.preventDefault();
    setVersucht(true);
    const erstes = feldFehler.empfaenger ? 'empfaenger' : brauchtHaken && !adresseOk ? 'adresse_ok' : feldFehler.betreff ? 'betreff' : feldFehler.text ? 'text' : null;
    if (erstes) {
      formular.current?.querySelector<HTMLElement>(`[name="${erstes}"]`)?.focus();
      return;
    }
    void ausfuehren('pruefen', async () => {
      uebernehmen(await versandPruefen(job.id, { empfaenger: mail.empfaenger.trim(), betreff: mail.betreff.trim(), text: mail.text }), true);
      setVersucht(false);
      setAdresseOk(false);
      setMeldung('Als geprüft gespeichert.');
    });
  }

  // --- Schritt 2: freigeben ---

  async function freigeben(pruefsumme: string, zeit: VersandZeit) {
    const ergebnis = (await versandFreigeben([{ job_id: job.id, pruefsumme }], zeit)).find((x) => x.job_id === job.id);
    uebernehmen(await versandLesen(job.id));
    if (!ergebnis?.ok) {
      setFehler(ergebnis?.fehler || 'Die Freigabe wurde nicht angenommen.');
      return;
    }
    setAendertZeit(false);
    setWahl(SOFORT);
    setMeldung(zeit.datum ? (test ? 'Testmail geplant.' : 'Versand geplant.') : test ? 'Testmail freigegeben. Sie geht nur an deine eigene Adresse.' : 'Freigegeben.');
  }

  function freigabeStarten(e: FormEvent) {
    e.preventDefault();
    const z = zeitLesen(wahl, uhr());
    setZeitFehler(z.fehler);
    if (!z.zeit) return;
    if (z.zeit.datum === null) setFragt(true);
    else void ausfuehren('freigeben', () => freigeben(v.pruefsumme, z.zeit));
  }

  /** Umplanen hat keine eigene Route: abbrechen und mit derselben Prüfsumme neu freigeben. Scheitert das zweite, ist nichts geplant. */
  function umplanen(e: FormEvent) {
    e.preventDefault();
    const z = zeitLesen({ ...wahl, art: 'spaeter' }, uhr());
    setZeitFehler(z.fehler);
    if (!z.zeit) return;
    const gesehen = v.pruefsumme;
    void ausfuehren('freigeben', async () => {
      const frei = await versandAbbrechen(job.id);
      uebernehmen(frei);
      setAendertZeit(false);
      if (frei.pruefsumme !== gesehen) {
        setFehler('Die Bewerbung hat sich seit der Freigabe geändert. Sie ist nicht mehr geplant. Prüf sie nochmals.');
        return;
      }
      await freigeben(gesehen, z.zeit);
    });
  }

  function zeitAendern() {
    const alt = v.zeitpunkt ? schweizerZeit(v.zeitpunkt) : { datum: '', zeit: '' };
    setWahl({ art: 'spaeter', datum: isoZuCH(alt.datum), zeit: alt.zeit });
    setZeitFehler(undefined);
    setAendertZeit(true);
  }

  const abbrechen = () =>
    void ausfuehren('abbrechen', async () => {
      uebernehmen(await versandAbbrechen(job.id));
      setAendertZeit(false);
      setWahl(SOFORT);
      setMeldung('Die Planung ist abgebrochen. Es wird nichts verschickt.');
    });

  const klaeren = (verschickt: boolean) =>
    void ausfuehren('klaeren', async () => {
      uebernehmen(await versandKlaeren(job.id, verschickt));
      setMeldung(verschickt ? 'Als verschickt festgehalten.' : 'Als nicht verschickt festgehalten.');
    });

  const dossierBauen = () =>
    void ausfuehren('dossier', async () => {
      await dossierErzeugen(job.id);
      uebernehmen(await versandLesen(job.id));
      setMeldung('Word und PDF sind erzeugt.');
    });

  const standLaden = () => void ausfuehren('laden', async () => uebernehmen(await versandLesen(job.id)));

  const inserat = sichereAdresse(v.link);
  const beschaeftigt = arbeit !== null;

  function schritt(): { titel: string; inhalt: ReactNode } {
    if (ungewiss) {
      return { titel: 'Stand unklar', inhalt: <Button onClick={standLaden} disabled={beschaeftigt}>Stand neu laden</Button> };
    }
    switch (v.stand) {
      case 'laeuft':
        return { titel: 'Wird verschickt', inhalt: <p className="vs-leise">Das dauert meist nur ein paar Sekunden. Du kannst die Seite verlassen.</p> };
      case 'verschickt':
        return {
          titel: 'Verschickt',
          inhalt: (
            <>
              <p>
                Am {schweizerZeitText(v.verschickt_am)} an <span className="vs-adresse">{v.empfaenger}</span>.
              </p>
              <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
            </>
          ),
        };
      case 'unklar':
        return {
          titel: 'Ist die Mail rausgegangen?',
          inhalt: (
            <>
              <p>Schau zuerst in deinem Mail-Konto im Ordner «Gesendet» nach. Stellwerk verschickt sie nicht von selbst nochmals.</p>
              <div className="vs-knoepfe">
                <Button onClick={() => klaeren(true)} disabled={beschaeftigt}>
                  Ist verschickt
                </Button>
                <Button onClick={() => klaeren(false)} disabled={beschaeftigt}>
                  Ist nicht verschickt
                </Button>
              </div>
            </>
          ),
        };
      case 'geplant':
        return {
          titel: test ? 'Testmail geplant' : 'Versand geplant',
          inhalt: aendertZeit ? (
            <form className="vs-stapel" onSubmit={umplanen} noValidate>
              <ZeitFelder wahl={wahl} onChange={setWahl} fehler={zeitFehler} nurSpaeter gesperrt={beschaeftigt} />
              <div className="vs-knoepfe">
                <Button type="submit" variante="primaer" disabled={beschaeftigt}>
                  {arbeit === 'freigeben' ? 'Wird geplant' : 'Neuen Zeitpunkt speichern'}
                </Button>
                <Button onClick={() => setAendertZeit(false)} disabled={beschaeftigt}>
                  Nicht ändern
                </Button>
              </div>
            </form>
          ) : (
            <>
              <p>
                {schweizerZeitText(v.zeitpunkt)}, Schweizer Zeit{test ? '' : <>, an <span className="vs-adresse">{v.empfaenger}</span></>}.
              </p>
              <div className="vs-knoepfe">
                <Button onClick={zeitAendern} disabled={beschaeftigt}>
                  Zeitpunkt ändern
                </Button>
                <Button onClick={abbrechen} disabled={beschaeftigt}>
                  {arbeit === 'abbrechen' ? 'Wird abgebrochen' : 'Planung abbrechen'}
                </Button>
              </div>
            </>
          ),
        };
      default:
        break;
    }
    if (v.dossier_version === 0) {
      return {
        titel: 'Zuerst das Dossier erzeugen',
        inhalt: (
          <>
            <p className="vs-leise">Von Anschreiben und Lebenslauf gibt es noch keine PDF.</p>
            <Button variante="primaer" onClick={dossierBauen} disabled={beschaeftigt}>
              {arbeit === 'dossier' ? 'Wird erzeugt' : 'Word und PDF erzeugen'}
            </Button>
          </>
        ),
      };
    }
    if (!geprueft) {
      return {
        titel: geaendert && v.pruefsumme ? 'Geändert, nochmals prüfen' : 'Prüfen',
        inhalt: (
          <>
            <p className="vs-leise">
              {geaendert && v.pruefsumme
                ? 'Freigeben kannst du erst, wenn die Änderung geprüft gespeichert ist.'
                : 'Lies Empfänger, Betreff und Text. Beim Speichern entsteht die PDF, die genau so verschickt wird.'}
            </p>
            <div className="vs-knoepfe">
              <Button type="submit" form={formId} variante="primaer" disabled={beschaeftigt}>
                {arbeit === 'pruefen' ? 'PDF wird erstellt' : 'Als geprüft speichern'}
              </Button>
              {geaendert && (
                <Button onClick={() => setMail(inhaltVon(v))} disabled={beschaeftigt}>
                  Änderungen verwerfen
                </Button>
              )}
            </div>
          </>
        ),
      };
    }
    return {
      titel: 'Freigeben',
      inhalt: kannVerschicken ? (
        <form className="vs-stapel" onSubmit={freigabeStarten} noValidate>
          <ZeitFelder
            wahl={wahl}
            onChange={(w) => {
              setWahl(w);
              setZeitFehler(undefined);
            }}
            fehler={zeitFehler}
            gesperrt={beschaeftigt}
          />
          <Button type="submit" variante="primaer" disabled={beschaeftigt}>
            {arbeit === 'freigeben' ? 'Wird freigegeben' : wahl.art === 'sofort' ? (test ? 'Testmail jetzt verschicken' : 'Jetzt verschicken') : test ? 'Testmail planen' : 'Versand planen'}
          </Button>
        </form>
      ) : (
        <p className="vs-leise">Die Bewerbung ist geprüft. Freigeben kannst du sie, sobald der Versand auf dem Server eingeschaltet und eingerichtet ist.</p>
      ),
    };
  }

  const s = schritt();

  return (
    <>
      <div className="seitenkopf">
        <div>
          <h1>Versand prüfen</h1>
          <p className="vs-leise">
            <Link to={`/stellen/${job.id}`}>{job.titel}</Link>
            {job.firma && `, ${job.firma}`}
          </p>
        </div>
        <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
      </div>

      <ModusHinweis modus={v.modus} eingerichtet={v.eingerichtet} />

      <div className="vs-seite">
        <div className="vs-haupt">
          <section className="karte vs-stapel" aria-label="Stand">
            <div role="status">
              <VersandAnzeige versand={v} />
            </div>
            {v.grund && <p>{v.grund}</p>}
            {aenderbar && schonBeworben && (
              <p className="vs-warnung">Diese Stelle steht auf «{STATUS_NAMEN[job.status]}». Prüf, ob die Bewerbung nicht schon auf anderem Weg draussen ist.</p>
            )}
            {v.test_am && <p className="vs-leise">Letzte Testmail an deine eigene Adresse: {schweizerZeitText(v.test_am)}.</p>}
            {veraltet && <p className="vs-leise">Der Server antwortet gerade nicht. Dieser Stand kann veraltet sein.</p>}
            {v.stand === 'von_hand' && (
              <>
                <p>Bewirb dich selbst auf der Seite der Firma und markiere die Stelle danach als beworben.</p>
                <div className="vs-knoepfe">
                  {inserat && (
                    <AussenLink href={inserat} className="btn">
                      Inserat öffnen
                    </AussenLink>
                  )}
                  {v.datei && (
                    <AussenLink href={versandDateiUrl(job.id)} className="btn">
                      Bewerbung als PDF öffnen
                    </AussenLink>
                  )}
                  <ButtonLink to={`/stellen/${job.id}`}>Zu Stelle und Dateien</ButtonLink>
                </div>
              </>
            )}
          </section>

          <section className="karte vs-stapel" aria-labelledby={`${formId}-mail`}>
            <h2 id={`${formId}-mail`}>{v.stand === 'von_hand' ? 'Doch per Mail bewerben' : 'Mail'}</h2>
            {aenderbar && !ungewiss ? (
              <form id={formId} ref={formular} className="vs-stapel" onSubmit={pruefen} noValidate>
                <TextFeld
                  label="Empfänger"
                  name="empfaenger"
                  type="email"
                  autoComplete="off"
                  maxLength={254}
                  value={mail.empfaenger}
                  readOnly={beschaeftigt}
                  fehler={zeige(feldFehler.empfaenger)}
                  aria-describedby={`${formId}-herkunft`}
                  onChange={(e) => {
                    setMail({ ...mail, empfaenger: e.target.value });
                    setAdresseOk(false);
                  }}
                />
                <div id={`${formId}-herkunft`} className="vs-herkunft">
                  <Herkunft v={v} passt={vomInserat} />
                </div>
                {brauchtHaken && (
                  <div>
                    <Haken name="adresse_ok" checked={adresseOk} onChange={setAdresseOk} disabled={beschaeftigt} aria-describedby={versucht && !adresseOk ? `${formId}-haken` : undefined}>
                      Ich habe die Adresse geprüft, Bewerbungen dürfen dorthin
                    </Haken>
                    {versucht && !adresseOk && (
                      <p id={`${formId}-haken`} className="feld-fehler">
                        Bestätige die Adresse oder trag eine andere ein.
                      </p>
                    )}
                  </div>
                )}
                <TextFeld
                  label="Betreff"
                  name="betreff"
                  type="text"
                  autoComplete="off"
                  maxLength={200}
                  value={mail.betreff}
                  readOnly={beschaeftigt}
                  fehler={zeige(feldFehler.betreff)}
                  onChange={(e) => setMail({ ...mail, betreff: e.target.value })}
                />
                <TextBereich
                  label="Text"
                  name="text"
                  rows={12}
                  maxLength={20000}
                  value={mail.text}
                  readOnly={beschaeftigt}
                  fehler={zeige(feldFehler.text)}
                  onChange={(e) => setMail({ ...mail, text: e.target.value })}
                />
              </form>
            ) : (
              <dl className="vs-mail">
                <dt>Empfänger</dt>
                <dd className="vs-adresse">{v.empfaenger}</dd>
                <dt>Betreff</dt>
                <dd>{v.betreff}</dd>
                <dt>Text</dt>
                <dd className="vs-text">{v.text}</dd>
              </dl>
            )}
          </section>
        </div>

        <div className="vs-seitenspalte">
          <section className="karte vs-stapel" aria-labelledby={`${formId}-dateien`}>
            <h2 id={`${formId}-dateien`}>Dateien</h2>
            {v.datei && (geprueft || !aenderbar || (v.stand === 'von_hand' && !geaendert)) ? <Datei id={job.id} datei={v.datei} /> : <Vorschau id={job.id} version={v.dossier_version} />}
          </section>

          <section className="karte vs-stapel" aria-labelledby={`${formId}-schritt`}>
            <h2 id={`${formId}-schritt`} ref={schrittTitel} tabIndex={-1}>
              {s.titel}
            </h2>
            {fehler && (
              <p className="vs-fehler" role="alert">
                {fehler}
              </p>
            )}
            <p className={meldung || arbeit === 'pruefen' ? 'vs-leise' : 'nur-screenreader'} role="status">
              {arbeit === 'pruefen' ? 'Das kann ein paar Sekunden dauern.' : meldung}
            </p>
            {s.inhalt}
          </section>
        </div>
      </div>

      <Dialog offen={fragt} onSchliessen={() => !sperre.current && setFragt(false)} titel={test ? 'Testmail jetzt verschicken?' : 'Bewerbung jetzt verschicken?'}>
        {test ? (
          <p>
            Die Mail geht nur an deine eigene Adresse. {firma} (<span className="vs-adresse">{v.empfaenger}</span>) bekommt nichts.
          </p>
        ) : (
          <p>
            Die Bewerbung geht an {firma}, <span className="vs-adresse">{v.empfaenger}</span>. Zurückholen kannst du sie danach nicht.
          </p>
        )}
        <DialogAktionen>
          <Button onClick={() => setFragt(false)} disabled={beschaeftigt}>
            Abbrechen
          </Button>
          <Button variante="primaer" disabled={beschaeftigt} onClick={() => void ausfuehren('freigeben', () => freigeben(v.pruefsumme, { datum: null, zeit: null }))}>
            {beschaeftigt ? 'Wird freigegeben' : test ? 'Testmail verschicken' : 'Bewerbung verschicken'}
          </Button>
        </DialogAktionen>
      </Dialog>
    </>
  );
}

/** Woher die vorgeschlagene Adresse kommt. Eine geratene oder allgemeine Adresse ist als solche markiert. */
function Herkunft({ v, passt }: { v: VersandDetail; passt: boolean }) {
  const { adresse, fundstelle, aus_inserat } = v.weg;
  if (!adresse || !istMail(adresse)) return <p>Im Inserat steht keine Mail-Adresse für Bewerbungen.</p>;
  const seite = sichereAdresse(fundstelle);
  const ort = seite ? <AussenLink href={seite}>{new URL(seite).host}</AussenLink> : fundstelle || 'unbekannt';
  return (
    <>
      {!passt && (
        <p>
          Von dir eingetragen. Vorschlag: <span className="vs-adresse">{adresse}</span>
        </p>
      )}
      {!aus_inserat && <p className="vs-warnung">{passt ? 'Allgemeine Adresse, nicht aus dem Inserat' : 'Der Vorschlag ist nicht aus dem Inserat'}</p>}
      <p>Fundstelle: {ort}</p>
    </>
  );
}

function Datei({ id, datei }: { id: number; datei: NonNullable<VersandDetail['datei']> }) {
  const beilagen = datei.beilagen ?? [];
  return (
    <>
      <p>
        <AussenLink href={versandDateiUrl(id)}>{datei.name}</AussenLink> <span className="vs-leise">({dateigroesse(datei.groesse)})</span>
      </p>
      <Teile beilagen={beilagen} />
      {datei.gross && <p className="vs-warnung">Die Datei ist gross. Viele Postfächer lehnen Mails ab 10 MB ab. Wähl weniger oder kleinere Beilagen.</p>}
    </>
  );
}

/** Vor dem Prüfen gibt es noch keine Datei: hier steht, was hineinkommt. */
function Vorschau({ id, version }: { id: number; version: number }) {
  const wahl = useApi((signal) => beilagenLesen(id, { signal }), [id, version]);
  // 501: keine Ablage eingerichtet, also keine Beilagen
  const fehlt = wahl.zustand === 'fehler' && wahl.fehler.status !== 501;
  return (
    <>
      <p className="vs-leise">Eine PDF, sie entsteht beim Prüfen{version > 0 ? ` aus Dossier-Version ${version}` : ''}:</p>
      {wahl.zustand === 'laden' ? <Skeleton anzahl={1} /> : <Teile beilagen={wahl.daten?.namen ?? []} />}
      {fehlt && (
        <>
          <p className="vs-warnung">Beilagen nicht geladen. {fehlerMeldung(wahl.fehler)}</p>
          <Button onClick={wahl.neuLaden}>Nochmals versuchen</Button>
        </>
      )}
      <p>
        <Link to={`/stellen/${id}`}>Dossier und Beilagen in der Stelle ändern</Link>
      </p>
    </>
  );
}

const Teile = ({ beilagen }: { beilagen: readonly string[] }) => (
  <ul className="vs-teile">
    <li>Anschreiben</li>
    <li>Lebenslauf</li>
    {beilagen.map((b) => (
      <li key={b}>{b}</li>
    ))}
  </ul>
);
