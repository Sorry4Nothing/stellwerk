import { Suspense, useEffect, useRef } from 'react';
import { NavLink, Outlet, useLocation } from 'react-router';
import { Skeleton } from '../ui';
import { BewerbungenIcon, EinstellungenIcon, KarteIcon, Logo, QuellenIcon, StatistikIcon, StellenIcon } from './icons';
import { ProfilIcon } from '../pages/profil/ProfilIcon';
import { ErrorBoundary } from './ErrorBoundary';
import './shell.css';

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
  const { pathname } = useLocation();
  const main = useRef<HTMLElement>(null);
  const erster = useRef(true);

  // Nach einem Seitenwechsel springt der Fokus auf den Inhalt, damit Tastatur und Screenreader nicht am alten Ort hängen.
  useEffect(() => {
    if (erster.current) {
      erster.current = false;
      return;
    }
    main.current?.focus({ preventScroll: true });
  }, [pathname]);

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
          {EINTRAEGE.map((e) => (
            <NavLink key={e.to} to={e.to} className="leiste-eintrag">
              <span className="leiste-marke">
                {e.icon}
                {e.label}
              </span>
            </NavLink>
          ))}
        </nav>
      </div>
      <main id="inhalt" className="seite" ref={main} tabIndex={-1}>
        <ErrorBoundary key={pathname}>
          <Suspense fallback={<Skeleton art="karte" anzahl={3} />}>
            <Outlet />
          </Suspense>
        </ErrorBoundary>
      </main>
    </>
  );
}
