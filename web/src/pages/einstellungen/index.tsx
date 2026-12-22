// Einstellungen: alles auf einer Seite, jederzeit offen, speichert automatisch. Rechts die Karte, die sofort reagiert.
import { useId, useState, type FormEvent, type ReactNode } from 'react';
import { Button, FehlerZustand, Segment, Skeleton, Toggle, datumZeitCH, parseDatumCH, useSeitentitel } from '../../ui';
import { KartenFlaeche } from '../karte/KartenFlaeche';
import { SpeicherAnzeige, SpeicherFehler } from '../karte/SpeicherAnzeige';
import { Stichwoerter } from '../karte/Stichwoerter';
import { UmkreisRegler } from '../karte/UmkreisRegler';
import { imUmkreis } from '../karte/logik';
import { useEinstellungen } from '../karte/useEinstellungen';
import { useKarte } from '../karte/useKarte';
import '../karte/karte.css';
import './einstellungen.css';

const PENSUM = [
  { wert: '0', label: 'Egal' },
  { wert: '60', label: '60–100 %' },
  { wert: '80', label: '80–100 %' },
  { wert: '100', label: '100 %' },
] as const;

/** 2027-02-01 -> 01.02.2027 */
const isoZuCH = (iso: string) => (iso ? iso.split('-').reverse().join('.') : '');

/** Liest 01.02.2027 und gibt 2027-02-01 zurück; ungültig ergibt null. Leer ist erlaubt (kein Datum). */
function chZuIso(text: string): string | null {
  if (!text.trim()) return '';
  const d = parseDatumCH(text);
  if (!d) return null;
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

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

        <Zeile titel="Zuhause" fuer="einst-adresse">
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

        <Zeile titel="Start frühestens" fuer="einst-start">
          <StartDatum start={e.start_datum} onChange={(iso) => einst.aendern({ start_datum: iso })} />
        </Zeile>

        <Zeile titel="Tägliche Suche" gruppe>
          <TaeglicheSuche suche={e.suche} onChange={(s) => einst.aendern({ suche: s }, 250)} />
        </Zeile>

        <Zeile titel="Claude" gruppe>
          <ClaudeStatus claude={e.claude} onPruefen={einst.auffrischen} />
        </Zeile>
      </div>

      <div className="einst-karte">
        <KartenFlaeche zuhause={e.zuhause} umkreisKm={e.umkreis_km} treffer={treffer} onUmkreis={(km) => einst.aendern({ umkreis_km: km })} />
      </div>
    </div>
  );
}

/** Eine Zeile: links der Name, rechts die Eingabe. `fuer` verknüpft den Namen mit einem Feld, `gruppe` benennt mehrere Bedienelemente. */
function Zeile({ titel, fuer, gruppe, hinweis, children }: { titel: string; fuer?: string; gruppe?: boolean; hinweis?: string; children: ReactNode }) {
  const id = useId();
  return (
    <div className="einst-zeile" role={gruppe ? 'group' : undefined} aria-labelledby={gruppe ? id : undefined}>
      <div className="einst-name">
        {fuer ? (
          <label id={id} htmlFor={fuer}>
            {titel}
          </label>
        ) : (
          <span id={id}>{titel}</span>
        )}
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
      <input
        id="einst-adresse"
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
      <input
        id="einst-start"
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

function TaeglicheSuche({ suche, onChange }: { suche: { aktiv: boolean; zeiten: string[] }; onChange: (s: { aktiv?: boolean; zeiten?: string[] }) => void }) {
  const [neu, setNeu] = useState('');
  const zeitId = useId();
  const beschreibung = suche.aktiv ? (suche.zeiten.length === 0 ? 'Keine Uhrzeit gewählt' : `Jeden Tag um ${aufzaehlen(suche.zeiten)}`) : 'Ausgeschaltet';
  const hinzufuegen = (e: FormEvent) => {
    e.preventDefault();
    if (/^\d{2}:\d{2}$/.test(neu) && !suche.zeiten.includes(neu)) {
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
            <label htmlFor={zeitId}>Uhrzeit hinzufügen</label>
            <input id={zeitId} type="time" value={neu} onChange={(e) => setNeu(e.target.value)} />
            <Button type="submit" disabled={neu === ''}>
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
