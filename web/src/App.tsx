// Routen. Seiten laden faul: jede Seite hat ihren eigenen Ordner unter pages/.
import { lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { Anmeldeschranke } from './auth/Auth';
import { Anmeldung } from './auth/Anmeldung';
import { Layout } from './shell/Layout';
import NotFound from './pages/NotFound';

const Stellen = lazy(() => import('./pages/stellen'));
const StelleDetail = lazy(() => import('./pages/stellen/Detail'));
const Bewerbungen = lazy(() => import('./pages/bewerbungen'));
const Quellen = lazy(() => import('./pages/quellen'));

export function App() {
  return (
    <Anmeldeschranke anmeldung={<Anmeldung />}>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<Navigate to="/stellen" replace />} />
          <Route path="stellen" element={<Stellen />} />
          <Route path="stellen/:id" element={<StelleDetail />} />
          <Route path="bewerbungen" element={<Bewerbungen />} />
          <Route path="quellen" element={<Quellen />} />
          <Route path="*" element={<NotFound />} />
        </Route>
      </Routes>
    </Anmeldeschranke>
  );
}
