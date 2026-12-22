import { useId, useState } from 'react';
import { statistik, useApi, type StatistikZeitraum } from '../../api';
import { ButtonLink, Button, FehlerZustand, LeerZustand, Segment, Skeleton, useSeitentitel } from '../../ui';
import { Gespraeche, Quoten } from './Quoten';
import { Gruppen } from './Gruppen';
import { Stand } from './Stand';
import { Zeitreihe } from './Zeitreihe';
import { zeitraumOptionen } from './logik';
import './statistik.css';

const echteUhr = () => new Date();

/** `uhr` ist nur für Tests: sie bestimmt den Monatsnamen im Umschalter. */
export default function StatistikSeite({ uhr = echteUhr }: { uhr?: () => Date }) {
  useSeitentitel('Statistik');
  const [zeitraum, setZeitraum] = useState<StatistikZeitraum>('monat');
  const [offen, setOffen] = useState(false);
  const stand = useApi((signal) => statistik(zeitraum, { signal }), [zeitraum], { intervallMs: 300_000 });
  const gespraecheId = useId();

  return (
    <>
      <div className="seitenkopf st-kopf">
        <h1>Statistik</h1>
        <Segment legende="Zeitraum" wert={zeitraum} optionen={zeitraumOptionen(uhr())} onChange={(z) => {
            setZeitraum(z);
            setOffen(false);
          }} />
      </div>

      {stand.zustand === 'laden' && (
        <div className="st-laden">
          <Skeleton art="karte" anzahl={6} />
        </div>
      )}
      {stand.zustand === 'fehler' && (
        <FehlerZustand titel="Statistik nicht geladen" fehler={stand.fehler} onNochmals={stand.neuLaden} />
      )}
      {stand.zustand === 'fertig' && stand.daten.beworben === 0 && (
        zeitraum === 'alle' ? (
          <LeerZustand
            titel="Noch nichts zu zählen"
            text="Sobald du die erste Bewerbung einträgst, siehst du hier deine Quoten."
            aktion={<ButtonLink to="/stellen" variante="primaer">Matches ansehen</ButtonLink>}
          />
        ) : (
          <LeerZustand
            titel="In diesem Monat noch keine Bewerbung"
            text="Wähle «Alles», um ältere Bewerbungen zu sehen."
            aktion={<Button variante="primaer" onClick={() => setZeitraum('alle')}>Alles anzeigen</Button>}
          />
        )
      )}
      {stand.zustand === 'fertig' && stand.daten.beworben > 0 && (
        <div className="st-raster">
          <Quoten st={stand.daten} offen={offen} onUmschalten={() => setOffen((o) => !o)} gespraecheId={gespraecheId} />
          <div className="st-rechts">
            <div hidden={offen}>
              <Stand st={stand.daten} />
            </div>
            <div hidden={!offen}>
              <Gespraeche st={stand.daten} id={gespraecheId} />
            </div>
          </div>
          <Gruppen titel="Bringt ein hoher Match mehr?" gruppen={stand.daten.nach_match} />
          <Gruppen titel="Welche Quelle bringt Gespräche?" gruppen={stand.daten.nach_quelle} />
          <Zeitreihe st={stand.daten} />
        </div>
      )}
    </>
  );
}
