// Platzhalter: gehört später dem Seitenagenten «Stellen». Liste hier ersetzen.
import { jobsListe, useApi } from '../../api';
import { FehlerZustand, LeerZustand, Skeleton, useSeitentitel } from '../../ui';

export default function StellenSeite() {
  useSeitentitel('Stellen');
  const stand = useApi((signal) => jobsListe({ sortierung: 'match' }, { signal }));
  return (
    <>
      <div className="seitenkopf">
        <h1>Stellen</h1>
      </div>
      {stand.zustand === 'laden' && <Skeleton />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Stellen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />
      )}
      {stand.zustand === 'fertig' && stand.daten.length === 0 && (
        <LeerZustand titel="Noch keine Stelle gefunden" text="Sobald eine Quelle Stellen findet, erscheinen sie hier." />
      )}
      {stand.zustand === 'fertig' && stand.daten.length > 0 && <p>{stand.daten.length} Stellen geladen.</p>}
    </>
  );
}
