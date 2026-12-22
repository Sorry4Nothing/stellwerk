// Platzhalter: gehört später dem Seitenagenten «Bewerbungen». Tafel hier ersetzen.
import { bewerbungen, useApi } from '../../api';
import { ButtonLink, FehlerZustand, LeerZustand, Skeleton, useSeitentitel } from '../../ui';

export default function BewerbungenSeite() {
  useSeitentitel('Bewerbungen');
  const stand = useApi((signal) => bewerbungen({ signal }));
  return (
    <>
      <div className="seitenkopf">
        <h1>Bewerbungen</h1>
      </div>
      {stand.zustand === 'laden' && <Skeleton art="karte" />}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Bewerbungen nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />
      )}
      {stand.zustand === 'fertig' && stand.daten.length === 0 && (
        <LeerZustand
          titel="Noch keine Bewerbung unterwegs"
          text="Bestell zu einer passenden Stelle ein Dossier, dann erscheint sie hier."
          aktion={<ButtonLink to="/stellen" variante="primaer">Stellen ansehen</ButtonLink>}
        />
      )}
      {stand.zustand === 'fertig' && stand.daten.length > 0 && <p>{stand.daten.length} Bewerbungen geladen.</p>}
    </>
  );
}
