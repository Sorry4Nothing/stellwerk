// Nachweis der Arbeitsbemühungen: alle Felder zum Kopieren in den Job-Room. Stellwerk überträgt nichts selbst.
import { useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { useSearchParams } from 'react-router';
import { nachweisLesen, nachweisVonHand, nachweisZustand, useApi, type NachweisEintrag, type NachweisMonat, type NachweisZustand } from '../../api';
import { Button, ButtonLink, FehlerZustand, LeerZustand, Skeleton, fehlerMeldung, isoZuCH, schweizerZeit, useSeitentitel, useToast, zahl } from '../../ui';
import { AussenLink } from '../stellen/Bausteine';
import { AngabenDialog, FehlschlagDialog, VonHandDialog } from './Dialoge';
import { Eintrag, eintragName } from './Eintrag';
import { fristText, monatJahr, monatPlus, monatsName } from './logik';
import './nachweis.css';

const JOB_ROOM = 'https://www.job-room.ch';

type Offen = { art: 'angaben' | 'fehlschlag' | 'von-hand'; e: NachweisEintrag } | { art: 'nachtragen'; e: NachweisMonat['ungezaehlte'][number] };

/** `uhr` ist nur für Tests: sie friert die Zeit ein. */
export default function NachweisSeite({ uhr = () => new Date() }: { uhr?: () => Date }) {
  useSeitentitel('Nachweis');
  const [suche] = useSearchParams();
  const gewaehlt = suche.get('monat') ?? '';
  const stand = useApi((signal) => nachweisLesen(gewaehlt || undefined, { signal }), [gewaehlt]);
  const heute = schweizerZeit(uhr()).datum;
  const monat = /^\d{4}-(0[1-9]|1[0-2])$/.test(gewaehlt) ? gewaehlt : heute.slice(0, 7);

  return (
    <>
      <div className="seitenkopf">
        <div>
          <h1>Nachweis {monatJahr(monat)}</h1>
          {stand.zustand === 'fertig' && stand.daten.aktiv && <Zahlen m={stand.daten} heute={heute} />}
        </div>
        <nav className="nw-knoepfe" aria-label="Monat wechseln">
          <ButtonLink to={`?monat=${monatPlus(monat, -1)}`}>{monatsName(monatPlus(monat, -1))}</ButtonLink>
          {monat < heute.slice(0, 7) && <ButtonLink to={`?monat=${monatPlus(monat, 1)}`}>{monatsName(monatPlus(monat, 1))}</ButtonLink>}
        </nav>
      </div>
      {stand.zustand === 'laden' && <Skeleton art="karte" anzahl={3} />}
      {stand.zustand === 'fehler' && <FehlerZustand titel="Nachweis nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />}
      {stand.zustand === 'fertig' && !stand.daten.aktiv && (
        <LeerZustand
          titel="Der Nachweis ist ausgeschaltet"
          text="Schalte ihn ein, wenn du dem RAV jeden Monat deine Arbeitsbemühungen meldest."
          aktion={
            <ButtonLink to="/einstellungen" variante="primaer">
              Einstellungen öffnen
            </ButtonLink>
          }
        />
      )}
      {stand.zustand === 'fertig' && stand.daten.aktiv && <Monat key={stand.daten.monat} m={stand.daten} neuLaden={stand.neuLaden} uhr={uhr} />}
    </>
  );
}

function Zahlen({ m, heute }: { m: NachweisMonat; heute: string }) {
  return (
    <p className="nw-leise">
      <strong>{m.ziel > 0 ? `${zahl(m.verschickt)} von ${zahl(m.ziel)} verschickt` : `${zahl(m.verschickt)} verschickt`}</strong>, {zahl(m.uebertragen)} im Job-Room,{' '}
      {heute > m.frist ? `Frist war am ${fristText(m.frist)}` : `Frist ${fristText(m.frist)}`}
    </p>
  );
}

function Monat({ m, neuLaden, uhr }: { m: NachweisMonat; neuLaden: () => void; uhr: () => Date }) {
  const toast = useToast();
  const titel = useRef<HTMLHeadingElement>(null);
  const [dialog, setDialog] = useState<Offen | null>(null);
  const [laeuft, setLaeuft] = useState(false);
  // undefined = noch nichts gewählt: dann ist die erste offene Bewerbung aufgeklappt.
  const [auf, setAuf] = useState<number | null | undefined>(undefined);
  const zuTun = m.eintraege.filter((e) => e.zustand !== 'uebertragen');
  const fertig = m.eintraege.filter((e) => e.zustand === 'uebertragen');
  const offenId = auf === undefined ? zuTun[0]?.job_id : auf;

  /** Speichert, lädt neu und setzt den Fokus auf die Liste: die Karte mit dem Knopf wandert weg. */
  async function tun(auftrag: () => Promise<unknown>, text: string, zurueck?: () => Promise<unknown>) {
    setLaeuft(true);
    try {
      await auftrag();
      setAuf(undefined);
      neuLaden();
      titel.current?.focus();
      toast.zeige({ text, aktion: zurueck && { label: 'Rückgängig', onClick: () => void tun(zurueck, 'Rückgängig gemacht.') } });
    } catch (e) {
      toast.zeige({ text: `Nicht gespeichert. ${fehlerMeldung(e)}` });
    } finally {
      setLaeuft(false);
    }
  }
  function setze(e: NachweisEintrag, z: NachweisZustand) {
    void tun(
      () => nachweisZustand(e.job_id, z),
      z === 'uebertragen' ? `${eintragName(e)} ist als übertragen abgehakt.` : `${eintragName(e)} ist wieder offen.`,
      () => nachweisZustand(e.job_id, e.zustand, e.grund),
    );
  }

  const zeile = (e: NachweisEintrag) => (
    <Eintrag
      key={e.job_id}
      e={e}
      offen={offenId === e.job_id}
      laeuft={laeuft}
      onUmschalten={() => setAuf(offenId === e.job_id ? null : e.job_id)}
      onZustand={(z) => setze(e, z)}
      onFehlschlag={() => setDialog({ art: 'fehlschlag', e })}
      onErgaenzen={() => setDialog({ art: 'angaben', e })}
      onKorrigieren={() => setDialog({ art: 'von-hand', e })}
      onZuruecknehmen={() =>
        void tun(
          () => nachweisVonHand(e.job_id, '', ''),
          `${eintragName(e)} zählt nicht mehr als verschickt.`,
          () => nachweisVonHand(e.job_id, e.datum, e.form),
        )
      }
    />
  );
  const basis = dialog && { jobId: dialog.e.job_id, name: eintragName(dialog.e), onSchliessen: () => setDialog(null), onGespeichert: neuLaden };
  /** Die Zeile mit dem Knopf wandert weg. Erst den Dialog schliessen: er gibt den Fokus sonst danach an sie zurück. */
  function nachgetragen() {
    neuLaden();
    flushSync(() => setDialog(null));
    titel.current?.focus();
  }

  return (
    <div className="nw-seite">
      <section aria-labelledby="nw-zu-tun">
        <h2 id="nw-zu-tun" ref={titel} tabIndex={-1}>
          {zuTun.length > 0 ? `${zahl(zuTun.length)} noch nicht im Job-Room` : m.eintraege.length > 0 ? 'Alles übertragen' : 'Noch nichts verschickt'}
        </h2>
        {zuTun.length > 0 ? (
          <>
            <p className="nw-text">
              Stellwerk trägt nichts selbst ein. Melde dich im Job-Room an, wähl «Arbeitsbemühungen» und dann «Erfassen», und übernimm die Felder. Hak hier jede Bewerbung ab, sobald sie dort gespeichert ist.
            </p>
            <p>
              <AussenLink href={JOB_ROOM} className="btn">
                Job-Room öffnen
              </AussenLink>
            </p>
            <ul className="nw-liste">{zuTun.map(zeile)}</ul>
          </>
        ) : (
          <p className="nw-text">
            {m.eintraege.length > 0
              ? `Alle Bewerbungen vom ${monatsName(m.monat)} sind abgehakt.`
              : 'Hier erscheint jede Bewerbung, die Stellwerk verschickt hat oder die du mit Datum und Form nachträgst. Testversand zählt nicht.'}
          </p>
        )}
      </section>

      {m.ungezaehlte.length > 0 && (
        <section aria-labelledby="nw-ungezaehlt">
          <h2 id="nw-ungezaehlt">{zahl(m.ungezaehlte.length)} ohne Datum und Form</h2>
          <p className="nw-text">Diese Stellen stehen auf «Beworben», aber nicht, wann und wie du dich beworben hast. Sie zählen erst, wenn du es angibst.</p>
          <ul className="nw-liste">
            {m.ungezaehlte.map((u) => (
              <li key={u.job_id} className="karte nw-zeile">
                <span className="nw-name">
                  <span>{eintragName(u)}</span>
                  <span className="nw-leise">
                    Seit {isoZuCH(u.datum)} auf «Beworben»{u.firma ? `, ${u.titel}` : ''}
                  </span>
                </span>
                <Button aria-label={`Datum und Form für ${eintragName(u)} angeben`} onClick={() => setDialog({ art: 'nachtragen', e: u })}>
                  Datum und Form angeben
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {fertig.length > 0 && (
        <section aria-labelledby="nw-fertig">
          <h2 id="nw-fertig">{zahl(fertig.length)} im Job-Room</h2>
          <ul className="nw-liste">{fertig.map(zeile)}</ul>
        </section>
      )}

      {basis && dialog.art === 'angaben' && <AngabenDialog {...basis} e={dialog.e} />}
      {basis && dialog.art === 'fehlschlag' && <FehlschlagDialog {...basis} />}
      {basis && dialog.art === 'von-hand' && <VonHandDialog {...basis} onGespeichert={nachgetragen} start={dialog.e} uhr={uhr} />}
      {basis && dialog.art === 'nachtragen' && <VonHandDialog {...basis} onGespeichert={nachgetragen} uhr={uhr} />}
    </div>
  );
}
