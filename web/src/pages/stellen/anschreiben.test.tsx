// Der Weg von der Stelle zum Anschreiben, und Dossiers ohne Word-Datei.
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AnschreibenDetail, Dossier, JobDetail } from '../../api';
import { ToastProvider } from '../../ui';
import { brief } from '../freigabe/testdaten';
import { DossierKarte } from './DossierKarte';
import { DossierLesen } from './DossierLesen';
import { apiErsatz, detail, dossier, json } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

function karte(job: Partial<JobDetail>, a?: Partial<AnschreibenDetail>) {
  apiErsatz((r) => (r.pfad === '/jobs/1/anschreiben' && a ? json(200, brief(a)) : undefined));
  render(
    <MemoryRouter>
      <ToastProvider>
        <DossierKarte job={detail(job)} onLesen={() => undefined} onBeworben={() => undefined} onGeaendert={() => Promise.resolve()} />
      </ToastProvider>
    </MemoryRouter>,
  );
}
const MIT_DOSSIER: Partial<JobDetail> = { status: 'dossier_bereit', dossiers: [dossier()] };
const primaer = () => [...document.querySelectorAll('.btn-primaer')].map((b) => b.textContent);

describe('Stelle: Weg zum Anschreiben', () => {
  it.each([
    ['ohne Anschreiben', {}, { zustand: '' }, 'Anschreiben schreiben', 'Anschreiben schreiben'],
    ['Entwurf', MIT_DOSSIER, { zustand: 'entwurf' }, 'Anschreiben prüfen', 'Anschreiben prüfen'],
    ['freigegeben', MIT_DOSSIER, { zustand: 'freigegeben' }, 'Anschreiben ansehen', 'Versand prüfen'],
    ['Dossier auf anderem Weg', MIT_DOSSIER, { zustand: '' }, 'Anschreiben schreiben', 'Versand prüfen'],
  ] as const)('%s', async (_, job, a, text, haupt) => {
    karte(job, a);
    expect(await screen.findByRole('link', { name: text })).toHaveAttribute('href', '/freigabe/1');
    expect(primaer()).toEqual([haupt]);
  });

  it('führt auch hin, wenn der Stand nicht lesbar ist, und nie bei beworbenen Stellen', async () => {
    karte({});
    expect(await screen.findByRole('link', { name: 'Anschreiben schreiben' })).toBeInTheDocument();
    document.body.innerHTML = '';
    karte({ ...MIT_DOSSIER, status: 'beworben', beworben_am: '2026-12-20T10:00:00Z' }, { zustand: 'freigegeben' });
    await screen.findByRole('link', { name: 'Im Tracker ansehen' });
    expect(screen.queryByRole('link', { name: /^Anschreiben/ })).toBeNull();
  });

  it('nennt ohne Word-Datei kein Word', async () => {
    karte({ status: 'dossier_bereit', dossiers: [dossier({ word: false })] }, { zustand: 'entwurf' });
    await screen.findByRole('link', { name: 'Anschreiben prüfen' });
    expect(screen.queryByText(/Word/)).toBeNull();
  });
});

describe('Dossier lesen ohne Word-Datei', () => {
  const zeige = (d: Partial<Dossier>) =>
    render(
      <ToastProvider>
        <DossierLesen titel="Stelle" dossier={dossier(d)} dokument="anschreiben" onWechseln={() => undefined} onZurueck={() => undefined} />
      </ToastProvider>,
    );

  it('hat keinen Word-Knopf und zeigt statt des Rohtexts das PDF', () => {
    zeige({ word: false, json: '{}' });
    expect(screen.queryByRole('button', { name: 'Word laden' })).toBeNull();
    expect(screen.getByRole('button', { name: 'PDF laden' })).toBeInTheDocument();
    expect(screen.getByTitle('Dossier als PDF, Version 1')).toHaveAttribute('src', '/api/v1/jobs/1/dossier/1/pdf?ansicht=1');
  });

  it('behält ihn bei Dossiers mit Word', () => {
    zeige({});
    expect(screen.getByRole('button', { name: 'Word laden' })).toBeInTheDocument();
    expect(screen.queryByTitle(/als PDF/)).toBeNull();
  });
});
