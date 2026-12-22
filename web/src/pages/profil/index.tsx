import { ApiFehler, LEBENSLAUF_URL, lebenslaufUebernehmen } from '../../api';
import { Button, FehlerZustand, Skeleton, useSeitentitel, useToast } from '../../ui';
import { Angaben } from './Angaben';
import { Erfahrung } from './Erfahrung';
import { Kenntnisse } from './Kenntnisse';
import { Lebenslauf } from './Lebenslauf';
import { ueberschrift } from './logik';
import { Unterschiede } from './Unterschiede';
import { useProfil } from './useProfil';
import './profil.css';

export default function ProfilSeite() {
  useSeitentitel('Profil');
  const toast = useToast();
  const { geladen, daten, aendern, stand, ungespeichert, nochmals } = useProfil();

  if (!daten) {
    if (geladen.zustand === 'fehler') {
      return (
        <>
          <div className="seitenkopf">
            <h1>Profil</h1>
          </div>
          <FehlerZustand titel="Profil nicht geladen" fehler={geladen.fehler} onNochmals={geladen.neuLaden} />
        </>
      );
    }
    return (
      <>
        <div className="seitenkopf">
          <h1>Profil</h1>
        </div>
        <Skeleton art="zeile" anzahl={6} />
      </>
    );
  }

  const { profil } = daten;
  const kopf = ueberschrift(profil);

  /** Übernimmt die gewählten Unterschiede (leer = nichts übernehmen). Scheitert es, bleibt die Auswahl sichtbar. */
  async function entscheiden(ids: string[]) {
    try {
      const s = await lebenslaufUebernehmen(daten!.upload_id, ids);
      stand(s);
      toast.zeige({
        text: ids.length === 0 ? 'Es wurde nichts übernommen.' : `${ids.length} ${ids.length === 1 ? 'Unterschied' : 'Unterschiede'} übernommen.`,
      });
    } catch (e) {
      const text =
        e instanceof ApiFehler && !e.keineAntwort ? e.message : 'Der Server hat nicht geantwortet. Es ist nichts verloren, versuch es nochmals.';
      toast.zeige({ text });
      if (e instanceof ApiFehler && e.status === 409) geladen.neuLaden();
    }
  }

  return (
    <>
      <div className="seitenkopf pr-kopf">
        <div>
          <h1>{kopf.titel}</h1>
          {kopf.unter && <p className="pr-unter">{kopf.unter}</p>}
        </div>
        {daten.lebenslauf && (
          <a className="btn" href={LEBENSLAUF_URL} download>
            Lebenslauf herunterladen
          </a>
        )}
      </div>

      {ungespeichert && (
        <div className="pr-ungespeichert" role="alert">
          <h2>Nicht gespeichert</h2>
          <p>{ungespeichert.text}</p>
          <Button onClick={nochmals}>Nochmals speichern</Button>
        </div>
      )}

      <div className="pr-raster">
        <div className="pr-links">
          {daten.unterschiede.length > 0 && <Unterschiede key={daten.upload_id} unterschiede={daten.unterschiede} onEntscheiden={entscheiden} />}
          <Kenntnisse profil={profil} aendern={aendern} />
          <Erfahrung profil={profil} aendern={aendern} />
        </div>
        <div className="pr-rechts">
          <Lebenslauf stand={daten} onStand={stand} />
          <Angaben key={daten.version} profil={profil} aendern={aendern} />
        </div>
      </div>
    </>
  );
}
