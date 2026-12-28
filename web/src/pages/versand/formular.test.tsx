import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { FormularEingabe, VersandDetail } from '../../api';
import { apiErsatz, detail, json, zeige, type Aufruf } from '../stellen/testdaten';
import { waehle } from '../../test/auswahl';
import VersandSeite from './index';
import { AUSGEFUELLT, FORMULAR_ADRESSE, bereit, feld, formular, formularBereit, mitFormular } from './testdaten';

const JETZT = new Date('2026-12-22T12:00:00Z');

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

type Vor = (a: Aufruf, s: { v: VersandDetail }) => Response | undefined;

function start(v: VersandDetail, vor?: Vor) {
  const s = { v };
  const aufrufe = apiErsatz((a) => {
    const eigene = vor?.(a, s);
    if (eigene) return eigene;
    if (a.pfad === '/jobs/1') return json(200, detail({ status: 'dossier_bereit' }));
    if (a.pfad === '/jobs/1/beilagen') return json(200, { namen: [], herkunft: 'eigene' });
    if (a.pfad === '/jobs/1/versand' && a.methode === 'PUT') s.v = bereit({ ...(a.body as object) });
    if (a.pfad === '/jobs/1/versand') return json(200, s.v);
    if (a.pfad === '/jobs/1/formular/pruefen') {
      s.v = { ...s.v, stand: 'entwurf', formular: { ...s.v.formular!, zustand: 'laeuft' } };
      return json(202, s.v);
    }
    if (a.pfad === '/jobs/1/formular/geprueft') {
      s.v = formularBereit({ modus: s.v.modus });
      return json(200, s.v);
    }
    if (a.pfad === '/versand/freigabe') {
      s.v = { ...s.v, stand: 'laeuft' };
      return json(200, { ergebnisse: [{ job_id: 1, ok: true, fehler: '' }] });
    }
    return undefined;
  });
  zeige({ '/bewerbungen/:id/versand': <VersandSeite uhr={() => JETZT} /> }, '/bewerbungen/1/versand');
  return { aufrufe, s };
}

const schreibend = (a: Aufruf[]) => a.filter((x) => x.methode !== 'GET').map((x) => [x.methode, x.pfad, x.body]);
const knopf = (name: string | RegExp) => screen.findByRole('button', { name });
const LEER: FormularEingabe = { antworten: {}, einwilligungen: {}, merken: [], adresse_bestaetigt: false };
const gesendet = (a: Aufruf[]) => a.find((x) => x.pfad.endsWith('/formular/pruefen'))?.body as FormularEingabe;

const fragen = (...felder: ReturnType<typeof feld>[]) => mitFormular({ zustand: 'fragen', felder }, { stand: 'frage_offen' });

describe('Pflicht-Datei fehlt', () => {
  const ablage = (a: Aufruf) =>
    a.pfad === '/ablage'
      ? json(200, { eingerichtet: true, erreichbar: true, geprueft: null, offen: 0, fehler: '', beilagen: ['Diplom.pdf', 'Zeugnis.pdf'].map((name) => ({ name, typ: 'pdf', groesse: 1000 })) })
      : a.pfad === '/jobs/1/beilagen' && a.methode === 'GET'
        ? json(200, { namen: ['Diplom.pdf'], herkunft: 'standard' })
        : a.pfad === '/jobs/1/beilagen'
          ? json(200, { ...(a.body as object), herkunft: 'eigene' })
          : undefined;
  const felder = [feld({ id: 'zeugnis', beschriftung: 'Zeugnisse', art: 'datei', optionen: ['gesamt', 'anschreiben', 'lebenslauf'] }), feld({ id: 'ort', beschriftung: 'Wohnort' })];

  it('bietet die Ablage als leere Haken an und schickt ohne Haken keine Wahl', async () => {
    const { aufrufe } = start(fragen(...felder), ablage);
    expect(await screen.findByRole('checkbox', { name: /Zeugnis\.pdf/ })).not.toBeChecked();
    expect(screen.getByText('Schon bei der Bewerbung: Diplom.pdf.')).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Wohnort'), 'Musterdorf');
    await userEvent.click(await knopf(/Antworten|ausfüllen/));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(schreibend(aufrufe).map((x) => x[1])).toEqual(['/jobs/1/formular/pruefen']);
  });

  it('speichert die Wahl, prüft danach nochmals und behält die Antworten', async () => {
    const { aufrufe } = start(fragen(...felder), ablage);
    await userEvent.type(await screen.findByLabelText('Wohnort'), 'Musterdorf');
    await userEvent.click(await screen.findByRole('checkbox', { name: /Zeugnis\.pdf/ }));
    expect(schreibend(aufrufe)).toEqual([]);
    await userEvent.click(await knopf(/Antworten|ausfüllen/));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(schreibend(aufrufe)).toEqual([
      ['PUT', '/jobs/1/beilagen', { namen: ['Diplom.pdf', 'Zeugnis.pdf'] }],
      ['POST', '/jobs/1/formular/pruefen', { ...LEER, antworten: { ort: 'Musterdorf' } }],
    ]);
  });

  /** Merkt sich die Wahl wie der Server. */
  const ablageMitStand = (namen: string[], pruefen?: () => Response | undefined) => {
    const s = { namen };
    const vor: Vor = (a) => {
      if (a.pfad.endsWith('/formular/pruefen')) return pruefen?.();
      if (a.pfad !== '/jobs/1/beilagen') return ablage(a);
      if (a.methode === 'PUT') s.namen = (a.body as { namen: string[] }).namen;
      return json(200, { namen: s.namen, herkunft: 'eigene' });
    };
    return { s, vor };
  };

  it('verlangt eine Datei oder eine Beilage', async () => {
    const { aufrufe } = start(fragen(felder[0]!), ablageMitStand([]).vor);
    await screen.findByRole('checkbox', { name: /Zeugnis\.pdf/ });
    await userEvent.click(await knopf('Antworten übernehmen'));
    expect(screen.getByText('Wähl eine Datei.')).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([]);
    await userEvent.click(screen.getByRole('checkbox', { name: /Zeugnis\.pdf/ }));
    expect(screen.queryByText('Wähl eine Datei.')).not.toBeInTheDocument();
  });

  it('nimmt eine gespeicherte Beilage beim Abwählen auch auf dem Server weg', async () => {
    const { s, vor } = ablageMitStand(['Diplom.pdf'], () => json(409, { fehler: 'Es läuft schon ein Formular.' }));
    start(fragen(felder[0]!), vor);
    await userEvent.click(await screen.findByRole('checkbox', { name: /Zeugnis\.pdf/ }));
    await userEvent.click(await knopf('Antworten übernehmen'));
    expect(await screen.findByRole('alert')).toHaveTextContent('Es läuft schon ein Formular.');
    expect(s.namen).toEqual(['Diplom.pdf', 'Zeugnis.pdf']);
    expect(screen.getByRole('checkbox', { name: /Zeugnis\.pdf/ })).toBeChecked();
    await userEvent.click(screen.getByRole('checkbox', { name: /Zeugnis\.pdf/ }));
    expect(await screen.findByText('«Zeugnis.pdf» geht nicht mehr mit.')).toBeInTheDocument();
    expect(s.namen).toEqual(['Diplom.pdf']);
    expect(screen.getByRole('checkbox', { name: /Zeugnis\.pdf/ })).not.toBeChecked();
  });
});

describe('Formular ausfüllen', () => {
  it('sagt, was passiert, und startet auch bei Doppelklick nur einmal', async () => {
    const { aufrufe } = start(mitFormular());
    const los = await knopf('Formular ausfüllen');
    expect(screen.getByText('karriere.tannrain.example')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: new RegExp(FORMULAR_ADRESSE) })).toHaveAttribute('rel', 'noopener noreferrer');
    expect(screen.getByText(/hält vor dem Absenden an/)).toBeInTheDocument();
    expect(screen.getByText(/Dateien gehen dabei nicht mit/)).toBeInTheDocument();
    act(() => {
      los.click();
      los.click();
    });
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Formular wird ausgefüllt' })).toHaveFocus());
    expect(schreibend(aufrufe)).toEqual([['POST', '/jobs/1/formular/pruefen', LEER]]);
  });

  it('verlangt eine Bestätigung, wenn die Adresse nicht aus dem Inserat stammt', async () => {
    const nutzer = userEvent.setup();
    const v = mitFormular();
    const { aufrufe } = start({ ...v, weg: { ...v.weg, aus_inserat: false } });
    await nutzer.click(await knopf('Formular ausfüllen'));
    const haken = screen.getByRole('checkbox', { name: /Ich habe die Adresse geprüft/ });
    expect(haken).toHaveFocus();
    expect(haken).toHaveAccessibleDescription('Bestätige zuerst die Adresse.');
    expect(schreibend(aufrufe)).toEqual([]);
    await nutzer.click(haken);
    await nutzer.click(await knopf('Formular ausfüllen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, adresse_bestaetigt: true });
  });

  it('lädt alle 3 Sekunden nach und meldet, wenn es fertig ist', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { s } = start(mitFormular({ zustand: 'laeuft' }));
    expect(await screen.findByText(/bis etwa 2 Minuten.*Du kannst die Seite verlassen/)).toBeInTheDocument();
    s.v = mitFormular(AUSGEFUELLT);
    await act(() => vi.advanceTimersByTimeAsync(3100));
    expect(screen.getByText('Das Formular ist ausgefüllt und nicht abgesendet.')).toBeInTheDocument();
    expect(await knopf('Als geprüft speichern')).toBeInTheDocument();
  });

  it('fehler: nennt den Grund und lässt es nochmals versuchen', async () => {
    start(mitFormular({ zustand: 'fehler', grund: 'Die Zeit ist abgelaufen.' }));
    expect(await screen.findByText('Die Zeit ist abgelaufen.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Ausfüllen gescheitert' })).toBeInTheDocument();
    expect(await knopf('Formular ausfüllen')).toBeEnabled();
  });
});

describe('Fragen', () => {
  it('zeigt Offenes zuerst und sendet nur die eigenen Antworten, mit Merken', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(
      fragen(
        feld({ id: 'vorname', beschriftung: 'Vorname', wert: 'Erika', quelle: 'regel' }),
        feld({ id: 'lohn', beschriftung: 'Lohnvorstellung', schritt: 2 }),
        feld({ id: 'kanal', beschriftung: 'Wie hast du uns gefunden?', art: 'auswahl', optionen: ['Inserat', 'Empfehlung'], schritt: 2 }),
        feld({ id: 'reisen', beschriftung: 'Reist du gern?', art: 'radio', optionen: ['Ja', 'Nein'], schritt: 2 }),
        feld({ id: 'start', beschriftung: 'Eintritt ab', art: 'datum', schritt: 2 }),
        feld({ id: 'hobby', beschriftung: 'Hobbys', art: 'mehrzeilig', pflicht: false, schritt: 2 }),
      ),
    );
    await screen.findByLabelText('Lohnvorstellung');
    expect(screen.getAllByRole('group', { name: /^Schritt/ }).map((g) => g.querySelector('legend')?.textContent)).toEqual(['Schritt 2', 'Schritt 1']);
    expect(screen.getByLabelText('Vorname')).toHaveAccessibleDescription('Aus deinem Profil');

    await nutzer.click(await knopf('Antworten übernehmen'));
    expect(screen.getByLabelText('Lohnvorstellung')).toHaveFocus();
    expect(screen.getByRole('group', { name: 'Reist du gern?' })).toHaveAccessibleDescription('Wähl eine Antwort.');
    expect(schreibend(aufrufe)).toEqual([]);

    await nutzer.type(screen.getByLabelText('Lohnvorstellung'), 'nach Absprache');
    await nutzer.click(screen.getByRole('checkbox', { name: 'Für spätere Formulare merken: Lohnvorstellung' }));
    await waehle(nutzer, 'Wie hast du uns gefunden?', 'Inserat');
    await nutzer.click(screen.getByRole('radio', { name: 'Nein' }));
    await nutzer.type(screen.getByLabelText('Eintritt ab'), '1.2.2027');
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, antworten: { lohn: 'nach Absprache', kanal: 'Inserat', reisen: 'Nein', start: '2027-02-01' }, merken: ['lohn'] });
  });

  it('bietet Merken nur an, wo der Server es zulässt, und zeigt den Grund', async () => {
    const nutzer = userEvent.setup();
    const v = fragen(feld({ id: 'a', beschriftung: 'Warum wir?', merkbar: false }));
    const { aufrufe } = start({ ...v, formular: { ...v.formular!, grund: 'Offene Angaben: «Warum wir?».' } });
    expect(await screen.findByText('Offene Angaben: «Warum wir?».')).toBeInTheDocument();
    await nutzer.type(screen.getByLabelText('Warum wir?'), 'Wegen des Teams');
    expect(screen.queryByRole('checkbox', { name: /merken/ })).not.toBeInTheDocument();
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, antworten: { a: 'Wegen des Teams' } });
  });

  it('eine gemerkte Antwort bleibt gemerkt, und ohne Haken wird sie vergessen', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(fragen(feld({ id: 'a', beschriftung: 'Kanton', wert: 'Bern', quelle: 'antwort', gemerkt: true }), feld({ id: 'b', beschriftung: 'Führerausweis', wert: 'B', quelle: 'antwort', gemerkt: true })));
    const merken = await screen.findByRole('checkbox', { name: /merken: Kanton/ });
    expect(merken).toBeChecked();
    await nutzer.click(merken);
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, antworten: { a: 'Bern' } }); // b ist unverändert und geht nicht mit
  });

  it('wählt eine Einwilligung nie vor und zeigt Text und Link', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(
      fragen(
        feld({ id: 'dsg', beschriftung: 'Ich akzeptiere den Datenschutz', art: 'haken', einwilligung: true, wert: 'ja', link: 'https://tannrain.example/datenschutz' }),
        feld({ id: 'news', beschriftung: 'Newsletter', art: 'haken', einwilligung: true, pflicht: false, wert: 'ja', link: 'javascript:alert(1)' }),
      ),
    );
    const gruppe = within(await screen.findByRole('group', { name: 'Einwilligungen' }));
    const dsg = gruppe.getByRole('checkbox', { name: 'Ich akzeptiere den Datenschutz' });
    expect(dsg).not.toBeChecked();
    expect(gruppe.getByRole('checkbox', { name: 'Newsletter (freiwillig)' })).not.toBeChecked();
    expect(gruppe.getByRole('link')).toHaveAttribute('href', 'https://tannrain.example/datenschutz');
    expect(gruppe.queryByRole('checkbox', { name: /merken/ })).not.toBeInTheDocument();
    await nutzer.click(await knopf('Antworten übernehmen'));
    expect(dsg).toHaveFocus();
    expect(schreibend(aufrufe)).toEqual([]);
    await nutzer.click(dsg);
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, einwilligungen: { dsg: true, news: false } }); // das Häkchen der Seite kommt weg
  });

  it('fragt nach, wenn die Seite in einem fertigen Formular eine Einwilligung vorgewählt hat', async () => {
    start(mitFormular({ zustand: 'bereit', pruefsumme: 'p', felder: [feld({ id: 'news', beschriftung: 'Newsletter', art: 'haken', einwilligung: true, pflicht: false, wert: 'ja' })] }));
    expect(await knopf('Antworten übernehmen')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Als geprüft speichern' })).not.toBeInTheDocument();
  });

  it('eine Vorgabe der Seite gilt erst, wenn du sie übernimmst; beim Lohn gibt es keinen Vorschlag', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(
      fragen(
        feld({ id: 'anrede', beschriftung: 'Anrede', art: 'auswahl', optionen: ['Frau', 'Herr'], wert: 'Frau' }),
        feld({ id: 'lohn', beschriftung: 'Lohnvorstellung', wert: '50000' }),
      ),
    );
    await nutzer.click(await knopf('Antworten übernehmen'));
    expect(screen.getByRole('combobox', { name: 'Anrede' })).toHaveFocus();
    expect(screen.getByLabelText('Lohnvorstellung')).toHaveValue('');
    expect(screen.queryByText(/50000/)).not.toBeInTheDocument();
    await nutzer.click(await knopf('«Frau» übernehmen für Anrede'));
    await nutzer.type(screen.getByLabelText('Lohnvorstellung'), '70000');
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe).antworten).toEqual({ anrede: 'Frau', lohn: '70000' });
  });

  it('behält ungespeicherte Antworten, wenn das Senden scheitert und der Stand neu lädt', async () => {
    const nutzer = userEvent.setup();
    start(fragen(feld({ id: 'lohn', beschriftung: 'Lohnvorstellung' })), (a) => (a.pfad.endsWith('/formular/pruefen') ? json(409, { fehler: 'Es läuft schon ein Formular.' }) : undefined));
    await nutzer.type(await screen.findByLabelText('Lohnvorstellung'), 'nach Absprache');
    await nutzer.click(await knopf('Antworten übernehmen'));
    expect(await screen.findByRole('alert')).toHaveTextContent('Es läuft schon ein Formular.');
    expect(screen.getByLabelText('Lohnvorstellung')).toHaveValue('nach Absprache');
  });
});

describe('Ausgefülltes Formular', () => {
  it('zeigt Werte, Herkunft und Bilder und bestätigt genau diese Prüfsumme', async () => {
    const { aufrufe } = start(mitFormular(AUSGEFUELLT));
    const speichern = await knopf('Als geprüft speichern');
    const zeile = (name: string) => screen.getByText(name, { selector: 'dt' }).parentElement;
    expect(zeile('Vorname')).toHaveTextContent('ErikaAus deinem Profil');
    expect(zeile('Wo wohnst du?')).toHaveTextContent('vom lokalen Modell zugeordnet');
    expect(zeile('Website')).toHaveTextContent('LeerFreiwillig, nicht ausgefüllt');
    expect(zeile('Eintritt ab')).toHaveTextContent('01.02.2027Von dir, für später gemerkt');
    expect(zeile('Ich akzeptiere den Datenschutz')).toHaveTextContent('JaVon dir entschieden');
    const bild = screen.getByRole('img', { name: 'Ausgefülltes Formular, Schritt 1 von 2' });
    expect(bild).toHaveAttribute('src', '/api/v1/jobs/1/formular/bilder/schritt-1.png');
    expect(bild.closest('a')).toHaveAttribute('href', '/api/v1/jobs/1/formular/bilder/schritt-1.png');
    fireEvent.error(bild);
    expect(screen.getByText(/Schritt 1 von 2: Bild nicht geladen/)).toBeInTheDocument();
    act(() => {
      speichern.click();
      speichern.click();
    });
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Freigeben' })).toHaveFocus());
    expect(schreibend(aufrufe)).toEqual([['POST', '/jobs/1/formular/geprueft', { pruefsumme: 'formular-1' }]]);
  });

  it('beginnt «Doch per Mail bewerben» ohne die Adresse des Formulars', async () => {
    const nutzer = userEvent.setup();
    start(formularBereit());
    await nutzer.click(await screen.findByText('Doch per Mail bewerben'));
    expect(screen.getByLabelText('Empfänger')).toHaveValue('');
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
  });

  it('«Antworten ändern» führt in die Eingabe und zurück, ohne Freigabe dazwischen', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(formularBereit());
    await nutzer.click(await knopf('Antworten ändern'));
    expect(screen.queryByRole('button', { name: 'Jetzt verschicken' })).not.toBeInTheDocument();
    await nutzer.clear(screen.getByLabelText('Wo wohnst du?'));
    await nutzer.click(await knopf('Nicht ändern'));
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
    await nutzer.click(await knopf('Antworten ändern'));
    expect(screen.getByLabelText('Wo wohnst du?')).toHaveValue('Musterdorf');
    expect(screen.getByRole('combobox', { name: 'Lebenslauf' })).toHaveTextContent('Lebenslauf.pdf');
    expect(screen.getByRole('checkbox', { name: 'Ich akzeptiere den Datenschutz' })).toBeChecked(); // eigener Entscheid
    await waehle(nutzer, 'Lebenslauf', 'Ganze Bewerbung in einer PDF');
    await nutzer.click(await knopf('Antworten übernehmen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(gesendet(aufrufe)).toEqual({ ...LEER, antworten: { cv: 'gesamt' } });
  });
});

describe('Freigabe', () => {
  it('nennt das Formular statt einer Mail-Adresse, auch ohne Zugangsdaten für Mails', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(formularBereit({ eingerichtet: false }));
    await nutzer.click(await knopf('Jetzt verschicken'));
    expect(screen.queryByText(/Mail-Server/)).not.toBeInTheDocument();
    expect(screen.getByRole('dialog')).toHaveTextContent('über das Formular auf karriere.tannrain.example');
    await nutzer.click(await knopf('Bewerbung verschicken'));
    expect(await screen.findByText(/füllt das Formular neu aus.*sendet es ab/)).toBeInTheDocument();
    expect(schreibend(aufrufe)).toEqual([['POST', '/versand/freigabe', { eintraege: [{ job_id: 1, pruefsumme: 'summe-1' }], datum: null, zeit: null }]]);
  });

  it('Testbetrieb: spricht von einem Testlauf, nie von einer Testmail', async () => {
    const nutzer = userEvent.setup();
    start(formularBereit({ modus: 'test', test_am: '2026-12-21T09:00:00Z' }));
    expect(await screen.findByText('Letzter Testlauf: 21.12.2026, 10:00.')).toBeInTheDocument();
    expect(screen.getByText(/ausgefüllt, aber nicht abgesendet/)).toBeInTheDocument();
    await nutzer.click(screen.getByRole('radio', { name: 'Später' }));
    expect(await knopf('Testlauf planen')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('radio', { name: 'Sofort' }));
    await nutzer.click(await knopf('Testlauf jetzt starten'));
    expect(screen.getByRole('dialog', { name: 'Testlauf jetzt starten?' })).toHaveTextContent('sendet nichts ab');
    expect(document.body).not.toHaveTextContent(/Testmail/);
    await nutzer.click(await knopf('Testlauf starten'));
    expect(await screen.findByRole('heading', { name: 'Testlauf läuft' })).toBeInTheDocument();
  });

  it('unklar: zeigt die Belege und schickt nicht ins Mail-Konto', async () => {
    start(formularBereit({ stand: 'unklar' }, { belege: ['danach.png'] }));
    expect(await screen.findByText(/Sieh dir die Belege an/)).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Seite der Firma nach dem Absenden' })).toBeInTheDocument();
    expect(screen.queryByText(/Gesendet/)).not.toBeInTheDocument();
    expect(await knopf('Ist nicht verschickt')).toBeInTheDocument();
  });

  it('verschickt: nennt den Host und lässt nichts mehr ändern', async () => {
    start(formularBereit({ stand: 'verschickt', verschickt_am: '2026-12-22T11:00:00Z' }, { belege: ['danach.png'] }));
    expect(await screen.findByText(/über das Formular auf/)).toHaveTextContent('karriere.tannrain.example');
    expect(screen.queryByRole('button', { name: /ändern|Mail/ })).not.toBeInTheDocument();
    expect(screen.queryByText('Doch per Mail bewerben')).not.toBeInTheDocument();
  });
});

describe('Von Hand', () => {
  it('nennt Grund und Links und lässt einen neuen Versuch zu', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(mitFormular({ zustand: 'von_hand', grund: 'Die Seite verlangt ein Captcha.' }, { stand: 'von_hand' }));
    expect(await screen.findByText('Die Seite verlangt ein Captcha.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Formular öffnen/ })).toHaveAttribute('href', FORMULAR_ADRESSE);
    expect(screen.getByRole('link', { name: /Inserat öffnen/ })).toBeInTheDocument();
    await nutzer.click(await knopf('Nochmals versuchen'));
    await screen.findByRole('heading', { name: 'Formular wird ausgefüllt' });
    expect(schreibend(aufrufe)).toHaveLength(1);
  });

  it('ohne Browser-Dienst gibt es keinen Knopf zum Ausfüllen, aber den Weg per Mail', async () => {
    const nutzer = userEvent.setup();
    const { aufrufe } = start(mitFormular({ pruefbar: false }, { stand: 'von_hand' }));
    expect(await screen.findByText(/Browser-Dienst.*nicht eingerichtet/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /ausfüllen|versuchen/ })).not.toBeInTheDocument();
    await nutzer.click(screen.getByText('Doch per Mail bewerben'));
    await nutzer.type(screen.getByLabelText('Empfänger'), 'jobs@tannrain.example');
    await nutzer.click(await knopf('Mail als geprüft speichern'));
    expect(await knopf('Jetzt verschicken')).toBeInTheDocument();
    expect(schreibend(aufrufe).map(([m, p]) => [m, p])).toEqual([['PUT', '/jobs/1/versand']]);
  });

  it('macht aus fremden Adressen nur http(s)-Links', async () => {
    const v = mitFormular({ zustand: 'von_hand' }, { stand: 'von_hand', link: 'javascript:alert(1)' });
    start({ ...v, weg: { ...v.weg, adresse: 'javascript:alert(2)', fundstelle: 'javascript:alert(3)' }, formular: formular({ zustand: 'von_hand' }) });
    await screen.findByRole('heading', { name: 'Von Hand nötig' });
    expect(document.querySelector('a[href^="javascript"]')).toBeNull();
  });
});
