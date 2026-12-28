import { Suspense, lazy, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Link, NavLink, useLocation, useNavigationType, useOutlet } from 'react-router';
import { abbrechen, fertig, useReduziert } from '../bewegung';
import { Skeleton } from '../ui';
import { BewerbungenIcon, EinstellungenIcon, KarteIcon, Logo, QuellenIcon, StatistikIcon, StellenIcon } from './icons';
import { ProfilIcon } from '../pages/profil/ProfilIcon';
import { ErrorBoundary } from './ErrorBoundary';
import { ausschnitt, fahren, staffeln } from './seitenwechsel';
import './shell.css';

// Die Karte gehört zum Rahmen: nach dem ersten Besuch bleibt sie gemountet (MapLibre baut nichts neu auf),
// die anderen Seiten liegen als Panel darüber.
const Karte = lazy(() => import('../pages/karte'));

const EINTRAEGE = [
  { to: '/karte', label: 'Karte', icon: <KarteIcon /> },
  { to: '/stellen', label: 'Stellen', icon: <StellenIcon /> },
  { to: '/bewerbungen', label: 'Bewerbungen', icon: <BewerbungenIcon /> },
  { to: '/statistik', label: 'Statistik', icon: <StatistikIcon /> },
  { to: '/quellen', label: 'Quellen', icon: <QuellenIcon /> },
  { to: '/profil', label: 'Profil', icon: <ProfilIcon /> },
  { to: '/einstellungen', label: 'Einstellungen', icon: <EinstellungenIcon /> },
];

/** Rahmen um alle Seiten: Skip-Link, Navigation links, Inhalt. */
export function Layout() {
  const { pathname, state } = useLocation();
  // Beim Zurück gehört die Scrollposition dem Browser oder der Seite (Stellenliste), sonst beginnt jede Seite oben.
  const zurueck = useNavigationType() === 'POP' || (state as { zurueck?: boolean } | null)?.zurueck === true;
  const outlet = useOutlet();
  const istKarte = pathname === '/karte';
  const reduziert = useReduziert();
  const main = useRef<HTMLElement>(null);
  const halter = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);

  const [besucht, setBesucht] = useState(istKarte);
  if (istKarte && !besucht) setBesucht(true);
  // Das Panel steht, solange eine andere Seite offen ist, und noch bis es beim Zurück zur Karte zugefahren ist.
  const [panelDa, setPanelDa] = useState(!istKarte);
  if (!istKarte && !panelDa) setPanelDa(true);
  if (istKarte && panelDa && reduziert) setPanelDa(false);
  // Beim Zufahren zeigt das Panel noch die Seite, die es verlässt.
  const [letzte, setLetzte] = useState<{ pfad: string; el: ReactNode } | null>(null);
  if (!istKarte && letzte?.pfad !== pathname) setLetzte({ pfad: pathname, el: outlet });

  const frueher = useRef<{ pfad: string; karte: boolean } | null>(null);
  const laufend = useRef<(Animation | null)[]>([]);
  const von = useRef<string | undefined>(undefined);

  // Fokus und Titel sofort, nicht erst nach der Bewegung. Danach fährt das Panel, und die Inhalte kommen gestaffelt.
  useLayoutEffect(() => {
    const vor = frueher.current;
    frueher.current = { pfad: pathname, karte: istKarte };
    const el = panel.current;
    let weg = false;
    if (vor && vor.pfad !== pathname) {
      main.current?.focus({ preventScroll: true });
      if (!istKarte && !zurueck) window.scrollTo(0, 0);
      if (istKarte) document.title = 'Karte · Stellwerk';
      const start = von.current;
      von.current = undefined;
      if (istKarte) {
        const zu = el ? fahren(el, false, start) : null;
        laufend.current = [zu, ...staffeln(halter.current?.querySelector('.karte-panel'), 60)];
        void fertig(zu).then(() => {
          if (!weg) setPanelDa(false);
        });
      } else {
        laufend.current = [vor.karte && el ? fahren(el, true, start) : null, ...staffeln(el)];
      }
    }
    return () => {
      weg = true;
      // Unterbrochen: von hier aus geht die nächste Fahrt weiter, statt zu springen.
      if (el && laufend.current.some((a) => a?.playState === 'running')) von.current = ausschnitt(el);
      laufend.current.forEach(abbrechen);
      laufend.current = [];
    };
    // `zurueck` gehört zum Wechsel von `pathname` und löst selbst keinen aus.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname, istKarte]);

  const inhalt = istKarte ? letzte?.el : outlet;
  const fallback = <Skeleton art="karte" anzahl={3} />;

  return (
    <>
      <a className="skip-link" href="#inhalt" onClick={(e) => { e.preventDefault(); main.current?.focus(); }}>
        Zum Inhalt springen
      </a>
      <div className="leiste">
        <div className="logo">
          <Logo />
        </div>
        <nav aria-label="Hauptnavigation">
          {EINTRAEGE.map((e) =>
            // «Zur Freigabe» gehört zu den Bewerbungen, hat aber eine eigene Adresse.
            e.to === '/bewerbungen' && pathname.startsWith('/freigabe') ? (
              <Link key={e.to} to={e.to} className="leiste-eintrag" aria-current="page">
                {e.icon}
                {e.label}
              </Link>
            ) : (
              <NavLink key={e.to} to={e.to} className="leiste-eintrag">
                {e.icon}
                {e.label}
              </NavLink>
            ),
          )}
        </nav>
      </div>
      <main id="inhalt" className="huelle" ref={main} tabIndex={-1}>
        {besucht && (
          <div className="karte-halter" ref={halter} inert={!istKarte} aria-hidden={istKarte ? undefined : true}>
            <ErrorBoundary>
              <Suspense fallback={fallback}>
                <Karte />
              </Suspense>
            </ErrorBoundary>
          </div>
        )}
        {panelDa && (
          <div className="seite seiten-panel" ref={panel} inert={istKarte} aria-hidden={istKarte ? true : undefined}>
            <ErrorBoundary key={istKarte ? letzte?.pfad : pathname}>
              <Suspense fallback={fallback}>{inhalt}</Suspense>
            </ErrorBoundary>
          </div>
        )}
      </main>
    </>
  );
}
