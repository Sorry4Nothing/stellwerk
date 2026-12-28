import { useId, useRef, useState } from 'react';
import type { NachweisEintrag, NachweisZustand } from '../../api';
import { Button, isoZuCH } from '../../ui';
import { ORT_HINWEIS, felder, kopieren } from './logik';

const KREIS = 'M10 2.5a7.5 7.5 0 1 1 0 15a7.5 7.5 0 0 1 0-15Z';
/** Jeder Stand hat Form und Text, die Farbe ist nur Zusatz. */
const STAND: Record<NachweisZustand, { form: string; ton: string; name: string }> = {
  offen: { form: KREIS, ton: 'still', name: 'Offen' },
  uebertragen: { form: 'm3.5 10.5 4.5 4.5 8.5-10', ton: 'fertig', name: 'Übertragen' },
  fehlgeschlagen: { form: 'm5 5 10 10M15 5 5 15', ton: 'dran', name: 'Fehlgeschlagen' },
};

export function Stand({ zustand }: { zustand: NachweisZustand }) {
  const s = STAND[zustand];
  return (
    <span className={`versand-stand versand-ton-${s.ton}`}>
      <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={s.form} />
      </svg>
      <span>{s.name}</span>
    </span>
  );
}

export const eintragName = (e: { firma: string; titel: string }) => e.firma || e.titel;

interface Props {
  e: NachweisEintrag;
  offen: boolean;
  laeuft: boolean;
  onUmschalten: () => void;
  onZustand: (z: NachweisZustand) => void;
  onFehlschlag: () => void;
  onErgaenzen: () => void;
  onKorrigieren: () => void;
  onZuruecknehmen: () => void;
}

/** Eine Bewerbung zum Aufklappen: alle Felder in der Reihenfolge der Maske, darunter der Schritt danach. */
export function Eintrag({ e, offen, laeuft, onUmschalten, onZustand, onFehlschlag, onErgaenzen, onKorrigieren, onZuruecknehmen }: Props) {
  const id = useId();
  const uebertragen = e.zustand === 'uebertragen';
  return (
    <li className="karte nw-eintrag">
      <h3>
        <button type="button" className="nw-kopf" aria-expanded={offen} aria-controls={offen ? id : undefined} onClick={onUmschalten}>
          <span className="nw-name">
            <span>{eintragName(e)}</span>
            <span className="nw-leise">
              {isoZuCH(e.datum)}
              {e.von_hand ? ', selbst verschickt' : ''}
              {e.firma ? `, ${e.titel}` : ''}
            </span>
          </span>
          <Stand zustand={e.zustand} />
          <svg className="nw-pfeil" viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="m5 7.5 5 5 5-5" />
          </svg>
        </button>
      </h3>
      {offen && (
        <div id={id} className="nw-inhalt">
          {e.zustand === 'fehlgeschlagen' && <p className="nw-grund">Letzter Versuch: {e.grund || 'kein Grund notiert'}</p>}
          {uebertragen && <p className="nw-grund">Steht schon im Job-Room. Trag sie nicht nochmals ein.</p>}
          <Felder e={e} />
          {e.plz_ort && !e.strasse && <p className="nw-leise">PLZ und Ort: {ORT_HINWEIS}</p>}
          {e.fehlt.length > 0 && <p className="nw-leise">Was fehlt, weiss Stellwerk nicht sicher. Ergänze es hier oder trag es direkt im Job-Room ein.</p>}
          <div className="nw-knoepfe">
            {uebertragen ? (
              <Button disabled={laeuft} onClick={() => onZustand('offen')}>
                Zurück auf offen setzen
              </Button>
            ) : (
              <>
                {/* Danach liegt derselbe Knopf der nächsten Bewerbung unter dem Zeiger: ein Doppelklick darf sie nicht mit abhaken. */}
                <Button variante="primaer" disabled={laeuft} onClick={(ev) => ev.detail < 2 && onZustand('uebertragen')}>
                  Im Job-Room eingetragen
                </Button>
                <Button onClick={onFehlschlag}>Hat nicht geklappt</Button>
              </>
            )}
            <Button onClick={onErgaenzen}>Angaben ergänzen</Button>
            {e.von_hand && !uebertragen && (
              <>
                <Button onClick={onKorrigieren}>Datum oder Form ändern</Button>
                <Button disabled={laeuft} onClick={onZuruecknehmen}>
                  Doch nicht verschickt
                </Button>
              </>
            )}
          </div>
        </div>
      )}
    </li>
  );
}

function Felder({ e }: { e: NachweisEintrag }) {
  const werte = useRef(new Map<string, HTMLElement>());
  const [kopiert, setKopiert] = useState<ReadonlySet<string>>(new Set());
  const [meldung, setMeldung] = useState('');
  async function kopiere(schluessel: string, name: string) {
    const el = werte.current.get(schluessel);
    if (!el) return;
    const ok = await kopieren(el);
    if (ok) setKopiert((k) => new Set(k).add(schluessel));
    setMeldung(ok ? `${name} kopiert` : `${name} ist markiert. Kopier den Text mit Ctrl+C.`);
  }
  return (
    <>
      <dl className="nw-felder">
        {felder(e).map((f) => (
          <div key={f.schluessel}>
            <dt>{f.name}</dt>
            <dd>
              {f.fehlt && <span className="nw-fehlt">{f.wert ? 'PLZ fehlt: ' : 'Fehlt'}</span>}
              {f.wert && (
                <span
                  ref={(el) => {
                    if (el) werte.current.set(f.schluessel, el);
                    else werte.current.delete(f.schluessel);
                  }}
                >
                  {f.wert}
                </span>
              )}
            </dd>
            {f.wert && !f.waehlen && (
              <Button aria-label={`${f.name} kopieren`} onClick={() => void kopiere(f.schluessel, f.name)}>
                {kopiert.has(f.schluessel) ? 'Kopiert' : 'Kopieren'}
              </Button>
            )}
            {f.wert && f.waehlen && <span className="nw-leise">auswählen</span>}
          </div>
        ))}
      </dl>
      <p className={meldung.includes('markiert') ? 'nw-grund' : 'nur-screenreader'} role="status">
        {meldung}
      </p>
    </>
  );
}
