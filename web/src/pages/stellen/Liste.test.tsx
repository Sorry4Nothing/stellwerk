import { act, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import StellenSeite from './index';
import { waehle } from '../../test/auswahl';
import { SAMMLUNG, apiErsatz, json, stelle, zeige } from './testdaten';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const routen = { '/stellen': <StellenSeite />, '/stellen/:id': <p>Detailseite</p> };
const zeilen = () => [...document.querySelectorAll('.stellen-zeile-titel')].map((e) => e.textContent);

function listeMit(jobs: unknown) {
  return apiErsatz((a) => (a.pfad.startsWith('/jobs?') && a.methode === 'GET' ? json(200, jobs) : undefined));
}

describe('Stellenliste', () => {
  it('zeigt erst einen Platzhalter, dann die offenen Stellen nach Match sortiert', async () => {
    listeMit(SAMMLUNG);
    zeige(routen, '/stellen');
    expect(screen.getByText('Wird geladen')).toBeInTheDocument();
    expect(await screen.findByText('3 von 6 Stellen')).toBeInTheDocument();
    expect(zeilen()).toEqual(['Junior Softwareentwickler/-in', 'Software Engineer .NET', '1st-Level-Support']);
  });

  it('holt die Liste einmal mit der Obergrenze der API', async () => {
    const aufrufe = listeMit(SAMMLUNG);
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    expect(aufrufe[0]!.pfad).toBe('/jobs?limit=500&sortierung=neu');
  });

  it('zeigt ohne Match «noch nicht bewertet» und nie eine Zahl', async () => {
    listeMit([stelle({ id: 2, titel: '1st-Level-Support', match: null })]);
    zeige(routen, '/stellen');
    const zeile = await screen.findByRole('link', { name: /1st-Level-Support/ });
    expect(within(zeile).getByText('noch nicht bewertet')).toBeInTheDocument();
    expect(within(zeile).queryByLabelText(/^Match \d+ Prozent$/)).not.toBeInTheDocument();
  });

  it('kennzeichnet Vermittler, Abgelaufene und Aussortierte mit Worten', async () => {
    listeMit(SAMMLUNG);
    zeige(routen, '/stellen?status=alle&aussortierte=1&abgelaufene=1');
    expect(await screen.findByText('6 von 6 Stellen')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Software Engineer/ })).getByText('Vermittler')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /IT-Allrounder/ })).getByText('Abgelaufen')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /Web-Entwickler/ })).getByText('Aussortiert')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: /ICT-Techniker/ })).getByText('Beworben')).toBeInTheDocument();
  });

  it('zeigt Stellen mit Vorbehalt normal, mit Warnzeichen und dem Grund als Text', async () => {
    listeMit([
      stelle({ id: 1, titel: 'Systemtechniker/-in', match: 80 }),
      stelle({ id: 2, titel: 'Cloud Solution Engineer', match: 80, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
    ]);
    zeige(routen, '/stellen');
    expect(await screen.findByText('2 von 2 Stellen')).toBeInTheDocument();
    // gleicher Match: «ok» zuerst
    expect(zeilen()).toEqual(['Systemtechniker/-in', 'Cloud Solution Engineer']);
    const zeile = screen.getByRole('link', { name: /Cloud Solution Engineer/ });
    expect(within(zeile).getByText('Vorbehalt: IT, aber kein Stichwort')).toBeInTheDocument();
    expect(zeile.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(within(screen.getByRole('link', { name: /Systemtechniker/ })).queryByText(/Vorbehalt/)).not.toBeInTheDocument();
  });

  it('der Filter «Vorbehalt» zeigt nur diese Stellen oder blendet sie aus', async () => {
    listeMit([
      stelle({ id: 1, titel: 'Systemtechniker/-in', match: 80 }),
      stelle({ id: 2, titel: 'Cloud Solution Engineer', match: 75, vorfilter: 'vorbehalt', vorfilter_grund: 'IT, aber kein Stichwort' }),
    ]);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('2 von 2 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));
    await waehle(nutzer, 'Vorbehalt', 'Nur mit Vorbehalt');
    expect(zeilen()).toEqual(['Cloud Solution Engineer']);
    expect(screen.getByTestId('ort')).toHaveTextContent('vorbehalt=nur');
    await waehle(nutzer, 'Vorbehalt', 'Ausblenden');
    expect(zeilen()).toEqual(['Systemtechniker/-in']);
    expect(screen.getByRole('button', { name: 'Weniger Filter' })).toBeInTheDocument();
  });

  it('filtert nach Text und schreibt den Filter in die Adresse', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    await nutzer.type(screen.getByRole('searchbox', { name: 'Suche' }), 'rietwerk');
    expect(screen.getByText('1 von 6 Stellen')).toBeInTheDocument();
    expect(zeilen()).toEqual(['Software Engineer .NET']);
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen?q=rietwerk');
  });

  it('filtert nach Match, Vermittler, Firma und Status mit den Auswahllisten', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));

    await waehle(nutzer, 'Match', 'ab 80 %');
    expect(zeilen()).toEqual(['Junior Softwareentwickler/-in']);
    await waehle(nutzer, 'Match', 'noch nicht bewertet');
    expect(zeilen()).toEqual(['1st-Level-Support']);
    await waehle(nutzer, 'Match', 'Alle');

    await waehle(nutzer, 'Vermittler', 'Von Vermittlern');
    expect(zeilen()).toEqual(['Software Engineer .NET']);
    await waehle(nutzer, 'Vermittler', 'Alle');

    await waehle(nutzer, 'Firma', 'Seewarte Energie AG');
    expect(zeilen()).toEqual(['1st-Level-Support']);
    await waehle(nutzer, 'Firma', 'Alle');

    await waehle(nutzer, 'Status', 'Beworben');
    expect(zeilen()).toEqual(['ICT-Techniker/-in']);
  });

  it('hält die selteneren Filter eingeklappt, damit die Liste früh beginnt, und zeigt sie offen, wenn sie gesetzt sind', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    expect(screen.getByRole('searchbox', { name: 'Suche' })).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Firma' })).not.toBeInTheDocument();
    const knopf = screen.getByRole('button', { name: 'Weitere Filter' });
    expect(knopf).toHaveAttribute('aria-expanded', 'false');
    await nutzer.click(knopf);
    expect(screen.getByRole('combobox', { name: 'Firma' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Weniger Filter' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('klappt die Filter auf und zählt sie, wenn ein seltener Filter schon in der Adresse steht', async () => {
    listeMit(SAMMLUNG);
    zeige(routen, '/stellen?vermittler=vermittler');
    await screen.findByText(/ von 6 Stellen/);
    expect(screen.getByRole('combobox', { name: 'Vermittler' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Weniger Filter' })).toBeInTheDocument();
  });

  it('lädt still nach und meldet neue Stellen, statt sie in die Liste zu schieben', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let stand: unknown = SAMMLUNG;
    apiErsatz((a) => (a.pfad.startsWith('/jobs?') && a.methode === 'GET' ? json(200, stand) : undefined));
    const nutzer = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    expect(screen.queryByText(/neue Stelle/)).not.toBeInTheDocument();

    stand = [...SAMMLUNG, stelle({ id: 7, titel: 'Applikationsbetreuer/-in', match: 84 })];
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(await screen.findByText('1 neue Stelle')).toBeInTheDocument();
    expect(zeilen()).not.toContain('Applikationsbetreuer/-in');
    expect(screen.getByText('3 von 6 Stellen')).toBeInTheDocument();

    await nutzer.click(screen.getByRole('button', { name: 'Neue zeigen' }));
    expect(zeilen()).toContain('Applikationsbetreuer/-in');
    expect(screen.getByText('4 von 7 Stellen')).toBeInTheDocument();
    expect(screen.queryByText(/neue Stelle/)).not.toBeInTheDocument();
  });

  it('sortiert nach Titel', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));
    await waehle(nutzer, 'Sortieren nach', 'Titel A bis Z');
    expect(zeilen()).toEqual(['1st-Level-Support', 'Junior Softwareentwickler/-in', 'Software Engineer .NET']);
  });

  it('blendet Abgelaufene und Aussortierte nur auf Wunsch ein', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    await nutzer.click(screen.getByRole('button', { name: 'Weitere Filter' }));
    await nutzer.click(screen.getByRole('checkbox', { name: 'Abgelaufene zeigen' }));
    await nutzer.click(screen.getByRole('checkbox', { name: 'Aussortierte zeigen' }));
    expect(screen.getByText('5 von 6 Stellen')).toBeInTheDocument();
  });

  it('sagt bei Filtern ohne Treffer, was los ist, und setzt sie zurück', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen?q=gibtsnicht');
    expect(await screen.findByRole('heading', { name: 'Keine Stelle passt zu deinen Filtern' })).toBeInTheDocument();
    expect(screen.getByText('6 Stellen sind gespeichert, aber durch die Filter ausgeblendet.')).toBeInTheDocument();
    const knoepfe = screen.getAllByRole('button', { name: 'Filter zurücksetzen' });
    await nutzer.click(knoepfe[knoepfe.length - 1]!);
    expect(await screen.findByText('3 von 6 Stellen')).toBeInTheDocument();
    expect(screen.getByTestId('ort')).toHaveTextContent(/^\/stellen$/);
  });

  it('sagt ohne Stellen, dass die Suche automatisch läuft, und startet sie auf Wunsch', async () => {
    const aufrufe = apiErsatz((a) => (a.methode === 'POST' && a.pfad === '/runs' ? json(202, { status: 'gestartet' }) : json(200, null)));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByRole('heading', { name: 'Noch keine Stelle gefunden' })).toBeInTheDocument();
    expect(screen.getByText(/Die Suche läuft automatisch zu festen Zeiten/)).toBeInTheDocument();
    expect(screen.queryByRole('search')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /hinzufügen/i })).not.toBeInTheDocument();
    const knoepfe = screen.getAllByRole('button').map((b) => b.textContent);
    expect(knoepfe).toEqual(['Jetzt suchen']);

    await nutzer.click(screen.getByRole('button', { name: 'Jetzt suchen' }));
    expect(aufrufe.find((x) => x.methode === 'POST')).toMatchObject({ pfad: '/runs', body: {} });
    expect(await screen.findByText(/Die Suche läuft\. Neue Stellen erscheinen hier/)).toBeInTheDocument();
  });

  it('zeigt, wenn «Jetzt suchen» scheitert', async () => {
    apiErsatz((a) => (a.methode === 'POST' ? json(501, { fehler: 'Suche ist nicht eingerichtet' }) : json(200, null)));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    await nutzer.click(await screen.findByRole('button', { name: 'Jetzt suchen' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Suche ist nicht eingerichtet');
  });

  it('hat keinen Knopf zum Hinzufügen von Hand', async () => {
    listeMit(SAMMLUNG);
    zeige(routen, '/stellen');
    await screen.findByText('3 von 6 Stellen');
    expect(screen.queryByRole('button', { name: /hinzufügen/i })).not.toBeInTheDocument();
  });

  it('zeigt bei einem Serverfehler den Text der API und lädt nochmals', async () => {
    let versuch = 0;
    apiErsatz(() => (++versuch === 1 ? json(500, { fehler: 'Interner Fehler' }) : json(200, SAMMLUNG)));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen');
    expect(await screen.findByRole('alert')).toHaveTextContent('Stellen nicht geladen');
    expect(screen.getByRole('alert')).toHaveTextContent('Interner Fehler');
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByText('3 von 6 Stellen')).toBeInTheDocument();
  });

  it('sagt ohne Netz, dass nichts verloren ist', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    zeige(routen, '/stellen');
    expect(await screen.findByRole('alert')).toHaveTextContent('Der Server hat nicht geantwortet. Es ist nichts verloren.');
  });

  it('weist bei 500 Stellen auf die Obergrenze hin', async () => {
    listeMit(Array.from({ length: 500 }, (_, i) => stelle({ id: i + 1, titel: `Stelle ${i + 1}` })));
    zeige(routen, '/stellen');
    expect(await screen.findByText(/die neuesten 500, mehr lädt die Liste nicht/)).toBeInTheDocument();
  });

  it('öffnet eine Stelle und merkt sich den Filter für den Rückweg', async () => {
    listeMit(SAMMLUNG);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen?q=rietwerk');
    await nutzer.click(await screen.findByRole('link', { name: /Software Engineer/ }));
    expect(screen.getByText('Detailseite')).toBeInTheDocument();
    expect(screen.getByTestId('ort')).toHaveTextContent('/stellen/3');
  });
});
