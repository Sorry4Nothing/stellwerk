import { Suspense, useEffect, useRef } from 'react';
import { NavLink, Outlet, useLocation } from 'react-router';
import { useAuth } from '../auth/Auth';
import { Skeleton } from '../ui';
import { useDesign } from './design';
import { AbmeldenIcon, BewerbungenIcon, DesignIcon, Logo, QuellenIcon, StellenIcon } from './icons';
import { ErrorBoundary } from './ErrorBoundary';
import './shell.css';

const EINTRAEGE = [
  { to: '/stellen', label: 'Stellen', icon: <StellenIcon /> },
  { to: '/bewerbungen', label: 'Bewerbungen', icon: <BewerbungenIcon /> },
  { to: '/quellen', label: 'Quellen', icon: <QuellenIcon /> },
];

/** Rahmen um alle Seiten: Skip-Link, Navigation (links ab Tablet, sonst unten), Inhalt. */
export function Layout() {
  const { abmelden } = useAuth();
  const [design, umschalten] = useDesign();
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
        <div className="werkzeuge" role="group" aria-label="Werkzeuge">
          <button type="button" className="leiste-eintrag" onClick={umschalten}>
            <span className="leiste-marke">
              <DesignIcon />
              {design === 'dunkel' ? 'Hell' : 'Dunkel'}
            </span>
          </button>
          <button type="button" className="leiste-eintrag" onClick={abmelden}>
            <span className="leiste-marke">
              <AbmeldenIcon />
              Abmelden
            </span>
          </button>
        </div>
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
