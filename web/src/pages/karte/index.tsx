// Karte: Zuhause in der Mitte, Umkreis per Regler oder Ziehen, Treffer als Punkte, links die Liste.
import { useRef, useState } from 'react';
import { ApiFehler, KEINE_ANTWORT, jobAendern, laufStarten, useNeueStellen, type KarteTreffer } from '../../api';
import { Button, FehlerZustand, LeerZustand, NeueStellenHinweis, Skeleton, useSeitentitel, useToast } from '../../ui';
import { AdresseEingeben } from './AdresseEingeben';
import { KartenFlaeche } from './KartenFlaeche';
import { SpeicherAnzeige, SpeicherFehler } from './SpeicherAnzeige';
import { Stichwoerter } from './Stichwoerter';
import { Trefferliste } from './Trefferliste';
import { UmkreisRegler } from './UmkreisRegler';
import { imUmkreis, naechsteAusserhalb, sortieren, type Sortierung } from './logik';
import { useEinstellungen } from './useEinstellungen';
import { useKarte } from './useKarte';
import './karte.css';

const fehlerText = (e: unknown) => (e instanceof ApiFehler && !e.keineAntwort ? e.message : KEINE_ANTWORT);

export default function KartenSeite() {
  useSeitentitel('Karte');
  const toast = useToast();
  const karte = useKarte();
  const { bekannte: alle, neu, zeigen: neueZeigen } = useNeueStellen(karte.daten?.treffer);
  const einst = useEinstellungen(karte.neuLaden);
  const [gewaehlt, setGewaehlt] = useState<number | null>(null);
  const [sortierung, setSortierung] = useState<Sortierung>('match');
  const nachlader = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  if (einst.zustand === 'fehler') {
    return <FehlerZustand titel="Einstellungen nicht geladen" fehler={einst.fehler} onNochmals={einst.neuLaden} />;
  }
  if (einst.zustand === 'laden' || !einst.daten) {
    return (
      <div className="karte-seite">
        <div className="karte-panel">
          <h1 className="karte-kopf">Karte wird geladen</h1>
          <Skeleton art="zeile" anzahl={6} />
        </div>
        <div className="karte-buehne">
          <KartenFlaeche zuhause={null} umkreisKm={20} treffer={[]} />
        </div>
      </div>
    );
  }

  const e = einst.daten;
  if (!e.zuhause) {
    return (
      <div className="karte-seite">
        <div className="karte-panel">
          <AdresseEingeben onSuchen={einst.adresseSetzen} sucht={einst.adresseSucht} fehler={einst.adressFehler} />
        </div>
        <div className="karte-buehne">
          <KartenFlaeche zuhause={null} umkreisKm={e.umkreis_km} treffer={[]} />
        </div>
      </div>
    );
  }

  const imKreis = alle.filter((t) => imUmkreis(t, e.umkreis_km));
  const passend = imKreis.filter((t) => t.stichwort);
  const sichtbar = sortieren(passend, sortierung);
  const ohneOrt = alle.filter((t) => t.distanz_km === null && t.stichwort);
  const nurStichwoerter = imKreis.length - passend.length;
  const neuAnzahl = neu.filter((t) => t.stichwort && imUmkreis(t, e.umkreis_km)).length;
  const orteOffen = karte.daten?.ortungen_offen ?? 0;

  async function suchen() {
    try {
      await laufStarten();
      toast.zeige({ text: 'Die Suche läuft. Neue Stellen erscheinen hier.' });
      clearTimeout(nachlader.current);
      nachlader.current = setTimeout(karte.neuLaden, 5000);
    } catch (err) {
      toast.zeige({ text: `Die Suche konnte nicht starten. ${fehlerText(err)}` });
    }
  }

  async function passtNicht(t: KarteTreffer) {
    try {
      await jobAendern(t.id, { status: 'passt_nicht', status_notiz: 'Auf der Karte ausgeblendet' });
    } catch (err) {
      toast.zeige({ text: `«${t.titel}» liess sich nicht ausblenden. ${fehlerText(err)}` });
      return;
    }
    setGewaehlt(null);
    karte.neuLaden();
    toast.zeige({
      text: `${t.firma || t.titel} ausgeblendet`,
      aktion: {
        label: 'Rückgängig',
        onClick: () => {
          jobAendern(t.id, { status: t.status, status_notiz: 'Ausblenden rückgängig' }).then(karte.neuLaden, (err: unknown) =>
            toast.zeige({ text: `Das liess sich nicht rückgängig machen. ${fehlerText(err)}` }),
          );
        },
      },
    });
  }

  function leerHinweis() {
    if (nurStichwoerter > 0) {
      return (
        <LeerZustand
          titel="Keine Stelle zu diesen Stichwörtern"
          text="Zu diesen Stichwörtern gibt es gerade keine Stellen."
          aktion={<Button onClick={() => einst.aendern({ stichwoerter: [] }, 150)}>Alle Stichwörter entfernen</Button>}
        />
      );
    }
    const naechste = naechsteAusserhalb(alle, e.umkreis_km);
    if (naechste?.distanz_km != null) {
      const ziel = Math.min(100, Math.ceil(naechste.distanz_km));
      const anzahl = alle.filter((t) => t.stichwort && t.distanz_km !== null && t.distanz_km <= ziel).length;
      return (
        <LeerZustand
          titel={`Nichts in ${e.umkreis_km} km`}
          text={`In ${e.umkreis_km} km gibt es gerade nichts. Etwas weiter weg ${anzahl === 1 ? 'wartet 1 Stelle' : `warten ${anzahl} Stellen`}.`}
          aktion={
            <Button variante="primaer" onClick={() => einst.aendern({ umkreis_km: ziel }, 150)}>
              Umkreis auf {ziel} km vergrössern
            </Button>
          }
        />
      );
    }
    return <LeerZustand titel="Noch keine Stellen" text="Sobald die Suche etwas findet, erscheint es hier und auf der Karte." />;
  }

  const laedt = karte.zustand === 'laden';
  return (
    <div className="karte-seite">
      <div className="karte-panel">
        {laedt ? (
          <>
            <h1 className="karte-kopf">Stellen werden geladen</h1>
            <Skeleton art="zeile" anzahl={6} />
          </>
        ) : karte.zustand === 'fehler' ? (
          <FehlerZustand titel="Karte nicht geladen" fehler={karte.fehler} onNochmals={karte.neuLaden} />
        ) : (
          <>
            <h1 className="karte-kopf">
              <span className="karte-anzahl">{passend.length}</span>
              {passend.length === 1 ? 'Stelle' : 'Stellen'} in {e.umkreis_km} km
            </h1>
            {orteOffen > 0 && (
              <p className="karte-hinweis" role="status">
                Die Lage von {orteOffen} {orteOffen === 1 ? 'Ort' : 'Orten'} wird noch gesucht.
              </p>
            )}
            <NeueStellenHinweis anzahl={neuAnzahl} onZeigen={neueZeigen} />
            {passend.length === 0 && ohneOrt.length === 0 ? (
              leerHinweis()
            ) : (
              <Trefferliste
                treffer={sichtbar}
                ohneOrt={ohneOrt}
                sortierung={sortierung}
                onSortierung={setSortierung}
                gewaehlt={gewaehlt}
                onWaehlen={setGewaehlt}
                onPasstNicht={(t) => void passtNicht(t)}
              />
            )}
          </>
        )}
        <SpeicherFehler fehler={einst.speicherFehler} onNochmals={() => void einst.nochmals()} />
      </div>

      <div className="karte-buehne">
        <div className="karte-leiste">
          <Stichwoerter fuerKartenleiste stichwoerter={e.stichwoerter} onChange={(s) => einst.aendern({ stichwoerter: s }, 250)} />
          <Button variante="primaer" onClick={() => void suchen()}>
            Jetzt suchen
          </Button>
        </div>
        <KartenFlaeche
          zuhause={e.zuhause}
          umkreisKm={e.umkreis_km}
          treffer={passend}
          gewaehlt={gewaehlt}
          onWaehlen={(id) => setGewaehlt((alt) => (alt === id ? null : id))}
          onUmkreis={(km) => einst.aendern({ umkreis_km: km })}
        />
        <div className="karte-regler">
          <UmkreisRegler km={e.umkreis_km} onChange={(km) => einst.aendern({ umkreis_km: km })} mitKnoepfen />
          <SpeicherAnzeige stand={einst.speicher} />
        </div>
      </div>
    </div>
  );
}
