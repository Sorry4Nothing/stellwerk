// Einstellungen: alles auf einer Seite, jederzeit offen, speichert automatisch. Rechts die Karte, die sofort reagiert.
import { useId, useState, type FormEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import { ablageLesen, useApi } from '../../api';
import { Button, FehlerZustand, Regler, Segment, Skeleton, TextFeld, Toggle, UhrzeitFeld, chZuIso, datumZeitCH, istUhrzeit, isoZuCH, useSeitentitel } from '../../ui';
import { KartenFlaeche } from '../karte/KartenFlaeche';
import { SpeicherAnzeige, SpeicherFehler } from '../karte/SpeicherAnzeige';
import { Stichwoerter } from '../karte/Stichwoerter';
import { UmkreisRegler } from '../karte/UmkreisRegler';
import { BeilagenHaken } from '../stellen/BeilagenHaken';
import { imUmkreis } from '../karte/logik';
import { useEinstellungen } from '../karte/useEinstellungen';
import { useKarte } from '../karte/useKarte';
import '../karte/karte.css';
import '../stellen/stellen.css';
import './einstellungen.css';

const PENSUM = [
  { wert: '0', label: 'Egal' },
  { wert: '60', label: '60–100 %' },
  { wert: '80', label: '80–100 %' },
  { wert: '100', label: '100 %' },
] as const;

const FLOSKELN = { einzahl: 'Floskel', mehrzahl: 'Floskeln', platzhalter: 'z. B. mit grosser Freude', maxZeichen: 80, maxAnzahl: 200 };
const SPERRWOERTER = { einzahl: 'Gesperrtes Wort', mehrzahl: 'Gesperrte Wörter', platzhalter: 'z. B. dynamisch', maxZeichen: 80, maxAnzahl: 200 };
/** Match beim Einschalten */
const AB_MATCH = 80;

export default function EinstellungenSeite() {
  useSeitentitel('Einstellungen');
  const karte = useKarte();
  const einst = useEinstellungen(karte.neuLaden);

  if (einst.zustand === 'fehler') {
    return <FehlerZustand titel="Einstellungen nicht geladen" fehler={einst.fehler} onNochmals={einst.neuLaden} />;
  }
  if (einst.zustand === 'laden' || !einst.daten) {
    return (
      <div className="einst-seite">
        <div className="einst-formular">
          <h1>Einstellungen</h1>
          <Skeleton art="zeile" anzahl={7} />
        </div>
        <div className="einst-karte">
          <KartenFlaeche zuhause={null} umkreisKm={20} treffer={[]} />
        </div>
      </div>
    );
  }

  const e = einst.daten;
  const treffer = (karte.daten?.treffer ?? []).filter((t) => t.stichwort && imUmkreis(t, e.umkreis_km));

  return (
    <div className="einst-seite">
      <div className="einst-formular">
        <div className="einst-kopf">
          <h1>Einstellungen</h1>
          <SpeicherAnzeige stand={einst.speicher} bereitText="Automatisch gespeichert" />
        </div>
        <SpeicherFehler fehler={einst.speicherFehler} onNochmals={() => void einst.nochmals()} />

        <Zeile titel="Zuhause" mitFeld>
          <AdressZeile
            key={e.adresse}
            start={e.adresse}
            gefunden={e.zuhause?.name}
            sucht={einst.adresseSucht}
            fehler={einst.adressFehler}
            onSetzen={einst.adresseSetzen}
          />
        </Zeile>

        <Zeile titel="Umkreis">
          <UmkreisRegler km={e.umkreis_km} onChange={(km) => einst.aendern({ umkreis_km: km })} />
        </Zeile>

        <Zeile titel="Stichwörter" gruppe hinweis="Mit Minus davor ausschliessen">
          <Stichwoerter stichwoerter={e.stichwoerter} onChange={(s) => einst.aendern({ stichwoerter: s }, 250)} />
        </Zeile>

        <Zeile titel="Pensum">
          <Segment
            legende="Pensum"
            wert={String(e.pensum_min) as (typeof PENSUM)[number]['wert']}
            optionen={PENSUM}
            onChange={(w) => einst.aendern({ pensum_min: Number(w) }, 150)}
          />
        </Zeile>

        <Zeile titel="Start frühestens" mitFeld>
          <StartDatum start={e.start_datum} onChange={(iso) => einst.aendern({ start_datum: iso })} />
        </Zeile>

        <Zeile titel="Tägliche Suche" gruppe>
          <TaeglicheSuche suche={e.suche} onChange={(s) => einst.aendern({ suche: s }, 250)} />
        </Zeile>

        <Zeile titel="Beilagen" gruppe hinweis="Standard für IT-Stellen">
          <Beilagen gewaehlt={e.beilagen_standard ?? []} onChange={(b) => einst.aendern({ beilagen_standard: b }, 250)} />
        </Zeile>

        <Zeile titel="Monatsziel" mitFeld hinweis="Bewerbungen pro Monat">
          <Monatsziel start={e.monatsziel ?? 0} onChange={(n) => einst.aendern({ monatsziel: n })} />
        </Zeile>

        <Zeile titel="Dossiers selbst erzeugen" gruppe>
          <Selbst ab={e.dossiers_ab_match ?? 0} onChange={(n) => einst.aendern({ dossiers_ab_match: n })} />
        </Zeile>

        <Zeile titel="Floskeln" gruppe hinweis="Kommen im Anschreiben nicht vor">
          <Stichwoerter art={FLOSKELN} stichwoerter={e.floskeln ?? []} onChange={(l) => einst.aendern({ floskeln: l }, 250)} />
        </Zeile>

        <Zeile titel="Gesperrte Wörter" gruppe hinweis="Kommen im Anschreiben nicht vor">
          <Stichwoerter art={SPERRWOERTER} stichwoerter={e.sperrwoerter ?? []} onChange={(l) => einst.aendern({ sperrwoerter: l }, 250)} />
        </Zeile>

        <Zeile titel="Nachweis" gruppe hinweis="Arbeitsbemühungen fürs RAV">
          <div className="einst-suche-kopf">
            <span>{e.nachweis ? <Link to="/bewerbungen/nachweis">Nachweis öffnen</Link> : 'Zeigt, was noch in den Job-Room gehört.'}</span>
            <Toggle label="Nachweis der Arbeitsbemühungen" checked={e.nachweis} onChange={(an) => einst.aendern({ nachweis: an }, 250)} />
          </div>
        </Zeile>

        <Zeile titel="Claude" gruppe>
          <ClaudeStatus claude={e.claude} onPruefen={einst.auffrischen} />
        </Zeile>
      </div>

      <div className="einst-karte">
        <KartenFlaeche zuhause={e.zuhause} umkreisKm={e.umkreis_km} treffer={treffer} onUmkreis={(km) => einst.aendern({ umkreis_km: km })} radNurMitStrg />
      </div>
    </div>
  );
}

/** Eine Zeile: links der Name, rechts die Eingabe. `mitFeld`: das Textfeld trägt den Namen selbst (verstecktes Label), `gruppe` benennt mehrere Bedienelemente. */
function Zeile({ titel, mitFeld, gruppe, hinweis, children }: { titel: string; mitFeld?: boolean; gruppe?: boolean; hinweis?: string; children: ReactNode }) {
  const id = useId();
  return (
    <div className="einst-zeile" role={gruppe ? 'group' : undefined} aria-labelledby={gruppe ? id : undefined}>
      <div className="einst-name">
        <span id={id} aria-hidden={mitFeld ? true : undefined}>
          {titel}
        </span>
        {hinweis && <span className="einst-hinweis">{hinweis}</span>}
      </div>
      <div className="einst-wert">{children}</div>
    </div>
  );
}

/** Die Adresse geht erst beim Bestätigen (Enter oder Feld verlassen) an den Server, nicht bei jedem Buchstaben. */
function AdressZeile({
  start,
  gefunden,
  sucht,
  fehler,
  onSetzen,
}: {
  start: string;
  gefunden?: string;
  sucht: boolean;
  fehler?: string;
  onSetzen: (text: string) => Promise<boolean>;
}) {
  const [text, setText] = useState(start);
  const hinweisId = useId();
  const unveraendert = text.trim() === start;

  function bestaetigen(e?: FormEvent) {
    e?.preventDefault();
    if (!unveraendert && !sucht) void onSetzen(text);
  }

  return (
    <form onSubmit={bestaetigen} className="einst-adresse">
      <TextFeld
        label="Zuhause"
        labelVersteckt
        type="text"
        value={text}
        maxLength={200}
        autoComplete="off"
        aria-invalid={fehler ? true : undefined}
        aria-describedby={hinweisId}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => bestaetigen()}
      />
      <p id={hinweisId} className={fehler ? 'feld-fehler' : 'feld-hinweis'} role={fehler ? 'alert' : undefined}>
        {sucht
          ? 'Adresse wird gesucht …'
          : fehler
            ? fehler === 'Adresse nicht gefunden'
              ? 'Diese Adresse finde ich nicht. Prüf Strasse und Ort, zum Beispiel Dorfstrasse 12, Beispieldorf.'
              : fehler
            : gefunden
              ? `Gefunden: ${gefunden}`
              : 'Die Adresse geht einmal an OpenStreetMap (Nominatim) und bleibt auf diesem Server.'}
      </p>
    </form>
  );
}

function StartDatum({ start, onChange }: { start: string; onChange: (iso: string) => void }) {
  const [text, setText] = useState(isoZuCH(start));
  const [fehler, setFehler] = useState(false);
  const fehlerId = useId();
  return (
    <div className="einst-start">
      <TextFeld
        label="Start frühestens"
        labelVersteckt
        type="text"
        inputMode="numeric"
        placeholder="TT.MM.JJJJ"
        value={text}
        aria-invalid={fehler ? true : undefined}
        aria-describedby={fehler ? fehlerId : undefined}
        onChange={(e) => {
          setText(e.target.value);
          // Nur ein vollständiges, gültiges Datum geht sofort weg. Leeren zählt erst beim Verlassen des Feldes.
          const iso = chZuIso(e.target.value);
          if (iso) {
            setFehler(false);
            onChange(iso);
          }
        }}
        onBlur={() => {
          const iso = chZuIso(text);
          setFehler(iso === null);
          if (iso === '' && start !== '') onChange('');
        }}
      />
      {fehler && (
        <p id={fehlerId} className="feld-fehler" role="alert">
          Diesen Tag gibt es nicht. Schreib das Datum so: 01.02.2027.
        </p>
      )}
    </div>
  );
}

function Monatsziel({ start, onChange }: { start: number; onChange: (ziel: number) => void }) {
  const [text, setText] = useState(String(start));
  const gueltig = (t: string) => /^\d{1,3}$/.test(t.trim()) && Number(t) <= 100;
  return (
    <div className="einst-start">
      <TextFeld
        label="Monatsziel, Bewerbungen pro Monat"
        labelVersteckt
        type="text"
        inputMode="numeric"
        autoComplete="off"
        maxLength={3}
        value={text}
        hinweis="Steht auf «Bewerbungen». 0 heisst kein Ziel."
        fehler={text !== '' && !gueltig(text) ? 'Schreib eine ganze Zahl von 0 bis 100.' : undefined}
        onChange={(e) => {
          setText(e.target.value);
          if (gueltig(e.target.value)) onChange(Number(e.target.value));
        }}
        onBlur={() => {
          if (text === '') setText(String(start)); // leer ist keine Angabe: das gespeicherte Ziel bleibt
        }}
      />
    </div>
  );
}

function Selbst({ ab, onChange }: { ab: number; onChange: (ab: number) => void }) {
  return (
    <div className="einst-suche">
      <div className="einst-suche-kopf">
        <span>{ab > 0 ? `Ab ${ab} % Match` : 'Nicht von selbst'}</span>
        <Toggle label="Dossiers selbst erzeugen" checked={ab > 0} onChange={(an) => onChange(an ? AB_MATCH : 0)} />
      </div>
      {ab > 0 && <Regler label="Dossiers ab diesem Match" wert={ab} min={1} max={100} onChange={onChange} anzeige={`${ab} %`} wertText={`${ab} Prozent`} />}
      <p className="feld-hinweis">Höchstens 20 pro Tag, beste zuerst. Verschickt wird nichts, bevor du es freigibst.</p>
      <p>
        <Link to="/einstellungen/angaben">Meine Angaben bearbeiten</Link>
      </p>
    </div>
  );
}

function TaeglicheSuche({ suche, onChange }: { suche: { aktiv: boolean; zeiten: string[] }; onChange: (s: { aktiv?: boolean; zeiten?: string[] }) => void }) {
  const [neu, setNeu] = useState('');
  const beschreibung = suche.aktiv ? (suche.zeiten.length === 0 ? 'Keine Uhrzeit gewählt' : `Jeden Tag um ${aufzaehlen(suche.zeiten)}`) : 'Ausgeschaltet';
  const hinzufuegen = (e: FormEvent) => {
    e.preventDefault();
    if (istUhrzeit(neu) && !suche.zeiten.includes(neu)) {
      onChange({ zeiten: [...suche.zeiten, neu].sort() });
    }
    setNeu('');
  };
  return (
    <div className="einst-suche">
      <div className="einst-suche-kopf">
        <span>{beschreibung}</span>
        <Toggle
          label="Tägliche Suche"
          checked={suche.aktiv}
          onChange={(an) => onChange(an && suche.zeiten.length === 0 ? { aktiv: an, zeiten: ['06:00'] } : { aktiv: an })}
        />
      </div>
      {suche.aktiv && (
        <>
          <ul className="stichwoerter-liste" aria-label="Uhrzeiten der Suche">
            {suche.zeiten.map((z) => (
              <li key={z} className="stichwort">
                <span>{z}</span>
                <button
                  type="button"
                  aria-label={`${z} entfernen`}
                  disabled={suche.zeiten.length === 1}
                  onClick={() => onChange({ zeiten: suche.zeiten.filter((x) => x !== z) })}
                >
                  <svg viewBox="0 0 12 12" aria-hidden="true">
                    <path d="m2 2 8 8M10 2l-8 8" />
                  </svg>
                </button>
              </li>
            ))}
          </ul>
          <form className="einst-uhrzeit" onSubmit={hinzufuegen}>
            <UhrzeitFeld label="Uhrzeit hinzufügen" value={neu} onChange={setNeu} />
            <Button type="submit" disabled={!istUhrzeit(neu)}>
              Hinzufügen
            </Button>
          </form>
        </>
      )}
    </div>
  );
}

/** «06:00», «06:00 und 10:00», «06:00, 10:00 und 14:00» */
const aufzaehlen = (l: string[]) => (l.length < 2 ? l.join('') : `${l.slice(0, -1).join(', ')} und ${l[l.length - 1]}`);

/** Die Ablage steht nicht in den Einstellungen, sondern in STELLWERK_ABLAGE: hier nur ihr Zustand und die Standard-Beilagen. */
function Beilagen({ gewaehlt, onChange }: { gewaehlt: string[]; onChange: (namen: string[]) => void }) {
  const ablage = useApi((signal) => ablageLesen({ signal }), [], { intervallMs: 60_000 });
  if (ablage.zustand === 'laden') return <Skeleton anzahl={1} />;
  if (ablage.zustand === 'fehler') return <FehlerZustand titel="Ablage nicht geladen" fehler={ablage.fehler} onNochmals={ablage.neuLaden} />;
  const a = ablage.daten;
  if (!a.eingerichtet) return <p className="feld-hinweis">Es ist keine Ablage eingerichtet. Mit STELLWERK_ABLAGE bindest du einen Ordner ein, zum Beispiel auf dem NAS.</p>;
  return (
    <div className="einst-beilagen">
      {a.erreichbar ? (
        <BeilagenHaken beilagen={a.beilagen} gewaehlt={gewaehlt} onChange={onChange} />
      ) : (
        <>
          <p className="einst-claude-aus" role="status">
            Ablage nicht erreichbar
          </p>
          <p className="feld-hinweis">Stellwerk läuft weiter und holt die Kopien nach. Prüf, ob der Ordner eingebunden ist und den Ordner «Beilagen» enthält.</p>
          <Button onClick={ablage.neuLaden}>Ablage nochmals prüfen</Button>
        </>
      )}
      {a.erreichbar && a.fehler && <p className="feld-fehler">{a.fehler}</p>}
    </div>
  );
}

function ClaudeStatus({ claude, onPruefen }: { claude: { port_aktiv: boolean; zuletzt: string | null }; onPruefen: () => Promise<void> }) {
  const [prueft, setPrueft] = useState(false);
  const [fehler, setFehler] = useState(false);
  async function pruefen() {
    setPrueft(true);
    setFehler(false);
    try {
      await onPruefen();
    } catch {
      setFehler(true);
    } finally {
      setPrueft(false);
    }
  }
  return (
    <div className="einst-claude">
      <div>
        {claude.port_aktiv ? (
          <>
            <p className="einst-claude-ok">Zugang aktiv</p>
            <p className="feld-hinweis">{claude.zuletzt ? `Letzter Zugriff ${datumZeitCH(claude.zuletzt)}` : 'Claude hat noch nicht zugegriffen.'}</p>
          </>
        ) : (
          <>
            <p className="einst-claude-aus">Zugang nicht aktiv</p>
            <p className="feld-hinweis">Der Zugang für Claude ist auf diesem Server ausgeschaltet. Mit STELLWERK_API_ADRESSE schaltest du ihn ein.</p>
          </>
        )}
        {fehler && (
          <p className="feld-fehler" role="alert">
            Der Server hat nicht geantwortet.
          </p>
        )}
      </div>
      <Button onClick={() => void pruefen()} disabled={prueft}>
        {prueft ? 'Prüft' : 'Prüfen'}
      </Button>
    </div>
  );
}
