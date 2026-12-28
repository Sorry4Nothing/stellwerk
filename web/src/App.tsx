// Routen. Seiten laden faul: jede Seite hat ihren eigenen Ordner unter pages/.
import { lazy, useState } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { Layout } from './shell/Layout';
import NotFound from './pages/NotFound';
import { StartPruefung } from './shell/StartPruefung';
import { ZuSchmal } from './shell/ZuSchmal';
import { useBreit } from './shell/useBreit';

const Einstellungen = lazy(() => import('./pages/einstellungen'));
const Angaben = lazy(() => import('./pages/angaben'));
const Freigabe = lazy(() => import('./pages/freigabe'));
const FreigabeDetail = lazy(() => import('./pages/freigabe/Detail'));
const Stellen = lazy(() => import('./pages/stellen'));
const StelleDetail = lazy(() => import('./pages/stellen/Detail'));
const Bewerbungen = lazy(() => import('./pages/bewerbungen'));
const Versand = lazy(() => import('./pages/versand'));
const Nachweis = lazy(() => import('./pages/nachweis'));
const Quellen = lazy(() => import('./pages/quellen'));
const Statistik = lazy(() => import('./pages/statistik'));
const Profil = lazy(() => import('./pages/profil'));

export function App() {
  // Nur für den Computer: schmale Fenster bekommen eine Hinweisseite statt der App.
  const breit = useBreit();
  // Wird ein offenes Fenster schmal (Zoom, angedockt), bleibt die App im Hintergrund bestehen: sonst wären ungespeicherte Texte weg.
  const [gestartet, setGestartet] = useState(breit);
  if (breit && !gestartet) setGestartet(true);
  return (
    <>
      {!breit && <ZuSchmal />}
      {gestartet && (
        <div className="app-huelle" hidden={!breit}>
          <StartPruefung>
            <Routen />
          </StartPruefung>
        </div>
      )}
    </>
  );
}

function Routen() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Navigate to="/karte" replace />} />
        {/* Die Karte hält das Layout selbst, damit sie nach dem ersten Besuch bestehen bleibt. */}
        <Route path="karte" element={null} />
        <Route path="stellen" element={<Stellen />} />
        <Route path="stellen/:id" element={<StelleDetail />} />
        <Route path="bewerbungen" element={<Bewerbungen />} />
        <Route path="bewerbungen/:id/versand" element={<Versand />} />
        <Route path="freigabe" element={<Freigabe />} />
        <Route path="freigabe/:id" element={<FreigabeDetail />} />
        <Route path="bewerbungen/nachweis" element={<Nachweis />} />
        <Route path="quellen" element={<Quellen />} />
        <Route path="statistik" element={<Statistik />} />
        <Route path="profil" element={<Profil />} />
        <Route path="einstellungen" element={<Einstellungen />} />
        <Route path="einstellungen/angaben" element={<Angaben />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  );
}
