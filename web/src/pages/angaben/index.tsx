// Meine Angaben: Lebenslauf, Gerüst des Briefs und Foto. Gespeichert wird ausdrücklich und je Datei, denn jede Speicherung ist eine Fassung.
import { useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { ApiFehler, angabenBriefSpeichern, angabenHochladen, angabenLebenslaufSpeichern, angabenLesen, useApi, type AngabenStand, type SeitenPruefung } from '../../api';
import { Button, ButtonLink, FehlerZustand, LeerZustand, Skeleton, UngespeichertWarnung, datumZeitCH, fehlerMeldung, useSeitentitel, useToast } from '../../ui';
import { Brief, Person, Seite1, Seite2 } from './Abschnitte';
import { Dateien, NichtHochgeladen } from './Dateien';
import { FormularProvider } from './Formular';
import { DATEI_NAMEN, ERLAUBT, TEILE, aufzaehlen, eintragVon, fehlerLesen, gleich, schluessel, setzen, teilVon, vorhanden, type Datei, type FeldFehler, type Pfad, type Teil } from './logik';
import './angaben.css';

export default function AngabenSeite() {
  useSeitentitel('Meine Angaben');
  const stand = useApi((signal) => angabenLesen({ signal }));
  if (stand.zustand === 'fertig') return <Inhalt start={stand.daten} />;
  return (
    <>
      <Kopf />
      {stand.zustand === 'laden' ? <Skeleton anzahl={6} /> : <FehlerZustand titel="Angaben nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />}
    </>
  );
}

const Kopf = () => (
  <div className="seitenkopf">
    <div>
      <h1>Meine Angaben</h1>
      <p className="an-leise">Daraus entstehen Anschreiben und Lebenslauf für jede Stelle.</p>
    </div>
    <ButtonLink to="/einstellungen">Zu den Einstellungen</ButtonLink>
  </div>
);

type Entwurf = Pick<AngabenStand, Datei>;
const BEIDE = ['lebenslauf', 'brief'] as const;
const nurTexte = (s: AngabenStand): Entwurf => ({ lebenslauf: s.lebenslauf, brief: s.brief });

function Inhalt({ start }: { start: AngabenStand }) {
  const [stand, setStand] = useState(start);
  const [entwurf, setEntwurf] = useState(() => nurTexte(start));
  /** Der Stand, auf dem der Entwurf beruht. Weicht der Server davon ab, wurde anderswo geändert. */
  const [basis, setBasis] = useState(() => nurTexte(start));
  const [arbeit, setArbeit] = useState<Datei | 'hochladen' | null>(null);
  /** Ergebnis des letzten Hochladens. Es steht hier, damit es einen Wechsel des Reiters übersteht. */
  const [upload, setUpload] = useState<{ fehler: string[]; meldung: string }>({ fehler: [], meldung: '' });
  const [fehler, setFehler] = useState<Partial<Record<Datei, FeldFehler[]>>>({});
  const [meldung, setMeldung] = useState('');
  const [seiten, setSeiten] = useState<SeitenPruefung | null>(null);
  const [offen, setOffen] = useState<Record<string, number | null>>({});
  const [epocheNr, setEpocheNr] = useState(0);
  const { zeige } = useToast();
  const [suche, setSuche] = useSearchParams();

  const sperre = useRef(false);
  /** «Rückgängig», das während des Speicherns gedrückt wurde: es kommt gleich danach dran. */
  const danach = useRef<(() => void)[]>([]);
  const epoche = useRef(0);
  const leiste = useRef<HTMLParagraphElement>(null);
  const fehlerTitel = useRef<HTMLHeadingElement>(null);
  const seite = useRef<HTMLDivElement>(null);
  /** Fokus, sobald das Ziel gezeichnet ist: Statuszeile, Fehlerliste, Dateien oder ein Feld. Ein Reiterwechsel braucht dafür mehr als ein Zeichnen. */
  const ziel = useRef<string | null>(null);

  useEffect(() => {
    const z = ziel.current;
    if (!z) return;
    const el =
      z === 'stand'
        ? leiste.current
        : z === 'fehler'
          ? fehlerTitel.current
          : z === 'dateien'
            ? seite.current?.querySelector<HTMLElement>('.an-dateien button')
            : [...(seite.current?.querySelectorAll<HTMLElement>('[name]') ?? [])].find((e) => e.getAttribute('name')?.startsWith(z));
    if (!el) return;
    ziel.current = null;
    el.focus();
  });

  const teil: Teil = TEILE.find((t) => t.teil === suche.get('teil'))?.teil ?? 'person';
  const datei = TEILE.find((t) => t.teil === teil)?.datei;
  const geaendert = BEIDE.filter((d) => !gleich(entwurf[d], basis[d]));
  const istGeaendert = datei !== undefined && geaendert.includes(datei);
  const konflikt = istGeaendert && !gleich(stand[datei], basis[datei]);
  const da = vorhanden(stand);
  const fehlt = ERLAUBT.filter((n) => !da[n]);
  const leer = fehlt.length === ERLAUBT.length;

  function ersetzen(d: Datei, wert: Entwurf[Datei]) {
    setBasis((b) => ({ ...b, [d]: wert }));
    setFehler((f) => ({ ...f, [d]: undefined }));
    if (!gleich(entwurf[d], wert)) entwurfErsetzen(d, wert);
  }

  function entwurfErsetzen(d: Datei, wert: Entwurf[Datei]) {
    setEntwurf((e) => ({ ...e, [d]: wert }));
    epoche.current++;
    setEpocheNr((n) => n + 1); // Zahlenfelder halten ihren Text selbst: neu aufbauen
  }

  /** Neuer Stand vom Server. Entwürfe mit ungespeicherten Änderungen bleiben, ausser `ersetzt` nennt sie. */
  function uebernehmen(neu: AngabenStand, ersetzt: readonly Datei[] = []) {
    setStand(neu);
    for (const d of BEIDE) if (ersetzt.includes(d) || !geaendert.includes(d)) ersetzen(d, neu[d]);
  }

  /** Ein ZIP kann auch nur eine Datei enthalten: der Entwurf fällt nur weg, wo sich die Datei auf dem Server geändert hat. */
  function hochgeladen(neu: AngabenStand, ersetzt: readonly Datei[]) {
    uebernehmen(
      neu,
      ersetzt.filter((d) => !gleich(neu[d], stand[d])),
    );
    setSeiten(neu.seiten);
  }

  /** Aus der leeren Seite wird das Formular: weiter mit den Texten, oder mit den Dateien, die noch fehlen. */
  function erstesMal(neu: AngabenStand, ersetzt: readonly Datei[]) {
    hochgeladen(neu, ersetzt);
    zeige({ text: 'Dateien hochgeladen.' });
    if (neu.lebenslauf && neu.brief && neu.foto) {
      ziel.current = 'stand';
      return;
    }
    ziel.current = 'dateien';
    setSuche({ teil: 'dateien' }, { replace: true });
  }

  function beginnen(was: Datei | 'hochladen') {
    sperre.current = true;
    setArbeit(was);
    setMeldung('');
    setUpload({ fehler: [], meldung: '' });
  }

  function beenden() {
    sperre.current = false;
    setArbeit(null);
    for (const tun of danach.current.splice(0)) tun();
  }

  const wennFrei = (tun: () => void) => {
    if (sperre.current) danach.current.push(tun);
    else tun();
  };

  async function hochladen(dateien: File[], betroffen: readonly Datei[]) {
    if (sperre.current) return;
    beginnen('hochladen');
    try {
      const neu = await angabenHochladen(dateien);
      const text = `Hochgeladen: ${aufzaehlen(dateien.map((d) => d.name))}.`;
      if (leer) erstesMal(neu, betroffen);
      else hochgeladen(neu, betroffen);
      setMeldung(text);
      setUpload({ fehler: [], meldung: text });
    } catch (e) {
      setUpload({ fehler: fehlerLesen(fehlerMeldung(e, 'Der Server hat nicht geantwortet. Lade die Seite neu, bevor du es nochmals versuchst.')).map((x) => x.satz), meldung: '' });
    } finally {
      beenden();
    }
  }

  async function speichern(d: Datei) {
    if (sperre.current) return;
    beginnen(d);
    setSeiten(null);
    setFehler((f) => ({ ...f, [d]: undefined }));
    const senden = (version: number) => (d === 'lebenslauf' ? angabenLebenslaufSpeichern(version, entwurf.lebenslauf!) : angabenBriefSpeichern(version, entwurf.brief!));
    const fertig = (neu: AngabenStand) => {
      uebernehmen(neu, [d]);
      setSeiten(neu.seiten);
      setMeldung(`${DATEI_NAMEN[d]} gespeichert.`);
      ziel.current = 'stand';
    };
    try {
      try {
        fertig(await senden(stand.version));
      } catch (e) {
        if (!(e instanceof ApiFehler) || e.status !== 409) throw e;
        const jetzt = await angabenLesen();
        if (gleich(jetzt[d], entwurf[d])) fertig(jetzt); // eine frühere Speicherung kam doch an
        else if (gleich(jetzt[d], basis[d])) fertig(await senden(jetzt.version)); // geändert hat sich nur die andere Datei
        else {
          uebernehmen(jetzt);
          ziel.current = 'fehler';
        }
      }
    } catch (e) {
      const liste = e instanceof ApiFehler && e.status === 422 ? fehlerLesen(e.message) : [{ feld: '', text: '', satz: `${fehlerMeldung(e)} Deine Eingaben stehen noch hier.` }];
      setFehler((f) => ({ ...f, [d]: liste }));
      ziel.current = 'fehler';
    } finally {
      beenden();
    }
  }

  /** Die Fassung von anderswo bleibt auf dem Server, diese kommt darüber. */
  function trotzdem(d: Datei) {
    setBasis((b) => ({ ...b, [d]: stand[d] }));
    void speichern(d);
  }

  function verwerfen(d: Datei) {
    const vorher = { entwurf: entwurf[d], basis: basis[d] };
    ersetzen(d, stand[d]);
    ziel.current = 'stand';
    const damals = epoche.current;
    zeige({
      text: `Änderungen verworfen: ${DATEI_NAMEN[d]}.`,
      aktion: {
        label: 'Rückgängig',
        onClick: () =>
          wennFrei(() => {
            if (epoche.current !== damals) return;
            setBasis((b) => ({ ...b, [d]: vorher.basis }));
            entwurfErsetzen(d, vorher.entwurf);
            ziel.current = 'stand';
          }),
      },
    });
  }

  /** Zum Feld einer Fehlermeldung: Reiter wechseln, Eintrag aufklappen, Fokus setzen. */
  function zumFeld(d: Datei, feld: string) {
    const eintrag = eintragVon(feld);
    if (eintrag) setOffen((o) => ({ ...o, [eintrag[0]]: eintrag[1] }));
    ziel.current = feld;
    setSuche({ teil: teilVon(d, feld) }, { replace: true });
  }

  const feldFehler = new Map(((datei && fehler[datei]) ?? []).filter((f) => f.feld).map((f) => [f.feld, f.text]));

  function aendern(pfad: Pfad, tun: (alt: unknown) => unknown, struktur = false) {
    if (!datei || sperre.current) return;
    ziel.current = null; // wer tippt, verliert den Fokus nicht mehr
    setEntwurf((e) => ({ ...e, [datei]: setzen(e[datei], pfad, tun) }));
    setMeldung('');
    const feld = schluessel(pfad);
    setFehler((f) => ({ ...f, [datei]: f[datei]?.filter((x) => x.feld !== feld && !(struktur && x.feld.startsWith(`${feld}[`))) }));
  }

  const dateien = (
    <Dateien
      stand={stand}
      geaendert={geaendert}
      laedt={arbeit === 'hochladen'}
      gesperrt={arbeit !== null}
      {...upload}
      onHochladen={(d, b) => void hochladen(d, b)}
      onAuswahl={(fehler) => setUpload({ fehler, meldung: '' })}
    />
  );

  if (leer) {
    return (
      <>
        <Kopf />
        <div className="an-schmal an-spalte">
          <p>
            Lade deinen Lebenslauf, das Gerüst für den Brief und dein Foto einmal hoch. Danach änderst du jeden Text direkt hier. Bis alle drei Dateien da sind, nimmt Stellwerk für Dossiers die Word-Vorlage.
          </p>
          {dateien}
        </div>
      </>
    );
  }

  const liste = datei ? (fehler[datei] ?? []) : [];

  return (
    <div ref={seite}>
      <Kopf />
      {!stand.vollstaendig && fehlt.length > 0 && (
        <p className="an-hinweis">
          <strong>Es fehlt noch: {aufzaehlen(fehlt)}.</strong> Bis alles da ist, nimmt Stellwerk für Dossiers die Word-Vorlage.{' '}
          {teil !== 'dateien' && <Link to="?teil=dateien">Datei hochladen</Link>}
        </p>
      )}

      <div className="an-leiste">
        <nav className="an-reiter" aria-label="Bereiche deiner Angaben">
          {TEILE.map((t) => (
            <Link key={t.teil} to={`?teil=${t.teil}`} replace aria-current={t.teil === teil ? 'page' : undefined}>
              {t.name}
            </Link>
          ))}
        </nav>
        {(datei || geaendert.length > 0) && (
          <div className="an-speichern">
            <p ref={leiste} tabIndex={-1} role="status" className={istGeaendert ? 'an-warnung' : 'an-leise'}>
              {arbeit === 'hochladen'
                ? 'Die Dateien werden hochgeladen und geprüft. So lange kannst du nichts ändern.'
                : arbeit
                  ? 'Wird gespeichert, die Seitenlänge wird geprüft.'
                  : istGeaendert
                    ? `${DATEI_NAMEN[datei]}: nicht gespeichert`
                    : `${datei ? meldung : ''} Fassung ${stand.version}${stand.aktualisiert ? ` vom ${datumZeitCH(stand.aktualisiert)}` : ''}.`.trim()}
              {geaendert.some((d) => d !== datei) && ` Noch nicht gespeichert: ${aufzaehlen(geaendert.filter((d) => d !== datei).map((d) => DATEI_NAMEN[d]))}.`}
            </p>
            {istGeaendert && !konflikt && (
              <div className="an-aktionen">
                <Button onClick={() => verwerfen(datei)} disabled={arbeit !== null}>
                  Änderungen verwerfen
                </Button>
                <Button variante="primaer" onClick={() => void speichern(datei)} disabled={arbeit !== null}>
                  {arbeit === datei ? 'Wird gespeichert' : `${DATEI_NAMEN[datei]} speichern`}
                </Button>
              </div>
            )}
          </div>
        )}
      </div>

      {konflikt && (
        <section className="an-fehler" role="alert">
          <h2 ref={fehlerTitel} tabIndex={-1}>
            Anderswo geändert
          </h2>
          <p>Diese Datei wurde inzwischen in einem anderen Fenster gespeichert oder neu hochgeladen. Deine Eingaben stehen noch hier und sind nicht gespeichert.</p>
          <div className="an-aktionen">
            <Button onClick={() => verwerfen(datei)} disabled={arbeit !== null}>
              Neuen Stand laden, meine Eingaben verwerfen
            </Button>
            <Button onClick={() => trotzdem(datei)} disabled={arbeit !== null}>
              Meine Eingaben trotzdem speichern
            </Button>
          </div>
        </section>
      )}

      {datei && !konflikt && liste.length > 0 && (
        <section className="an-fehler" role="alert">
          <h2 ref={fehlerTitel} tabIndex={-1}>
            Nicht gespeichert
          </h2>
          <ul>
            {liste.map((f) => (
              <li key={f.satz}>
                {f.feld ? (
                  <button type="button" className="an-link" onClick={() => zumFeld(datei, f.feld)}>
                    {f.satz}
                  </button>
                ) : (
                  f.satz
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      {teil !== 'dateien' && (
        <NichtHochgeladen fehler={upload.fehler}>
          <Link to="?teil=dateien">Zu «Foto und Dateien»</Link>
        </NichtHochgeladen>
      )}

      {seiten && <Seiten s={seiten} />}

      {teil === 'dateien' ? (
        <div className="an-schmal">{dateien}</div>
      ) : datei && entwurf[datei] ? (
        <FormularProvider
          key={epocheNr}
          value={{ wert: entwurf[datei], aendern, fehler: feldFehler, gesperrt: arbeit !== null, offen, oeffnen: (l, i) => setOffen((o) => ({ ...o, [l]: i })), epoche, wennFrei }}
        >
          {teil === 'person' && <Person />}
          {teil === 'seite1' && <Seite1 />}
          {teil === 'seite2' && <Seite2 />}
          {teil === 'brief' && <Brief />}
        </FormularProvider>
      ) : (
        <LeerZustand
          titel={`${datei}.json fehlt noch`}
          text="Lade die Datei hoch, dann kannst du ihre Texte hier bearbeiten."
          aktion={<ButtonLink to="?teil=dateien">Datei hochladen</ButtonLink>}
        />
      )}

      <UngespeichertWarnung aktiv={geaendert.length > 0} text={`Nicht gespeichert: ${aufzaehlen(geaendert.map((d) => DATEI_NAMEN[d]))}. Gehst du weg, sind diese Änderungen verloren.`} />
    </div>
  );
}

function Seiten({ s }: { s: SeitenPruefung }) {
  if (!s.geprueft) {
    return (
      <p className="an-hinweis" role="status">
        Gespeichert. Ob alles auf die Seiten passt, ist nicht geprüft{s.grund ? `: ${s.grund}` : '.'}
      </p>
    );
  }
  if (s.zu_lang.length === 0) {
    return (
      <p className="an-hinweis" role="status">
        Alles passt auf die Seiten.
      </p>
    );
  }
  return (
    <section className="an-hinweis an-zulang" role="alert">
      <h2>Gespeichert, aber zu lang</h2>
      <ul>
        {s.zu_lang.map((z) => (
          <li key={z}>{z}</li>
        ))}
      </ul>
      <p>Kürze den Text. Solange etwas über die Seite läuft, entsteht kein PDF.</p>
    </section>
  );
}
