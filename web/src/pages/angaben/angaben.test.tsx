import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AngabenBrief, AngabenLebenslauf, AngabenStand } from '../../api';
import { zeigeRouter } from '../../test/router';
import { apiErsatz, json } from '../stellen/testdaten';
import AngabenSeite from '.';
import { aufzaehlen, fehlerLesen, schluessel, setzen, uploadFehler } from './logik';

const eintrag = (titel: string) => ({ zeit: '2020', firma: 'Muster GmbH', titel, text: 'Ein Satz.', technik: '' });

const LEBENSLAUF: AngabenLebenslauf = {
  person: { name: 'Erika Muster', beruf: 'Fachfrau', schwerpunkt: '', strasse: '', ort: '0000 Musterdorf', telefon: '', mail: 'erika@post.example', web: '', geboren: '' },
  lebenslauf: {
    rand_1: [{ titel: 'Kenntnisse', zeilen: [['Sprachen', 'Go'], ['Werkzeuge', 'Git']] }],
    projekte: [{ zeit: '', firma: '', titel: 'Projekt A', text: '', technik: '' }],
    beruf: [eintrag('Station A'), eintrag('Station B'), eintrag('Station C')],
    abschluss: 'Fachfrau EFZ',
    ausbildung: [],
    rand_2: [],
    homelab_text: 'Zuhause',
    homelab: [],
    weitere_projekte: [],
    freizeit: [],
  },
};
const BRIEF: AngabenBrief = {
  regeln: { woerter_max: 190, einstieg_woerter_max: 60, firmensatz_woerter_max: 25 },
  aufbau: ['einstieg', 'beispiel', 'werdegang', 'schluss'],
  einstieg: { von: 'modell', auftrag: 'Drei Sätze.', muster: ['Gerne arbeite ich mit.'] },
  beispiele: [{ id: 'verein', wann: 'Planung', text: 'Im Verein plane ich.' }],
  werdegang: { text: 'Heute mit {technik}. {firmensatz}', technik_erlaubt: ['Go', 'Go und Git'], firmensatz: { von: 'modell', auftrag: 'Ein Satz.', muster: [] } },
  schluss: { du: 'Bis bald.', sie: 'Auf Wiedersehen.' },
  gruss: 'Freundliche Grüsse',
};
const stand = (teil: Partial<AngabenStand> = {}): AngabenStand => ({ version: 3, aktualisiert: '2026-12-20T10:00:00Z', lebenslauf: LEBENSLAUF, brief: BRIEF, foto: true, vollstaendig: true, seiten: null, ...teil });
const LEER = stand({ version: 0, aktualisiert: null, lebenslauf: null, brief: null, foto: false, vollstaendig: false });

function server(start: AngabenStand, put?: (a: { pfad: string; body: unknown; methode: string }, s: { stand: AngabenStand }) => Response | undefined) {
  const s = { stand: start, aufrufe: [] as ReturnType<typeof apiErsatz> };
  s.aufrufe = apiErsatz((a) => {
    if (a.methode === 'GET' && a.pfad === '/angaben') return json(200, s.stand);
    const eigene = put?.(a, s);
    if (eigene) return eigene;
    if (a.methode === 'PUT') {
      const { version, ...rest } = a.body as { version: number } & Partial<AngabenStand>;
      s.stand = { ...s.stand, ...rest, version: version + 1, seiten: { geprueft: true, grund: '', zu_lang: [] } };
      return json(200, s.stand);
    }
    return undefined;
  });
  return s;
}
const zeige = (teil = '') =>
  zeigeRouter({ '/einstellungen/angaben': <AngabenSeite />, '/einstellungen': <h1>Einstellungen</h1> }, `/einstellungen/angaben${teil && `?teil=${teil}`}`);
const puts = (s: { aufrufe: { methode: string }[] }) => s.aufrufe.filter((a) => a.methode === 'PUT');
const datei = (name: string, typ = 'application/json') => new File(['{}'], name, { type: typ });

afterEach(() => vi.unstubAllGlobals());

describe('Logik', () => {
  it('ändert nur den Weg zum Feld', () => {
    const neu = setzen(LEBENSLAUF, ['lebenslauf', 'beruf', 1, 'titel'], () => 'X');
    expect(neu.lebenslauf.beruf[1]?.titel).toBe('X');
    expect(neu.person).toBe(LEBENSLAUF.person);
    expect(LEBENSLAUF.lebenslauf.beruf[1]?.titel).toBe('Station B');
    expect(schluessel(['lebenslauf', 'beruf', 1, 'titel'])).toBe('beruf[1].titel');
    expect(aufzaehlen(['a', 'b', 'c'])).toBe('a, b und c');
  });

  it('ordnet Fehlersätze Feldern zu und lässt fremde Sätze stehen', () => {
    expect(fehlerLesen('lebenslauf.json: beruf[2].titel fehlt · Das Bild ist zu gross.')).toEqual([
      { feld: 'beruf[2].titel', text: 'Fehlt.', satz: 'Berufserfahrung 3, Titel: fehlt' },
      { feld: '', text: 'Das Bild ist zu gross.', satz: 'Das Bild ist zu gross.' },
    ]);
    expect(fehlerLesen('lebenslauf.json: lebenslauf.rand_1[0].zeilen[1][0] ist zu lang')[0]?.feld).toBe('rand_1[0].zeilen[1][0]');
    expect(fehlerLesen('brief.json: beispiele[0].id fehlt')[0]?.satz).toBe('Beispiel 1, Kurzname: fehlt');
  });

  it('prüft Namen und Grösse vor dem Hochladen', () => {
    expect(uploadFehler([datei('cv.json')])).toContain('«cv.json» gehört nicht dazu');
    expect(uploadFehler([datei('a.zip'), datei('brief.json')])).toContain('ZIP allein');
    expect(uploadFehler([datei('brief.json'), datei('foto.png')])).toBe('');
    const gross = datei('foto.png');
    Object.defineProperty(gross, 'size', { value: 9_000_000 });
    expect(uploadFehler([gross])).toContain('zu gross');
  });
});

describe('Meine Angaben: Laden und Dateien', () => {
  it('erklärt ohne Dateien, was fehlt, und lädt hoch', async () => {
    const s = server(LEER, (a) => (a.pfad === '/angaben/hochladen' ? json(200, stand({ version: 1 })) : undefined));
    zeige();
    expect(await screen.findByRole('heading', { name: 'Drei Dateien hochladen' })).toBeInTheDocument();
    for (const n of ['lebenslauf.json', 'brief.json', 'foto.png']) expect(screen.getByText(n)).toBeInTheDocument();
    expect(screen.getByText(/Word-Vorlage/)).toBeInTheDocument();
    await userEvent.upload(screen.getByLabelText('Dateien mit deinen Angaben wählen'), [datei('lebenslauf.json'), datei('brief.json'), datei('foto.png', 'image/png')]);
    expect(await screen.findByLabelText('Name')).toHaveValue('Erika Muster');
    expect(s.aufrufe.filter((a) => a.pfad === '/angaben/hochladen')).toHaveLength(1);
  });

  it('nennt nach einem Teil-Hochladen, was noch fehlt, und bleibt bei den Dateien', async () => {
    server(LEER, (a) => (a.pfad === '/angaben/hochladen' ? json(200, stand({ version: 1, brief: null, foto: false, vollstaendig: false })) : undefined));
    const r = zeige();
    await userEvent.upload(await screen.findByLabelText('Dateien mit deinen Angaben wählen'), datei('lebenslauf.json'));
    expect(await screen.findByText('Es fehlt noch: brief.json und foto.png.')).toBeInTheDocument();
    expect(r.state.location.search).toBe('?teil=dateien');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Dateien wählen' })).toHaveFocus());
  });

  it('nimmt abgelegte Dateien und lehnt fremde ab, ohne etwas zu senden', async () => {
    const s = server(LEER);
    zeige();
    const feld = (await screen.findByRole('heading', { name: 'Drei Dateien hochladen' })).closest('section')!;
    fireEvent.drop(feld, { dataTransfer: { files: [datei('irgendwas.txt', 'text/plain')] } });
    expect(await screen.findByRole('alert')).toHaveTextContent('«irgendwas.txt» gehört nicht dazu');
    expect(s.aufrufe.every((a) => a.methode === 'GET')).toBe(true);
  });

  it('fragt vor dem Ersetzen und warnt vor verlorenen Änderungen', async () => {
    const s = server(stand(), (a) => (a.pfad === '/angaben/hochladen' ? json(200, stand({ version: 4, brief: { ...BRIEF, gruss: 'Neu aus Datei' } })) : undefined));
    zeige('brief');
    await userEvent.type(await screen.findByLabelText('Gruss'), ' X');
    await userEvent.click(screen.getByRole('link', { name: 'Foto und Dateien' }));
    await userEvent.upload(screen.getByLabelText('Dateien mit deinen Angaben wählen'), datei('brief.json'));
    const dialog = await screen.findByRole('dialog', { name: 'Vorhandene Dateien ersetzen?' });
    expect(dialog).toHaveTextContent('Ersetzt wird brief.json');
    expect(dialog).toHaveTextContent('Deine ungespeicherten Änderungen gehen dabei verloren: Brief.');
    expect(s.aufrufe.some((a) => a.methode === 'POST')).toBe(false);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Hochladen und ersetzen' }));
    expect(await screen.findByText('Hochgeladen: brief.json.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('link', { name: 'Brief' }));
    expect(screen.getByLabelText('Gruss')).toHaveValue('Neu aus Datei');
  });

  it('sperrt beim Hochladen auch die anderen Reiter und zeigt dort das Ergebnis', async () => {
    let antworten: (r: Response) => void = () => {};
    server(stand(), (a) => (a.pfad === '/angaben/hochladen' ? (new Promise<Response>((r) => (antworten = r)) as unknown as Response) : undefined));
    zeige('dateien');
    const hoch = async () => {
      await userEvent.upload(await screen.findByLabelText('Dateien mit deinen Angaben wählen'), datei('brief.json'));
      await userEvent.click(await screen.findByRole('button', { name: 'Hochladen und ersetzen' }));
      await userEvent.click(screen.getByRole('link', { name: 'Brief' }));
    };
    await hoch();
    await userEvent.type(screen.getByLabelText('Gruss'), ' X');
    expect(screen.getByLabelText('Gruss')).toHaveValue(BRIEF.gruss);
    expect(screen.getByLabelText('Gruss')).toHaveAttribute('readonly');
    expect(screen.getByText(/werden hochgeladen und geprüft/)).toBeInTheDocument();
    antworten(json(422, { fehler: 'brief.json: gruss fehlt' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Nicht hochgeladenGruss: fehlt');
    expect(screen.getByLabelText('Gruss')).not.toHaveAttribute('readonly');

    await userEvent.click(screen.getByRole('link', { name: 'Zu «Foto und Dateien»' }));
    await hoch();
    antworten(json(200, stand({ version: 4, brief: { ...BRIEF, gruss: 'Neu aus Datei' } })));
    expect(await screen.findByText(/Hochgeladen: brief\.json\. Fassung 4/)).toBeInTheDocument();
    expect(screen.getByLabelText('Gruss')).toHaveValue('Neu aus Datei');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('zeigt Fehler aus der Datei als Sätze', async () => {
    server(LEER, (a) => (a.pfad === '/angaben/hochladen' ? json(422, { fehler: 'lebenslauf.json: person.name fehlt · brief.json: gruss fehlt' }) : undefined));
    zeige();
    await userEvent.upload(await screen.findByLabelText('Dateien mit deinen Angaben wählen'), datei('lebenslauf.json'));
    const alarm = await screen.findByRole('alert');
    expect(alarm).toHaveTextContent('Person, Name: fehlt');
    expect(alarm).toHaveTextContent('Gruss: fehlt');
  });

  it('zeigt einen Ladefehler mit «Nochmals»', async () => {
    let geht = false;
    apiErsatz(() => (geht ? json(200, stand()) : json(500, { fehler: 'Datenbank gesperrt' })));
    zeige();
    const knopf = await screen.findByRole('button', { name: /nochmals|erneut/i });
    geht = true;
    await userEvent.click(knopf);
    expect(await screen.findByLabelText('Name')).toBeInTheDocument();
  });
});

describe('Meine Angaben: Bearbeiten', () => {
  it('speichert nur auf Knopfdruck, mit der Fassung und ohne den Rest zu verändern', async () => {
    const s = server(stand());
    zeige();
    const name = await screen.findByLabelText('Name');
    expect(screen.queryByRole('button', { name: 'Lebenslauf speichern' })).toBeNull();
    await userEvent.clear(name);
    await userEvent.type(name, 'Erika Beispiel');
    expect(screen.getByText(/Lebenslauf: nicht gespeichert/)).toBeInTheDocument();
    expect(puts(s)).toHaveLength(0);
    await userEvent.dblClick(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    await waitFor(() => expect(screen.getByText(/Lebenslauf gespeichert\. Fassung 4/)).toHaveFocus());
    expect(puts(s)).toHaveLength(1);
    expect(puts(s)[0]).toMatchObject({ pfad: '/angaben/lebenslauf', body: { version: 3, lebenslauf: { ...LEBENSLAUF, person: { ...LEBENSLAUF.person, name: 'Erika Beispiel' } } } });
    expect(screen.getByText('Alles passt auf die Seiten.')).toBeInTheDocument();
  });

  it('behält Eingaben beim Reiterwechsel und nennt die andere Datei', async () => {
    server(stand());
    zeige();
    await userEvent.type(await screen.findByLabelText('Beruf'), ' EFZ');
    await userEvent.click(screen.getByRole('link', { name: 'Brief' }));
    expect(screen.getByText(/Noch nicht gespeichert: Lebenslauf/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('link', { name: 'Person' }));
    expect(screen.getByLabelText('Beruf')).toHaveValue('Fachfrau EFZ');
  });

  it('sortiert um, der Fokus folgt, und die Stelle wird angesagt', async () => {
    server(stand());
    zeige('seite1');
    const liste = await screen.findByRole('region', { name: 'Berufserfahrung' });
    const titel = () => within(liste).getAllByRole('button', { expanded: false }).map((b) => b.textContent);
    const runter = within(liste).getByRole('button', { name: 'Station A nach unten' });
    runter.focus();
    await userEvent.keyboard('{Enter}');
    expect(titel()[1]).toContain('Station A');
    expect(within(liste).getByRole('button', { name: 'Station A nach unten' })).toHaveFocus();
    expect(within(liste).getByText('Station A: jetzt an Stelle 2 von 3.')).toBeInTheDocument();
    await userEvent.keyboard('{Enter}');
    // Am Ende ist «nach unten» gesperrt: der Fokus geht auf «nach oben».
    expect(within(liste).getByRole('button', { name: 'Station A nach oben' })).toHaveFocus();
  });

  it('löscht mit Rückgängig', async () => {
    server(stand());
    zeige('seite1');
    await userEvent.click(await screen.findByRole('button', { name: 'Station B löschen' }));
    expect(screen.queryByRole('button', { name: 'Station B löschen' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Station C löschen' })).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(screen.getByRole('button', { name: 'Station B löschen' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Lebenslauf speichern' })).toBeNull();
  });

  it('holt einen Eintrag auch zurück, wenn «Rückgängig» während des Speicherns kommt', async () => {
    let antworten = () => {};
    server(stand(), (a, s) => {
      if (a.methode !== 'PUT') return undefined;
      s.stand = { ...s.stand, ...(a.body as object), version: 4 };
      return new Promise<Response>((r) => (antworten = () => r(json(200, s.stand)))) as unknown as Response;
    });
    zeige('seite1');
    await userEvent.click(await screen.findByRole('button', { name: 'Station B löschen' }));
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    await userEvent.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(screen.queryByRole('button', { name: 'Station B löschen' })).toBeNull();
    antworten();
    expect(await screen.findByRole('button', { name: 'Station B löschen' })).toBeInTheDocument();
    expect(screen.getByText(/Lebenslauf: nicht gespeichert/)).toBeInTheDocument();
  });

  it('stellt verworfene Änderungen mit «Rückgängig» wieder her', async () => {
    server(stand());
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Änderungen verwerfen' }));
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Muster');
    await userEvent.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Musterx');
    expect(screen.getByText(/Lebenslauf: nicht gespeichert/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Lebenslauf speichern' })).toBeEnabled();
  });

  it('fügt Einträge und Zeilen hinzu', async () => {
    const s = server(stand());
    zeige('seite1');
    await userEvent.click(await screen.findByRole('button', { name: 'Station hinzufügen' }));
    const titel = screen.getByLabelText('Titel');
    expect(titel).toHaveFocus();
    await userEvent.type(titel, 'Station D');
    await userEvent.click(screen.getByRole('button', { name: /^Kenntnisse/, expanded: false }));
    await userEvent.click(screen.getByRole('button', { name: 'Zeile hinzufügen' }));
    await userEvent.type(within(screen.getByRole('group', { name: 'Zeile 3' })).getByLabelText('Bezeichnung'), 'Neu');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    await waitFor(() => expect(puts(s)).toHaveLength(1));
    const { lebenslauf } = (puts(s)[0] as unknown as { body: { lebenslauf: AngabenLebenslauf } }).body;
    expect(lebenslauf.lebenslauf.beruf[3]?.titel).toBe('Station D');
    expect(lebenslauf.lebenslauf.rand_1[0]?.zeilen[2]).toEqual(['Neu', '']);
  });

  it('bearbeitet den Brief, auch Muster und Wortgrenzen', async () => {
    const s = server(stand());
    zeige('brief');
    await userEvent.type(await screen.findByRole('textbox', { name: 'Muster 1' }), ' Sehr.');
    const grenze = screen.getByLabelText('Ganzer Brief');
    await userEvent.clear(grenze);
    expect(screen.getByText('Schreib eine ganze Zahl ab 1.')).toBeInTheDocument();
    await userEvent.type(grenze, '200');
    await userEvent.click(screen.getByRole('button', { name: 'Brief speichern' }));
    await waitFor(() => expect(puts(s)).toHaveLength(1));
    expect(puts(s)[0]).toMatchObject({ pfad: '/angaben/brief', body: { version: 3, brief: { regeln: { woerter_max: 200 }, einstieg: { von: 'modell', muster: ['Gerne arbeite ich mit. Sehr.'] }, aufbau: BRIEF.aufbau } } });
  });

  it('zeigt Fehler beim Feld und führt aus der Liste dorthin', async () => {
    server(stand(), (a) => (a.methode === 'PUT' ? json(422, { fehler: 'lebenslauf.json: beruf[1].titel fehlt' }) : undefined));
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Nicht gespeichert' })).toHaveFocus());
    await userEvent.click(screen.getByRole('button', { name: 'Berufserfahrung 2, Titel: fehlt' }));
    const feld = await screen.findByLabelText('Titel');
    await waitFor(() => expect(feld).toHaveFocus());
    expect(feld).toHaveAccessibleDescription(/Fehlt\./);
    await userEvent.type(feld, 'y');
    expect(screen.queryByText('Fehlt.')).toBeNull();
  });

  it('nennt zu lange Seiten, obwohl gespeichert ist', async () => {
    server(stand(), (a) => (a.methode === 'PUT' ? json(200, stand({ version: 4, seiten: { geprueft: true, grund: '', zu_lang: ['Lebenslauf, Seite 1'] } })) : undefined));
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    const alarm = await screen.findByRole('alert');
    expect(alarm).toHaveTextContent('Gespeichert, aber zu lang');
    expect(alarm).toHaveTextContent('Lebenslauf, Seite 1');
  });

  it('sagt ruhig, wenn die Seitenlänge nicht geprüft ist', async () => {
    server(stand(), (a) => (a.methode === 'PUT' ? json(200, stand({ version: 4, seiten: { geprueft: false, grund: 'Der Browser-Dienst antwortet nicht.', zu_lang: [] } })) : undefined));
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    expect(await screen.findByText(/nicht geprüft: Der Browser-Dienst antwortet nicht/)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('behält die Eingaben bei einem Fehler ohne Feld', async () => {
    server(stand(), (a) => (a.methode === 'PUT' ? json(500, { fehler: 'Speichern ging nicht.' }) : undefined));
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Speichern ging nicht. Deine Eingaben stehen noch hier.');
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Musterx');
  });
});

describe('Meine Angaben: anderswo geändert', () => {
  const anders = { ...LEBENSLAUF, person: { ...LEBENSLAUF.person, name: 'Von anderswo' } };
  const mit409 = () =>
    server(stand(), (a, s) => {
      if (a.methode !== 'PUT' || (a.body as { version: number }).version === 9) return undefined;
      s.stand = stand({ version: 9, lebenslauf: anders });
      return json(409, { fehler: 'Anderswo geändert' });
    });

  async function konflikt() {
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Anderswo geändert' })).toHaveFocus());
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Musterx');
  }

  it('behält die Eingaben und lädt auf Wunsch den neuen Stand', async () => {
    mit409();
    await konflikt();
    await userEvent.click(screen.getByRole('button', { name: /Neuen Stand laden/ }));
    expect(screen.getByLabelText('Name')).toHaveValue('Von anderswo');
    expect(screen.queryByRole('heading', { name: 'Anderswo geändert' })).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Musterx');
    expect(screen.getByRole('heading', { name: 'Anderswo geändert' })).toBeInTheDocument();
  });

  it('speichert auf Wunsch trotzdem auf die neue Fassung', async () => {
    const s = mit409();
    await konflikt();
    await userEvent.click(screen.getByRole('button', { name: 'Meine Eingaben trotzdem speichern' }));
    expect(await screen.findByText(/Lebenslauf gespeichert\. Fassung 10/)).toBeInTheDocument();
    expect(puts(s)[1]).toMatchObject({ body: { version: 9, lebenslauf: { person: { name: 'Erika Musterx' } } } });
  });

  it('speichert ohne Rückfrage, wenn sich nur die andere Datei geändert hat', async () => {
    const s = server(stand(), (a, st) => {
      if (a.methode !== 'PUT' || (a.body as { version: number }).version === 9) return undefined;
      st.stand = stand({ version: 9, brief: { ...BRIEF, gruss: 'Neu' } });
      return json(409, { fehler: 'Anderswo geändert' });
    });
    zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Lebenslauf speichern' }));
    expect(await screen.findByText(/Lebenslauf gespeichert/)).toBeInTheDocument();
    expect(puts(s)).toHaveLength(2);
  });
});

describe('Meine Angaben: ungespeichert weggehen', () => {
  it('fragt nach und bleibt oder geht', async () => {
    server(stand());
    const r = zeige();
    await userEvent.type(await screen.findByLabelText('Name'), 'x');
    await userEvent.click(screen.getByRole('link', { name: 'Zu den Einstellungen' }));
    const dialog = await screen.findByRole('dialog', { name: 'Ohne Speichern weggehen?' });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Hier bleiben' }));
    expect(r.state.location.pathname).toBe('/einstellungen/angaben');
    expect(screen.getByLabelText('Name')).toHaveValue('Erika Musterx');
    const weg = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(weg);
    expect(weg.defaultPrevented).toBe(true);
    await userEvent.click(screen.getByRole('link', { name: 'Zu den Einstellungen' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Ohne Speichern weggehen' }));
    expect(await screen.findByRole('heading', { name: 'Einstellungen' })).toBeInTheDocument();
  });
});
