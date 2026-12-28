// Zur Freigabe: alle Anschreiben, die Stellwerk geschrieben hat, das Dringende zuerst.
import { useState } from 'react';
import { Link } from 'react-router';
import { anschreibenListe, useApi, type AnschreibenKurz } from '../../api';
import { ButtonLink, FehlerZustand, LeerZustand, MatchAnzeige, Skeleton, useSeitentitel } from '../../ui';
import { ZustandAnzeige } from './Zustand';
import './freigabe.css';

const GRUPPEN: readonly { zustand: AnschreibenKurz['zustand']; titel: string }[] = [
  { zustand: 'entwurf', titel: 'Wartet auf dich' },
  { zustand: 'fehler', titel: 'Nicht fertig geworden' },
  { zustand: 'laeuft', titel: 'Wird geschrieben' },
  { zustand: 'freigegeben', titel: 'Freigegeben, noch nicht verschickt' },
  { zustand: 'verworfen', titel: 'Verworfen' },
];

const RUHIG_MS = 60_000;
const LAEUFT_MS = 3000;

export default function FreigabeSeite() {
  useSeitentitel('Zur Freigabe');
  const [takt, setTakt] = useState(RUHIG_MS);
  const stand = useApi((signal) => anschreibenListe({ signal }), [], { intervallMs: takt });
  const soll = stand.daten?.stellen.some((s) => s.zustand === 'laeuft') ? LAEUFT_MS : RUHIG_MS;
  if (soll !== takt) setTakt(soll);
  const u = stand.daten;

  return (
    <>
      <div className="seitenkopf">
        <div>
          <h1>Zur Freigabe</h1>
          {u && <p className="fg-leise">Heute {u.heute} von höchstens {u.hoechstens} Dossiers selbst erzeugt.</p>}
        </div>
        <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
      </div>

      {stand.zustand === 'laden' && <Skeleton anzahl={4} />}
      {stand.zustand === 'fehler' && <FehlerZustand titel="Anschreiben nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} ganzeSeite />}
      {u && !u.bereit && (
        <p className="fg-hinweis">
          <strong>Stellwerk kann noch keine Anschreiben erzeugen.</strong> {u.fehlt} <Link to="/einstellungen/angaben">Zu «Meine Angaben»</Link>
        </p>
      )}
      {u && u.bereit && !u.modell && (
        <p className="fg-hinweis">Auf dem Server ist kein lokales Modell eingerichtet. Einstieg und Firmensatz schreibst du je Stelle selbst.</p>
      )}
      {u && u.stellen.length === 0 && (
        <LeerZustand
          titel="Noch kein Anschreiben"
          text="Öffne eine passende Stelle und drück «Anschreiben schreiben». In den Einstellungen kannst du Dossiers ab einem Match auch von selbst erzeugen lassen."
          aktion={
            <div className="fg-knoepfe">
              <ButtonLink to="/stellen" variante="primaer">
                Stellen ansehen
              </ButtonLink>
              <ButtonLink to="/einstellungen">Zu den Einstellungen</ButtonLink>
            </div>
          }
        />
      )}
      {u &&
        GRUPPEN.map(({ zustand, titel }) => {
          const stellen = u.stellen.filter((s) => s.zustand === zustand);
          return (
            stellen.length > 0 && (
              <section key={zustand} className="fg-gruppe" aria-label={titel}>
                <h2>
                  {titel} <span className="fg-leise">{stellen.length}</span>
                </h2>
                <ul className="fg-liste">
                  {stellen.map((s) => (
                    <Zeile key={s.job_id} s={s} />
                  ))}
                </ul>
              </section>
            )
          );
        })}
    </>
  );
}

function Zeile({ s }: { s: AnschreibenKurz }) {
  const offen = s.zustand === 'entwurf' ? (s.sperren ?? []) : [];
  return (
    <li>
      <Link to={`/freigabe/${s.job_id}`} className="fg-zeile">
        <MatchAnzeige match={s.match} />
        <span className="fg-zeile-text">
          <strong>{s.titel}</strong>
          <span className="fg-leise">{[s.firma, s.ort].filter(Boolean).join(', ') || 'Firma und Ort unbekannt'}</span>
          {(s.zustand === 'fehler' || s.zustand === 'entwurf') && s.grund && <span className="fg-warnung">{s.grund}</span>}
          {offen.length > 0 && <span className="fg-warnung">{offen.join(', ')}</span>}
          {s.veraltet && s.zustand !== 'verworfen' && <span className="fg-warnung">Deine Angaben haben sich seither geändert</span>}
        </span>
        <span className="fg-zeile-stand">
          <ZustandAnzeige zustand={s.zustand} />
          {s.automatisch && <span className="fg-leise">Selbst erzeugt</span>}
        </span>
      </Link>
    </li>
  );
}
