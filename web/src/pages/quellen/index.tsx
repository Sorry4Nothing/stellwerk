// Platzhalter: gehört später dem Seitenagenten «Quellen». Liste und Formular hier ersetzen.
import { quellenListe, useApi } from '../../api';
import { FehlerZustand, LeerZustand, Skeleton, useSeitentitel } from '../../ui';

export default function QuellenSeite() {
  useSeitentitel('Quellen');
  const stand = useApi((signal) => quellenListe({ signal }));
  return (
    <>
      <div className="seitenkopf">
        <h1>Quellen</h1>
      </div>
      {stand.zustand === 'laden' && <Skeleton />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Quellen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />
      )}
      {stand.zustand === 'fertig' && stand.daten.length === 0 && (
        <LeerZustand titel="Noch keine Quelle" text="Füg eine Firma, ein Portal oder den Absender deiner Job-Mails hinzu." />
      )}
      {stand.zustand === 'fertig' && stand.daten.length > 0 && <p>{stand.daten.length} Quellen geladen.</p>}
    </>
  );
}
