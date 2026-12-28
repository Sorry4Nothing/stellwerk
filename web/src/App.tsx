// Routen. Seiten laden faul: jede Seite hat ihren eigenen Ordner unter pages/.
import { lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { Layout } from './shell/Layout';
import NotFound from './pages/NotFound';
import { StartPruefung } from './shell/StartPruefung';
import { ZuSchmal } from './shell/ZuSchmal';
import { useBreit } from './shell/useBreit';

const Einstellungen = lazy(() => import('./pages/einstellungen'));
const Stellen = lazy(() => import('./pages/stellen'));
const StelleDetail = lazy(() => import('./pages/stellen/Detail'));
const Bewerbungen = lazy(() => import('./pages/bewerbungen'));
const Versand = lazy(() => import('./pages/versand'));
const Quellen = lazy(() => import('./pages/quellen'));
const Statistik = lazy(() => import('./pages/statistik'));
const Profil = lazy(() => import('./pages/profil'));

export function App() {
  // Nur für den Computer: schmale Fenster bekommen eine Hinweisseite statt der App.
  return useBreit() ? (
    <StartPruefung>
      <Routen />
    </StartPruefung>
  ) : (
    <ZuSchmal />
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
        <Route path="quellen" element={<Quellen />} />
        <Route path="statistik" element={<Statistik />} />
        <Route path="profil" element={<Profil />} />
        <Route path="einstellungen" element={<Einstellungen />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  );
}
