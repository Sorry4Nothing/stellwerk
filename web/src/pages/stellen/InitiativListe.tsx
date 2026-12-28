import { initiativListe, useApi, type Initiativ } from '../../api';
import { FehlerZustand, LeerZustand, Skeleton, datumCH } from '../../ui';
import { AussenLink } from './Bausteine';
import { mailAdresse, sichereAdresse } from './filter';

/** IT-Firmen, deren Karriereseite zu Initiativbewerbungen einlädt; daneben können Stellen ausgeschrieben sein. */
export function InitiativListe() {
  const stand = useApi((signal) => initiativListe({ signal }), [], { intervallMs: 60_000 });
  if (stand.zustand === 'laden') return <Skeleton anzahl={6} />;
  if (stand.zustand === 'fehler') return <FehlerZustand titel="Firmen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />;
  if (stand.daten.length === 0) {
    return (
      <LeerZustand
        titel="Noch keine Firma für eine Initiativbewerbung"
        text="Hier stehen IT-Firmen, deren Karriereseite zu Initiativbewerbungen einlädt."
      />
    );
  }
  return (
    <>
      <p className="stellen-satz">Die Karriereseiten dieser IT-Firmen laden zu Initiativbewerbungen ein. Du kannst dich hier auch ohne Inserat bewerben.</p>
      <ul className="stellen-liste" aria-label="Firmen für Initiativbewerbungen">
        {stand.daten.map((i) => (
          <Firma key={i.id} i={i} />
        ))}
      </ul>
    </>
  );
}

function Firma({ i }: { i: Initiativ }) {
  const seite = sichereAdresse(i.url);
  const mail = mailAdresse(i.kontakt);
  return (
    <li className="stellen-firma">
      <span className="stellen-zeile-text">
        <span className="stellen-zeile-titel">{i.firma || 'Firma unbekannt'}</span>
        <span className="stellen-zeile-angaben">{i.ort || 'Ort unbekannt'}</span>
      </span>
      <span className="stellen-firma-wege">
        {seite ? (
          <AussenLink href={seite}>
            Seite öffnen<span className="nur-screenreader"> von {i.firma}</span>
          </AussenLink>
        ) : (
          i.url && <span>{i.url}</span>
        )}
        {mail ? <a href={mail}>{i.kontakt.trim()}</a> : i.kontakt && <span>{i.kontakt}</span>}
      </span>
      <span className="stellen-zeile-datum">Zuletzt gesehen am {datumCH(i.zuletzt_gesehen)}</span>
    </li>
  );
}
