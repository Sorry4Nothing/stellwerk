// Gemeinsame Test-Hilfen für die Karten- und Einstellungsseite: falscher Server und Rahmen.
import { render } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router';
import type { ReactElement } from 'react';
import { vi } from 'vitest';
import type { Ablage, Einstellungen, Karte } from '../../api';
import { ToastProvider } from '../../ui';
import { einstellungen as beispielEinst, karte as beispielKarte } from './testdaten';

export const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

export interface Aufruf {
  methode: string;
  pfad: string;
  body: unknown;
}

export interface Server {
  einst: Einstellungen;
  karte: Karte;
  aufrufe: Aufruf[];
  /** Läuft gerade eine Suche? (GET /runs) */
  laeuft?: boolean;
  /** Antwort auf PATCH /settings überschreiben (z. B. 422). */
  ablage?: Ablage;
  patch?: (body: Record<string, unknown>) => Response | undefined;
}

/** Ein falscher Server für /settings, /map, /runs und /jobs/{id}. */
export function neuerServer(ueber: Partial<Server> = {}) {
  const s: Server = { einst: beispielEinst(), karte: beispielKarte(), aufrufe: [], ...ueber };
  const fetchMock = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(async (url, init) => {
    const methode = init?.method ?? 'GET';
    const pfad = String(url).replace('/api/v1', '');
    const body = init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : undefined;
    s.aufrufe.push({ methode, pfad, body });
    if (pfad === '/settings' && methode === 'GET') return json(200, s.einst);
    if (pfad === '/settings' && methode === 'PATCH') {
      const eigene = s.patch?.(body ?? {});
      if (eigene) return eigene;
      const { suche, adresse, ...rest } = body ?? {};
      s.einst = { ...s.einst, ...rest, suche: { ...s.einst.suche, ...(suche as object) } } as Einstellungen;
      if (typeof adresse === 'string') {
        s.einst.adresse = adresse;
        s.einst.zuhause = adresse ? { lat: 47.24, lon: 8.73, name: `${adresse}, Schweiz` } : null;
      }
      return json(200, s.einst);
    }
    if (pfad === '/ablage') return json(200, s.ablage ?? { eingerichtet: false, erreichbar: false, geprueft: null, offen: 0, fehler: '', beilagen: [] });
    if (pfad === '/map') return json(200, { ...s.karte, zuhause: s.einst.zuhause, umkreis_km: s.einst.umkreis_km });
    if (pfad === '/runs' && methode === 'GET') return json(200, { laeuft: s.laeuft ?? false });
    if (pfad === '/runs') return json(202, { status: 'gestartet' });
    if (pfad.startsWith('/jobs/') && methode === 'PATCH') return json(200, {});
    return json(404, { fehler: 'Route unbekannt' });
  });
  return Object.assign(s, { fetch: fetchMock });
}

export function zeige(seite: ReactElement, pfad = '/') {
  return render(
    <MemoryRouter initialEntries={[pfad]}>
      <ToastProvider>
        <Routes>
          <Route path="/" element={seite} />
          <Route path="/stellen/:id" element={<p>Stelle offen</p>} />
        </Routes>
      </ToastProvider>
    </MemoryRouter>,
  );
}

export const patches = (s: Server) => s.aufrufe.filter((a) => a.methode === 'PATCH' && a.pfad === '/settings').map((a) => a.body);
