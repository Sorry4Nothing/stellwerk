import { act, cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AnschreibenDetail, AnschreibenUebersicht, BeilagenWahl, JobDetail } from '../../api';
import { waehle } from '../../test/auswahl';
import { zeigeRouter } from '../../test/router';
import { apiErsatz, detail, json, type Aufruf } from '../stellen/testdaten';
import FreigabeSeite from '.';
import FreigabeDetailSeite from './Detail';
import { aenderungVon, woerterGesamt, werteVon } from './logik';
import { OHNE_TEXT, brief, kurz } from './testdaten';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function server(start: Partial<AnschreibenDetail>, opt: { job?: Partial<JobDetail>; vor?: (a: Aufruf, s: { a: AnschreibenDetail }) => Response | Promise<Response> | undefined } = {}) {
  const s = { a: brief(start), aufrufe: [] as Aufruf[] };
  s.aufrufe = apiErsatz((r) => {
    const eigene = opt.vor?.(r, s);
    if (eigene) return eigene;
    if (r.pfad === '/ablage') return json(200, { eingerichtet: false, erreichbar: false, geprueft: null, offen: 0, fehler: '', beilagen: [] });
    if (r.pfad === '/jobs/1') return json(200, detail(opt.job));
    if (r.methode === 'GET' && r.pfad === '/jobs/1/anschreiben') return json(200, s.a);
    const setze = (t: Partial<AnschreibenDetail>) => json(200, (s.a = { ...s.a, ...t }));
    if (r.methode === 'PUT' && r.pfad === '/jobs/1/anschreiben') {
      const { einstieg, firmensatz, ...rest } = r.body as Record<string, never>;
      return setze({
        ...rest,
        ...(einstieg !== undefined && { einstieg: { text: einstieg, beleg: '', von: 'hand', hinweis: '' } }),
        ...(firmensatz !== undefined && { firmensatz: { text: firmensatz, beleg: '', von: 'hand', hinweis: '' } }),
        zustand: 'entwurf',
        veraltet: false,
        dossier_version: s.a.dossier_version + 1,
        pruefsumme: `summe-${s.a.dossier_version + 1}`,
      });
    }
    if (r.pfad.endsWith('/schreiben')) return setze({ zustand: 'laeuft' });
    if (r.pfad.endsWith('/freigeben')) return setze({ zustand: 'freigegeben', freigegeben_am: '2026-12-28T09:00:00Z' });
    if (r.pfad.endsWith('/verwerfen')) return setze({ zustand: 'verworfen' });
    if (r.pfad.endsWith('/inserat-text')) return setze({ inserat_ok: true });
    return undefined;
  });
  return s;
}
const zeige = () => zeigeRouter({ '/freigabe/:id': <FreigabeDetailSeite />, '/freigabe': <h1>Liste</h1>, '*': <h1>Andere Seite</h1> }, '/freigabe/1');
const gesendet = (s: { aufrufe: Aufruf[] }) => s.aufrufe.filter((a) => a.methode !== 'GET');
const knopf = (name: string | RegExp) => screen.getByRole('button', { name });

describe('Logik', () => {
  it('schickt nur Geändertes und zählt Wörter mit dem Entwurf', () => {
    const a = brief();
    expect(aenderungVon({ betreff: a.betreff, einstieg: undefined }, a)).toEqual({});
    expect(aenderungVon({ empfaenger: 'A\n\n B ' }, a)).toEqual({ empfaenger: ['A', 'B'] });
    const w = werteVon(a);
    expect(woerterGesamt(a, w)).toBe(22);
    expect(woerterGesamt(a, { ...w, technik: 'Go und Git', beispiel: 'werkstatt' })).toBe(25);
    expect(woerterGesamt(brief(OHNE_TEXT), w)).toBeNull();
  });
});

describe('Liste', () => {
  const liste = (teil: Partial<AnschreibenUebersicht> = {}) => {
    const u: AnschreibenUebersicht = { bereit: true, fehlt: '', modell: true, heute: 3, hoechstens: 20, stellen: [], ...teil };
    return apiErsatz(() => json(200, u));
  };
  const auf = () => zeigeRouter({ '/freigabe': <FreigabeSeite /> }, '/freigabe');

  it('ordnet nach Zustand und führt zur Stelle', async () => {
    liste({
      stellen: [
        kurz({ job_id: 4, zustand: 'freigegeben' }),
        kurz({ job_id: 1, sperren: ['Einstieg fehlt'], automatisch: true }),
        kurz({ job_id: 2, zustand: 'fehler', grund: 'Das Modell antwortet nicht.' }),
        kurz({ job_id: 3, zustand: 'laeuft', match: null }),
        kurz({ job_id: 5, zustand: 'verworfen' }),
      ],
    });
    auf();
    await screen.findByText('Heute 3 von höchstens 20 Dossiers selbst erzeugt.');
    expect(screen.getAllByRole('region').map((r) => r.getAttribute('aria-label'))).toEqual(['Wartet auf dich', 'Nicht fertig geworden', 'Wird geschrieben', 'Freigegeben, noch nicht verschickt', 'Verworfen']);
    const erste = within(screen.getByRole('region', { name: 'Wartet auf dich' })).getByRole('link');
    expect(erste).toHaveAttribute('href', '/freigabe/1');
    expect(erste).toHaveTextContent('Einstieg fehlt');
    expect(erste).toHaveTextContent('Selbst erzeugt');
    expect(screen.getByText('Das Modell antwortet nicht.')).toBeInTheDocument();
  });

  it('erklärt die leere Liste und fehlende Angaben', async () => {
    liste({ bereit: false, fehlt: 'Es fehlt: foto.png.' });
    auf();
    expect(await screen.findByText('Noch kein Anschreiben')).toBeInTheDocument();
    expect(screen.getByText(/Es fehlt: foto\.png\./)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zu «Meine Angaben»' })).toHaveAttribute('href', '/einstellungen/angaben');
  });

  it('nennt ein fehlendes Modell und einen Ladefehler', async () => {
    liste({ modell: false });
    auf();
    expect(await screen.findByText(/kein lokales Modell eingerichtet/)).toBeInTheDocument();
    vi.unstubAllGlobals();
    apiErsatz(() => json(500, { fehler: 'kaputt' }));
    auf();
    expect(await screen.findByText('Anschreiben nicht geladen')).toBeInTheDocument();
  });
});

describe('Anschreiben: Zustände', () => {
  it('schreibt auf Wunsch und lädt nach, bis es fertig ist', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const s = server(OHNE_TEXT);
    zeige();
    await userEvent.dblClick(await screen.findByRole('button', { name: 'Anschreiben schreiben' }));
    expect(await screen.findByRole('heading', { name: 'Wird geschrieben' })).toHaveFocus();
    expect(screen.getByText(/Du kannst die Seite verlassen/)).toBeInTheDocument();
    expect(gesendet(s)).toMatchObject([{ pfad: '/jobs/1/anschreiben/schreiben', body: { teil: '' } }]);
    s.a = brief();
    await act(() => vi.advanceTimersByTimeAsync(3500));
    expect(await screen.findByText('Das Anschreiben ist fertig.')).toBeInTheDocument();
    expect(knopf('Freigeben')).toBeInTheDocument();
  });

  it('zeigt einen Fehler mit Grund und zweitem Versuch', async () => {
    const s = server({ ...OHNE_TEXT, zustand: 'fehler', grund: 'Das Modell antwortet nicht.' });
    zeige();
    expect(await screen.findByText('Das Modell antwortet nicht.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'PDF nochmals erstellen' })).toBeNull();
    await userEvent.click(knopf('Nochmals schreiben lassen'));
    await waitFor(() => expect(gesendet(s)).toHaveLength(1));
  });

  it('baut nach einem Fehler nur das PDF neu, wenn der Text da ist', async () => {
    const s = server({ zustand: 'fehler', grund: 'Das PDF ging nicht.' });
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'PDF nochmals erstellen' }));
    await screen.findByRole('button', { name: 'Freigeben' });
    expect(gesendet(s)).toMatchObject([{ methode: 'PUT', pfad: '/jobs/1/anschreiben', body: {} }]);
  });

  it('fragt nach dem Inserat-Text, wenn er fehlt', async () => {
    const s = server({ ...OHNE_TEXT, inserat_ok: false, inserat: '' });
    zeige();
    expect(await screen.findByRole('heading', { name: 'Inserat-Text fehlt' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Anschreiben schreiben' })).toBeNull();
    expect(screen.getByRole('link', { name: /Inserat öffnen/ })).toHaveAttribute('href', 'https://beispiel.example/job/1');
    await userEvent.click(knopf('Inserat-Text speichern'));
    expect(screen.getByLabelText('Originaltext des Inserats')).toHaveFocus();
    expect(gesendet(s)).toHaveLength(0);
    await userEvent.type(screen.getByLabelText('Originaltext des Inserats'), 'Wir suchen dich.');
    await userEvent.click(knopf('Inserat-Text speichern'));
    expect(await screen.findByRole('button', { name: 'Anschreiben schreiben' })).toBeInTheDocument();
    expect(gesendet(s)[0]).toMatchObject({ methode: 'PUT', pfad: '/jobs/1/inserat-text', body: { text: 'Wir suchen dich.' } });
  });

  it('lässt ohne Modell selbst schreiben', async () => {
    const s = server({ ...OHNE_TEXT, modell: false });
    zeige();
    await userEvent.type(await screen.findByLabelText('Einstieg'), 'Mein Einstieg.');
    await userEvent.type(screen.getByLabelText('Satz zur Firma'), 'Mein Satz.');
    expect(screen.queryByRole('button', { name: /schreiben lassen/ })).toBeNull();
    await userEvent.click(knopf('Speichern und PDF erstellen'));
    await screen.findByRole('button', { name: 'Freigeben' });
    expect(gesendet(s)).toMatchObject([{ methode: 'PUT', body: { einstieg: 'Mein Einstieg.', firmensatz: 'Mein Satz.' } }]);
  });

  it('nennt fehlende Angaben', async () => {
    server({ ...OHNE_TEXT, bereit: false, fehlt: 'Es fehlt: brief.json.' });
    zeige();
    expect(await screen.findByText('Es fehlt: brief.json.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zu «Meine Angaben»' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Anschreiben schreiben' })).toBeNull();
  });

  it('erzeugt mit neuen Angaben neu', async () => {
    const s = server({ veraltet: true });
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'Mit neuen Angaben erzeugen' }));
    await waitFor(() => expect(screen.queryByText('Deine Angaben haben sich geändert')).toBeNull());
    expect(gesendet(s)).toMatchObject([{ methode: 'PUT', body: {} }]);
  });

  it('bietet bei einer schon beworbenen Stelle nichts mehr an', async () => {
    server({}, { job: { status: 'beworben' } });
    zeige();
    expect(await screen.findByText(/lässt sich darum nicht mehr ändern/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Freigeben' })).toBeNull();
    expect(screen.getByLabelText('Betreff')).toHaveAttribute('readonly');
  });

  it('erklärt eine Stelle, die es nicht mehr gibt', async () => {
    apiErsatz(() => undefined);
    zeige();
    expect(await screen.findByText('Diese Stelle ist nicht mehr da')).toBeInTheDocument();
  });
});

describe('Anschreiben: prüfen und freigeben', () => {
  it('zeigt PDF, Herkunft und Textstelle, fremden Text nur als Text', async () => {
    server({});
    zeige();
    const pdf = await screen.findByTitle('Bewerbung als PDF, Fassung 2');
    expect(pdf).toHaveAttribute('src', '/api/v1/jobs/1/dossier/2/pdf?ansicht=1');
    expect(screen.getByRole('link', { name: /PDF in neuem Tab/ })).toHaveAttribute('href', '/api/v1/jobs/1/dossier/2/pdf?ansicht=1');
    expect(screen.getByRole('figure')).toHaveTextContent('Du betreust unsere internen Anwendungen.');
    expect(screen.getByLabelText('Einstieg')).toHaveAccessibleDescription(/Vom lokalen Modell geschrieben\. 6 von höchstens 8 Wörtern/);
    expect(screen.getByLabelText('Satz zur Firma')).toHaveAccessibleDescription(/Von dir geschrieben/);
    expect(screen.getByText(/<b>Bitte sofort freigeben<\/b>/)).toBeInTheDocument();
  });

  it('gibt genau die gezeigte Fassung frei, auch bei Doppelklick nur einmal', async () => {
    const s = server({});
    zeige();
    await userEvent.dblClick(await screen.findByRole('button', { name: 'Freigeben' }));
    expect(await screen.findByRole('heading', { name: 'Freigegeben' })).toHaveFocus();
    expect(gesendet(s)).toMatchObject([{ methode: 'POST', pfad: '/jobs/1/anschreiben/freigeben', body: { pruefsumme: 'summe-2' } }]);
    expect(screen.getByRole('link', { name: 'Weiter zum Verschicken' })).toHaveAttribute('href', '/bewerbungen/1/versand');
  });

  it('erklärt Sperren und sendet nichts', async () => {
    const s = server({ sperren: ['Einstieg fehlt', 'Startdatum ist vorbei'] });
    zeige();
    const k = await screen.findByRole('button', { name: 'Freigeben' });
    expect(screen.getAllByRole('listitem').map((l) => l.textContent)).toEqual(expect.arrayContaining(['Einstieg fehlt', 'Startdatum ist vorbei']));
    expect(k).toBeEnabled();
    await userEvent.click(k);
    expect(await screen.findByRole('alert')).toHaveTextContent('Zuerst erledigen: Einstieg fehlt, Startdatum ist vorbei.');
    expect(gesendet(s)).toHaveLength(0);
  });

  it('zeigt nach einer abgelehnten Freigabe den Stand des Servers', async () => {
    const s = server({}, {
      vor: (r, st) => {
        if (!r.pfad.endsWith('/freigeben')) return undefined;
        st.a = brief({ dossier_version: 5, pruefsumme: 'summe-5' });
        return json(409, { fehler: 'Das Anschreiben hat sich geändert. Lies es nochmals.' });
      },
    });
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'Freigeben' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Das Anschreiben hat sich geändert.');
    expect(screen.getByTitle('Bewerbung als PDF, Fassung 5')).toBeInTheDocument();
    expect(gesendet(s)).toHaveLength(1);
  });

  it('verlangt nach einer Antwort, die ausbleibt, zuerst den neuen Stand', async () => {
    let tot = false;
    server({}, {
      vor: (r) => {
        if (r.pfad.endsWith('/freigeben')) tot = true;
        return tot ? Promise.reject(new TypeError('Failed to fetch')) : undefined;
      },
    });
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'Freigeben' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Es ist nicht klar, ob der Auftrag angekommen ist');
    expect(screen.queryByRole('button', { name: 'Freigeben' })).toBeNull();
    tot = false;
    await userEvent.click(knopf('Stand neu laden'));
    expect(await screen.findByRole('button', { name: 'Freigeben' })).toBeInTheDocument();
  });
});

describe('Anschreiben: Beilagen', () => {
  const datei = (name: string) => ({ name, typ: 'pdf', groesse: 1000 });
  const VERLANGT = { verlangt: true, stelle: 'Bitte lege <i>Zeugnisse</i> bei.', vorschlag: ['Zeugnis.pdf', 'Diplom.pdf'] };

  function mitAblage(beilagen: AnschreibenDetail['beilagen'], opt: { wahl?: BeilagenWahl; ablage?: object; put?: Response } = {}) {
    let wahl: BeilagenWahl = opt.wahl ?? { namen: ['Ausweis.pdf'], herkunft: 'standard' };
    return server({ beilagen }, {
      vor: (r) => {
        if (r.pfad === '/ablage') return json(200, { eingerichtet: true, erreichbar: true, geprueft: null, offen: 0, fehler: '', beilagen: ['Ausweis.pdf', 'Zeugnis.pdf', 'Diplom.pdf'].map(datei), ...opt.ablage });
        if (r.pfad !== '/jobs/1/beilagen') return undefined;
        if (r.methode === 'PUT') {
          if (opt.put) return opt.put;
          wahl = { namen: (r.body as { namen: string[] }).namen, herkunft: 'eigene' };
        }
        return json(200, wahl);
      },
    });
  }

  it('zeigt die Textstelle und Vorschläge als leere Haken, ohne Haken kein PUT', async () => {
    const s = mitAblage(VERLANGT);
    zeige();
    expect(await screen.findByRole('checkbox', { name: 'Zeugnis.pdf' })).not.toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Diplom.pdf' })).not.toBeChecked();
    expect(screen.getByText('Bitte lege <i>Zeugnisse</i> bei.')).toBeInTheDocument();
    expect(screen.getByText('Ausweis.pdf')).toBeInTheDocument();
    expect(screen.getByText('Standard aus den Einstellungen')).toBeInTheDocument();
    expect(gesendet(s)).toHaveLength(0);
  });

  it('speichert erst mit dem Haken, bisherige Wahl plus neue, und nimmt sie wieder weg', async () => {
    const s = mitAblage(VERLANGT);
    zeige();
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Zeugnis.pdf' }));
    expect(await screen.findByText('Von dir für diese Stelle gewählt')).toBeInTheDocument();
    expect(gesendet(s)).toMatchObject([{ methode: 'PUT', pfad: '/jobs/1/beilagen', body: { namen: ['Ausweis.pdf', 'Zeugnis.pdf'] } }]);
    expect(screen.getByRole('checkbox', { name: 'Zeugnis.pdf' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Diplom.pdf' })).not.toBeChecked();
    await userEvent.click(screen.getByRole('checkbox', { name: 'Zeugnis.pdf' }));
    await waitFor(() => expect(gesendet(s)[1]).toMatchObject({ body: { namen: ['Ausweis.pdf'] } }));
  });

  it('nimmt den Haken zurück, wenn das Speichern scheitert', async () => {
    mitAblage(VERLANGT, { put: json(422, { fehler: 'Die Datei gibt es nicht.' }) });
    zeige();
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Zeugnis.pdf' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Die Datei gibt es nicht. Die letzte Änderung ist nicht gespeichert.');
    expect(screen.getByRole('checkbox', { name: 'Zeugnis.pdf' })).not.toBeChecked();
  });

  it('sagt, wenn keine passende Datei da ist oder die Ablage fehlt', async () => {
    mitAblage({ ...VERLANGT, vorschlag: [] }, { wahl: { namen: [], herkunft: 'keine' } });
    zeige();
    expect(await screen.findByText(/In der Ablage liegt keine passende Datei/)).toBeInTheDocument();
    expect(screen.getByText('Es geht keine Beilage mit.')).toBeInTheDocument();
    cleanup();
    mitAblage(VERLANGT, { ablage: { eingerichtet: false, erreichbar: false, beilagen: [] } });
    zeige();
    expect(await screen.findByText(/keine Ablage eingerichtet/)).toBeInTheDocument();
  });

  it('zeigt ohne Fundstelle nur, was gilt', async () => {
    mitAblage({ verlangt: false, stelle: '', vorschlag: [] });
    zeige();
    expect(await screen.findByText('Ausweis.pdf')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Beilagen' })).toBeInTheDocument();
    expect(screen.queryByRole('checkbox')).toBeNull();
  });
});

describe('Anschreiben: Texte ändern', () => {
  it('ändert alle Felder in einem Auftrag und lädt das PDF neu', async () => {
    const s = server({});
    zeige();
    await userEvent.type(await screen.findByLabelText('Empfänger'), '{Enter}Schweiz');
    await userEvent.type(screen.getByLabelText('Betreff'), ' 100%');
    await userEvent.click(screen.getByRole('radio', { name: 'Sie' }));
    await waehle(userEvent.setup(), 'Beispiel', 'Technik');
    await waehle(userEvent.setup(), 'Technik im Werdegang', 'Go und Git');
    expect(screen.getByText('In der Werkstatt repariere ich Geräte.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Freigeben' })).toBeNull();
    expect(screen.getByText(/Das PDF zeigt noch den gespeicherten Stand/)).toBeInTheDocument();
    await userEvent.dblClick(knopf('Speichern und PDF erstellen'));
    expect(await screen.findByTitle('Bewerbung als PDF, Fassung 3')).toBeInTheDocument();
    expect(gesendet(s)).toHaveLength(1);
    expect(gesendet(s)[0]?.body).toEqual({
      empfaenger: ['Tannrain Software GmbH', '9999 Beispielhausen', 'Schweiz'],
      betreff: 'Bewerbung als Junior Softwareentwickler 100%',
      form: 'sie',
      beispiel: 'werkstatt',
      technik: 'Go und Git',
    });
    expect(knopf('Freigeben')).toBeInTheDocument();
  });

  it('gibt nichts frei, wenn der zweite Klick auf «Freigeben» landet', async () => {
    const s = server({});
    zeige();
    fireEvent.click(await screen.findByRole('button', { name: 'Freigeben' }), { detail: 2 });
    expect(gesendet(s)).toHaveLength(0);
  });

  it('warnt bei zu vielen Wörtern', async () => {
    server({});
    zeige();
    await userEvent.type(await screen.findByLabelText('Einstieg'), ' Und noch etwas mehr');
    expect(screen.getByText('Zu lang: 10 von höchstens 8 Wörtern.')).toBeInTheDocument();
    expect(screen.getByLabelText('Einstieg')).toBeInvalid();
  });

  it('sagt vor dem Speichern, dass die Freigabe verfällt', async () => {
    const s = server({ zustand: 'freigegeben', freigegeben_am: '2026-12-28T09:00:00Z' });
    zeige();
    await userEvent.type(await screen.findByLabelText('Betreff'), '!');
    expect(screen.getByText(/Speichern hebt deine Freigabe auf/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Weiter zum Verschicken' })).toBeNull();
    await userEvent.click(knopf('Speichern und Freigabe aufheben'));
    expect(await screen.findByRole('button', { name: 'Freigeben' })).toBeInTheDocument();
    expect(gesendet(s)).toHaveLength(1);
  });

  it('behält Eingaben bei einem Fehler', async () => {
    server({}, { vor: (r) => (r.methode === 'PUT' ? json(422, { fehler: 'Der Betreff ist zu lang.' }) : undefined) });
    zeige();
    await userEvent.type(await screen.findByLabelText('Betreff'), '!');
    await userEvent.click(knopf('Speichern und PDF erstellen'));
    expect(await screen.findByRole('alert')).toHaveTextContent('Der Betreff ist zu lang.');
    expect(screen.getByLabelText('Betreff')).toHaveValue('Bewerbung als Junior Softwareentwickler!');
  });

  it('lässt einen Teil neu schreiben und verliert andere Eingaben beim Nachladen nicht', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const s = server({});
    zeige();
    await userEvent.type(await screen.findByLabelText('Betreff'), '!');
    await userEvent.click(knopf('Einstieg neu schreiben lassen'));
    expect(await screen.findByRole('heading', { name: 'Wird geschrieben' })).toBeInTheDocument();
    expect(gesendet(s)).toMatchObject([{ body: { teil: 'einstieg' } }]);
    s.a = brief({ einstieg: { text: 'Neuer Einstieg.', beleg: '', von: 'modell', hinweis: '' }, dossier_version: 3 });
    await act(() => vi.advanceTimersByTimeAsync(3500));
    await waitFor(() => expect(screen.getByLabelText('Einstieg')).toHaveValue('Neuer Einstieg.'));
    expect(screen.getByLabelText('Betreff')).toHaveValue('Bewerbung als Junior Softwareentwickler!');
  });

  it('fragt, bevor das Modell einen eigenen Text ersetzt', async () => {
    const s = server({});
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'Satz zur Firma neu schreiben lassen' }));
    const dialog = await screen.findByRole('dialog', { name: 'Text ersetzen?' });
    expect(gesendet(s)).toHaveLength(0);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Neu schreiben lassen' }));
    await waitFor(() => expect(gesendet(s)).toMatchObject([{ body: { teil: 'firmensatz' } }]));
  });

  it('verwirft nach Rückfrage und lässt neu anfangen', async () => {
    const s = server({});
    zeige();
    await userEvent.click(await screen.findByRole('button', { name: 'Anschreiben verwerfen' }));
    const dialog = await screen.findByRole('dialog', { name: 'Anschreiben verwerfen?' });
    expect(gesendet(s)).toHaveLength(0);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Anschreiben verwerfen' }));
    expect(await screen.findByRole('button', { name: 'Neu anfangen' })).toBeInTheDocument();
  });

  it('warnt beim Weggehen mit ungespeicherten Texten', async () => {
    server({});
    const r = zeige();
    await userEvent.type(await screen.findByLabelText('Betreff'), '!');
    await userEvent.click(screen.getByRole('link', { name: 'Zur Freigabe-Liste' }));
    expect(await screen.findByRole('dialog', { name: 'Ohne Speichern weggehen?' })).toBeInTheDocument();
    expect(r.state.location.pathname).toBe('/freigabe/1');
  });
});
