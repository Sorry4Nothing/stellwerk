// Platzhalter: gehört später dem Seitenagenten «Stellen».
import { useParams } from 'react-router';
import { jobLesen, useApi } from '../../api';
import { ApiFehler } from '../../api/client';
import { ButtonLink, FehlerZustand, Fehlerseite, Skeleton, useSeitentitel } from '../../ui';

export default function StelleDetail() {
  const id = Number(useParams().id);
  useSeitentitel('Stelle');
  const stand = useApi((signal) => jobLesen(id, { signal }), [id]);

  if (stand.zustand === 'fehler' && stand.fehler instanceof ApiFehler && stand.fehler.status === 404) {
    return (
      <Fehlerseite
        code="404"
        gleis="ring"
        titel="Diese Stelle ist nicht mehr da"
        text="Sie wurde gelöscht oder nie gespeichert. Deine Bewerbungen sind davon nicht betroffen."
        aktionen={
          <>
            <ButtonLink to="/stellen" variante="primaer">Zu den Stellen</ButtonLink>
            <ButtonLink to="/bewerbungen">Zu den Bewerbungen</ButtonLink>
          </>
        }
      />
    );
  }
  return (
    <>
      <div className="seitenkopf">
        <h1>{stand.zustand === 'fertig' ? stand.daten.titel : 'Stelle'}</h1>
      </div>
      {stand.zustand === 'laden' && <Skeleton art="karte" anzahl={2} />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Stelle nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />
      )}
    </>
  );
}
