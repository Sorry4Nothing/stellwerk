// Nur für Tests: erfundene Stellen und ein kleiner Server-Ersatz für fetch.
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { vi } from 'vitest';
import type { Dossier, Job, JobDetail } from '../../api';
import { ToastProvider } from '../../ui';

export function stelle(teil: Partial<Job> = {}): Job {
  return {
    id: 1,
    titel: 'Junior Softwareentwickler/-in',
    firma: 'Tannrain Software GmbH',
    ist_vermittler: false,
    ort: 'Beispielhausen',
    pensum_min: 80,
    pensum_max: 100,
    text: 'Du betreust unsere internen Anwendungen.',
    kontakt: '',
    bewerbungsweg: '',
    erstmals_gesehen: '2026-12-20T08:00:00Z',
    zuletzt_gesehen: '2026-12-21T08:00:00Z',
    abgelaufen: false,
    vorfilter: 'ok',
    vorfilter_grund: '',
    match: 91,
    passt: 'EFZ, React, TypeScript',
    fehlt: '',
    status: 'gefunden',
    notizen: '',
    beworben_am: null,
    antwort_am: null,
    gespraech_am: null,
    gespraech_ort: '',
    ...teil,
  };
}

export const SAMMLUNG: Job[] = [
  stelle({ id: 1 }),
  stelle({ id: 2, titel: '1st-Level-Support', firma: 'Seewarte Energie AG', ort: 'Musterdorf', match: null, pensum_min: 100, pensum_max: 100, passt: '', fehlt: '' }),
  stelle({ id: 3, titel: 'Software Engineer .NET', firma: 'Rietwerk Maschinen AG', ort: 'Testlingen', match: 58, ist_vermittler: true }),
  stelle({ id: 4, titel: 'IT-Allrounder/-in', firma: 'Kornfeld Logistik AG', ort: 'Musterdorf', match: 73, abgelaufen: true, pensum_min: 0, pensum_max: 0 }),
  stelle({ id: 5, titel: 'Web-Entwickler/-in', firma: 'Lindenhof Digital AG', ort: 'Testlingen', match: 66, vorfilter: 'aus', vorfilter_grund: 'Titel enthält «Senior»' }),
  stelle({ id: 6, titel: 'ICT-Techniker/-in', firma: 'Gemeinde Seematt', ort: 'Musterdorf', match: 71, status: 'beworben', beworben_am: '2026-12-15T12:00:00Z' }),
];

export function detail(teil: Partial<JobDetail> = {}): JobDetail {
  return {
    ...stelle(),
    fundorte: [
      { id: 1, job_id: 1, quelle_id: 7, url: 'https://beispiel.example/job/1', erstmals_gesehen: '2026-12-20T08:00:00Z', zuletzt_gesehen: '2026-12-21T08:00:00Z' },
    ],
    verlauf: [{ id: 1, job_id: 1, von: '', nach: 'gefunden', zeit: '2026-12-20T08:00:00Z', notiz: '' }],
    dossiers: [],
    ...teil,
  };
}

export const DOSSIER_JSON = JSON.stringify({
  untertitel: 'Informatiker EFZ',
  brief: {
    empfaenger: ['Tannrain Software GmbH', '9999 Beispielhausen'],
    ort_datum: 'Musterdorf, 22. Dezember 2026',
    betreff: 'Bewerbung als Junior Softwareentwickler',
    anrede: 'Guten Tag',
    absaetze: ['Ihr Inserat nennt SQL.', 'Ich kann ab Februar beginnen.'],
    gruss: 'Freundliche Grüsse',
  },
  cv: [{ titel: 'Ausbildung', eintraege: [['2020–2024', 'Informatiker EFZ', 'Musterdorf', 'Applikationsentwicklung']], zeilen: [['Sprachen', 'Deutsch']] }],
});

export function dossier(teil: Partial<Dossier> = {}): Dossier {
  return { id: 1, job_id: 1, version: 1, json: DOSSIER_JSON, erstellt: '2026-12-21T10:00:00Z', ...teil };
}

export interface Aufruf {
  methode: string;
  pfad: string;
  body: unknown;
}

export const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

/**
 * Ersetzt fetch. `antwort` bekommt jeden Aufruf; gibt sie nichts zurück, antwortet der
 * Ersatz mit 404. Alle Aufrufe stehen in `aufrufe`.
 */
export function apiErsatz(antwort: (a: Aufruf) => Response | Promise<Response> | undefined) {
  const aufrufe: Aufruf[] = [];
  const mock = vi.fn(async (url: string, init?: RequestInit) => {
    const a: Aufruf = {
      methode: init?.method ?? 'GET',
      pfad: String(url).replace('/api/v1', ''),
      body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
    };
    aufrufe.push(a);
    return (await antwort(a)) ?? json(404, { fehler: 'Nicht gefunden' });
  });
  vi.stubGlobal('fetch', mock);
  return aufrufe;
}

function Ort() {
  const l = useLocation();
  return <output data-testid="ort">{l.pathname + l.search}</output>;
}

/** Zeigt die Routen in Router und Toast-Bereich; `Ort` verrät die aktuelle Adresse. */
export function zeige(routen: Record<string, ReactElement>, start: string) {
  return render(
    <MemoryRouter initialEntries={[start]}>
      <ToastProvider>
        <Routes>
          {Object.entries(routen).map(([pfad, el]) => (
            <Route key={pfad} path={pfad} element={el} />
          ))}
        </Routes>
        <Ort />
      </ToastProvider>
    </MemoryRouter>,
  );
}
